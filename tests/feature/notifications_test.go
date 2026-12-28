package feature_test

import (
	"fmt"
	"reflect"
	"testing"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/enums"
	"app/models"
	"app/notifications"
	"app/services"
	"app/whatsapp"
)

func TestWhatsAppContributionRemindersUseTheApprovedTemplate(t *testing.T) {
	for _, tc := range []struct{ kind, wording, currency, balance string }{
		{"reminder", "reminder", "NGN", "NGN 4,500.00"},
		{"follow_up", "follow-up", "₦", "₦4,500.00"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			client := newDefaultClient(t)
			ctx := client.Context()
			api := httpclienttest.New(client).Respond("whatsapp.test/v25.0/123/messages", httpclienttest.JSON(map[string]any{
				"messages": []map[string]string{{"id": "wamid.reminder"}},
			})).PreventStrayRequests()
			services.From(ctx).WhatsApp = whatsapp.NewClient(whatsapp.Config{BaseURL: "https://whatsapp.test", PhoneNumberID: "123"})
			plan := createOrganizationPlan(t, client)
			family := createFamily(t, client, familyOpts{name: "River Family", planID: &plan.ID})
			if err := model.Update(ctx, &family, db.Values{"currency": tc.currency}); err != nil {
				t.Fatal(err)
			}
			member, _ := createUser(t, client, userOpts{name: "Ada", family: &family})
			if err := model.Update(ctx, &member, db.Values{
				"whatsapp_phone": "+234 801-234-5670", "whatsapp_verified_at": date.Now(ctx),
			}); err != nil {
				t.Fatal(err)
			}
			createContribution(t, client, family, member, 2026, 11, 1000)
			current := createContribution(t, client, family, member, 2026, 12, 4000)
			if err := model.Create(ctx, &models.Payment{ContributionID: current.ID, Amount: 500, PaidAt: date.Of(date.Now(ctx))}); err != nil {
				t.Fatal(err)
			}
			delivery := models.ContributionReminderDelivery{
				ContributionID: current.ID, ReminderType: tc.kind, Channel: "whatsapp", Status: "queued",
			}
			if err := model.Create(ctx, &delivery); err != nil {
				t.Fatal(err)
			}

			job := notifications.SendContributionReminder{DeliveryID: delivery.ID}
			client.Attempt(job).AssertSucceeded()
			client.Attempt(job).AssertSucceeded()
			api.AssertSentCount(1)
			api.AssertSent(func(req *httpclienttest.Request) bool {
				payload := req.Data()
				template := map[string]any{
					"name": "contribution_reminder", "language": map[string]any{"code": "en"},
					"components": []any{map[string]any{
						"type": "body",
						"parameters": []any{
							map[string]any{"type": "text", "text": "Ada"},
							map[string]any{"type": "text", "text": tc.wording},
							map[string]any{"type": "text", "text": "December 2026"},
							map[string]any{"type": "text", "text": "River Family"},
							map[string]any{"type": "text", "text": tc.balance},
						},
					}},
				}
				return payload["to"] == "2348012345670" && payload["type"] == "template" &&
					payload["text"] == nil && reflect.DeepEqual(payload["template"], template)
			})
			client.AssertDatabaseHas("whatsapp_messages", db.Values{
				"family_id": family.ID, "user_id": member.ID, "wa_message_id": "wamid.reminder",
				"type": "template", "template_name": "contribution_reminder", "body": nil,
			})
			client.AssertDatabaseHas("contribution_reminder_deliveries", db.Values{
				"id": delivery.ID, "provider_message_id": "wamid.reminder", "status": "accepted",
			})
		})
	}
}

func TestRetryFailedWhatsAppFollowUpQueuesOneAttempt(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()
	queued := queuetest.New(client)
	plan := createOrganizationPlan(t, client)
	family := createFamily(t, client, familyOpts{planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{family: &family, role: enums.RoleAdmin})
	member, _ := createUser(t, client, userOpts{family: &family})
	if err := model.Update(ctx, &member, db.Values{
		"whatsapp_phone": "+2348012345670", "whatsapp_verified_at": date.Now(ctx),
	}); err != nil {
		t.Fatal(err)
	}
	contribution := createContribution(t, client, family, member, 2026, 12, 4000)
	providerID, errorCode := "wamid.original", "131047"
	message := models.WhatsAppMessage{
		FamilyID: &family.ID, UserID: &member.ID, Direction: models.WhatsAppDirectionOutbound,
		WAMessageID: &providerID, Type: "text", Status: "failed", ErrorCode: &errorCode,
	}
	if err := model.Create(ctx, &message); err != nil {
		t.Fatal(err)
	}
	delivery := models.ContributionReminderDelivery{
		ContributionID: contribution.ID, ReminderType: "follow_up", Channel: "whatsapp",
		Status: "accepted", ProviderMessageID: &providerID,
	}
	if err := model.Create(ctx, &delivery); err != nil {
		t.Fatal(err)
	}

	page := fmt.Sprintf("/f/%s/contributions/%d", family.Slug, contribution.ID)
	retry := fmt.Sprintf("/f/%s/reminder-deliveries/%d/retry", family.Slug, delivery.ID)
	client.ActingAs(&member).Post(retry, nil).AssertForbidden()
	queued.AssertNothingPushed()
	client.ActingAs(&admin).From(page).Post(retry, nil).AssertRedirectBackWithoutErrors()
	client.ActingAs(&admin).From(page).Post(retry, nil).AssertRedirectBack()
	queued.AssertPushedTimes[notifications.SendContributionReminder](1)
	queued.AssertPushed(func(j queuetest.Job[notifications.SendContributionReminder]) bool {
		return j.Job.DeliveryID == delivery.ID && j.Job.JobOptions().Tries == 1
	})
	client.AssertDatabaseHas("contribution_reminder_deliveries", db.Values{
		"id": delivery.ID, "status": "queued", "provider_message_id": nil,
	})
	client.AssertDatabaseHas("whatsapp_messages", db.Values{"wa_message_id": providerID, "status": "failed"})
}

func TestNotificationFeedAndBellShowHistoricalReminders(t *testing.T) {
	client := newDefaultClient(t)
	family := createFamily(t, client, familyOpts{name: "River Family"})
	member, _ := createUser(t, client, userOpts{role: enums.RoleMember, family: &family})
	other, _ := createUser(t, client, userOpts{role: enums.RoleMember, family: &family})
	own := createContribution(t, client, family, member, 2026, 5, 5000)
	unrelated := createContribution(t, client, family, other, 2026, 5, 5000)

	second := createFamily(t, client, familyOpts{name: "Lake Family"})
	addMembership(t, client, &second, &member, enums.RoleMember, nil)
	otherFamily := createContribution(t, client, second, member, 2026, 4, 5000)

	reminder := `App\Notifications\ContributionReminderNotification`
	rows := []struct{ kind, data string }{
		{reminder, fmt.Sprintf(`{"type":"reminder","family_name":"River Family","period_label":"May 2026","due_date":"2026-05-28","contribution_id":%d,"total_outstanding":5000}`, own.ID)},
		{reminder, fmt.Sprintf(`{"type":"follow_up","period_label":"May 2026","contribution_id":%d}`, unrelated.ID)},
		{reminder, `{"type":"reminder","title":"Your custom title","message":"Saved message","url":"/saved"}`},
		{`App\Notifications\NewType`, `{"title":"  ","period_label":"June 2026"}`},
		{reminder, fmt.Sprintf(`{"type":"reminder","body":"Saved body","contribution_id":%d}`, otherFamily.ID)},
		{reminder, fmt.Sprintf(`{"type":"reminder","period_label":"May 2026","contribution_id":%d}`, own.ID)},
	}
	for i, row := range rows {
		created := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC).Add(-time.Duration(i) * time.Hour)
		n := models.Notification{
			ID: uuid.New(), Type: row.kind, Data: row.data,
			NotifiableType: model.MorphName[models.User](), NotifiableID: member.ID,
			CreatedAt: created, UpdatedAt: created,
		}
		if err := model.Create(client.Context(), &n); err != nil {
			t.Fatal(err)
		}
	}

	url := "/f/" + family.Slug + "/notifications"
	response := client.ActingAs(&member).Get(url).AssertOK().AssertInertia("Notifications/Index")
	for _, path := range []string{"notificationFeed.data.", "notifications.recent."} {
		response.AssertProp(path+"0.data.title", "May 2026 contribution reminder").
			AssertProp(path+"0.data.message", "River Family · Due date 28 May 2026").
			AssertProp(path+"0.data.url", fmt.Sprintf("/f/%s/contributions/%d", family.Slug, own.ID)).
			AssertProp(path+"1.data.title", "May 2026 contribution follow-up").
			AssertPropMissing(path+"1.data.url").
			AssertProp(path+"2.data.title", "Your custom title").
			AssertProp(path+"2.data.message", "Saved message").
			AssertProp(path+"2.data.url", "/saved").
			AssertProp(path+"3.data.title", "FamilyFund update").
			AssertProp(path+"4.data.title", "Contribution reminder").
			AssertProp(path+"4.data.body", "Saved body").
			AssertPropMissing(path+"4.data.message").
			AssertPropMissing(path+"4.data.url").
			AssertProp(path+"5.data.url", fmt.Sprintf("/f/%s/contributions/%d", family.Slug, own.ID))
	}
	response.AssertProp("notificationSummary.unread", len(rows)).
		AssertProp("notifications.unread_count", len(rows))
	client.AssertDatabaseHas("notifications", db.Values{"notifiable_id": member.ID, "data": rows[0].data, "read_at": nil})
	client.ActingAs(&member).Get(url+"?type=follow_up").AssertOK().
		AssertProp("notificationFeed.total", 1).
		AssertProp("notificationFeed.data.0.data.title", "May 2026 contribution follow-up")
}
