package feature_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/enums"
	"app/models"
	"app/notifications"
	"app/plans"
	"app/whatsapp/assistant"
)

func reminderOfficer(t *testing.T) (assistantFixture, *queuetest.Fake) {
	t.Helper()
	f := newAssistantFixture(t)
	f.client.TravelTo(time.Date(2026, 3, 15, 10, 0, 0, 0, time.UTC))
	f.treasurer(t)
	f.transactions(t, "enable")
	return f, queuetest.New(f.client, queuetest.Only(assistant.SendReminder{}, notifications.SendContributionReminder{}))
}

func (f assistantFixture) reminderRecipient(t *testing.T, name, phone string) (models.User, *models.FamilyMembership, models.Contribution) {
	t.Helper()
	user, member := createUser(t, f.client, userOpts{family: &f.family, name: name})
	if phone != "" {
		if err := model.Update(f.client.Context(), &user, db.Values{"whatsapp_phone": "+" + phone, "whatsapp_verified_at": f.client.Now().UTC()}); err != nil {
			t.Fatal(err)
		}
	}
	due := createContribution(t, f.client, f.family, user, 2026, 3, 4000)
	return user, member, due
}

func TestWhatsAppReminderPreviewQueuesExactlyTheReviewedTemplatesOnce(t *testing.T) {
	f, queued := reminderOfficer(t)
	c := f.client
	ctx := c.Context()
	c.ActingAs(&f.user).GetJSON(waSettings).AssertOK().AssertJSONPath("canRemind", true)
	ada, am, ac := f.reminderRecipient(t, "Ada Okafor", "15550100131")
	f.payment(t, am, ac, 1500, 1)
	createContribution(t, c, f.family, ada, 2026, 2, 2000)
	_, _, b := f.reminderRecipient(t, "Ben Stone", "15550100132")
	_, paid, pc := f.reminderRecipient(t, "Paid Person", "15550100133")
	f.payment(t, paid, pc, 4000, 2)
	f.reminderRecipient(t, "Unverified", "")
	_, disabled, _ := f.reminderRecipient(t, "Opt Out", "15550100134")
	if err := model.Update(ctx, disabled, db.Values{"reminder_channels": db.JSON[[]string]{V: []string{"mail"}}}); err != nil {
		t.Fatal(err)
	}
	_, archived, _ := f.reminderRecipient(t, "Archived Person", "15550100135")
	if err := model.Update(ctx, archived, db.Values{"archived_at": c.Now()}); err != nil {
		t.Fatal(err)
	}
	_, _, recent := f.reminderRecipient(t, "Already Reminded", "15550100136")
	now := c.Now()
	if err := model.Create(ctx, &models.ContributionReminderDelivery{ContributionID: recent.ID, Channel: "whatsapp", ReminderType: "reminder", Status: "accepted", AcceptedAt: &now}); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.send(t, "SUMMARY 2026-03"), "March 2026")
	requireWhatsAppText(t, f.send(t, "Who still owes?"), "March 2026", "NGN 2,500.00")
	preview := f.send(t, "Remind them")
	requireWhatsAppText(t, preview, "WhatsApp reminder preview · March 2026", "Recipients · *2*", "Ada Okafor · *NGN 4,500.00* · reminder", "Ben Stone · *NGN 4,000.00*", "earlier unpaid", "No reminders sent yet")
	for _, hidden := range []string{"Paid Person", "Unverified", "Opt Out", "Archived Person", "Already Reminded", "1555010", ada.Email} {
		if strings.Contains(preview, hidden) {
			t.Fatal("ineligible or unnecessary data", preview)
		}
	}
	cmd := confirmAction(t, preview)
	queued.AssertNotPushed[assistant.SendReminder]()
	c.AssertDatabaseCount("contribution_reminder_deliveries", 1)
	requireWhatsAppText(t, f.send(t, "CONFIRM TX-AAAAAAAA"), "No matching confirmation")
	queued.AssertNotPushed[assistant.SendReminder]()
	requireWhatsAppText(t, f.send(t, cmd), "WhatsApp reminders queued", "2", "Reminder Delivery Log")
	requireWhatsAppText(t, f.send(t, cmd), "No matching confirmation")
	queued.AssertPushedTimes[assistant.SendReminder](2)
	c.AssertDatabaseCount("contribution_reminder_deliveries", 3).AssertDatabaseHas("audit_events", db.Values{"action": "whatsapp.reminders_queued", "actor_id": f.user.ID})
	requireWhatsAppText(t, f.send(t, "REMIND 2026-03"), "No eligible recipients")
	before := len(f.api.Recorded())
	for _, j := range queued.Pushed[assistant.SendReminder]() {
		if j.Job.JobOptions().Tries != 1 || strings.Contains(j.Job.Authorization, "Okafor") || strings.Contains(j.Job.Authorization, "15550100131") {
			t.Fatal("invalid queued job", j.Connection, j.Job.JobOptions().Tries)
		}
		for range 2 {
			if err := j.Job.Handle(ctx); err != nil {
				t.Fatal(err)
			}
		}
	}
	calls := f.api.Recorded()[before:]
	if len(calls) != 2 {
		t.Fatal("expected exactly two sends, got", len(calls))
	}
	for i, want := range []struct {
		phone, name, amount string
		id                  int64
	}{
		{"15550100131", "Ada Okafor", "NGN 4,500.00", ac.ID},
		{"15550100132", "Ben Stone", "NGN 4,000.00", b.ID},
	} {
		got := calls[i].Request.Data()
		if got["to"] != want.phone || got["type"] != "template" {
			t.Fatal(got)
		}
		tpl := got["template"].(map[string]any)
		if tpl["name"] != "contribution_reminder" {
			t.Fatal(tpl)
		}
		parameters := tpl["components"].([]any)[0].(map[string]any)["parameters"].([]any)
		for k, part := range []string{want.name, "reminder", "March 2026", f.family.Name, want.amount} {
			if parameters[k].(map[string]any)["text"] != part {
				t.Fatal(parameters)
			}
		}
		c.AssertDatabaseHas("contribution_reminder_deliveries", db.Values{"contribution_id": want.id, "channel": "whatsapp", "status": "accepted"})
	}
	queued.AssertPushedTimes[assistant.SendReminder](2)
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppReminderRequiresConsentConfirmationAndAnUnchangedPreview(t *testing.T) {
	for _, change := range []string{"disable", "role", "payment", "new recipient", "changed number", "opt out", "cancel", "expire", "replacement", "earlier balance", "new type"} {
		t.Run(change, func(t *testing.T) {
			f, queued := reminderOfficer(t)
			c := f.client
			ctx := c.Context()
			ada, m, due := f.reminderRecipient(t, "Ada Okafor", "15550100131")
			f.reminderRecipient(t, "Ben Stone", "15550100132")
			if change == "new type" {
				c.TravelTo(time.Date(2026, 3, 27, 23, 59, 0, 0, time.UTC))
			}
			cmd := confirmAction(t, f.send(t, "REMIND ALL 2026-03"))
			var err error
			switch change {
			case "disable":
				f.transactions(t, "disable")
			case "role":
				err = model.Update(ctx, f.member, db.Values{"role": enums.RoleMember})
			case "payment":
				f.payment(t, m, due, 1000, 1)
			case "new recipient":
				f.reminderRecipient(t, "New Person", "15550100137")
			case "changed number":
				err = model.Update(ctx, &ada, db.Values{"whatsapp_phone": "+15550100138"})
			case "opt out":
				err = model.Update(ctx, m, db.Values{"reminder_channels": db.JSON[[]string]{V: []string{}}})
			case "cancel":
				requireWhatsAppText(t, f.send(t, "CANCEL"), "Draft cleared")
			case "expire":
				c.Travel(10 * time.Minute)
			case "replacement":
				confirmAction(t, f.send(t, "REMIND Ada Okafor 2026-03"))
			case "earlier balance":
				createContribution(t, c, f.family, ada, 2026, 2, 2000)
			case "new type":
				c.Travel(2 * time.Minute)
			}
			if err != nil {
				t.Fatal(err)
			}
			reply := f.send(t, cmd)
			if !strings.Contains(reply, "No matching confirmation") && !strings.Contains(reply, "Review reminders again") {
				t.Fatal(reply)
			}
			requireWhatsAppText(t, f.send(t, cmd), "No matching confirmation")
			queued.AssertNotPushed[assistant.SendReminder]()
			c.AssertDatabaseCount("contribution_reminder_deliveries", 0)
			f.ai.AssertNothingPrompted()
		})
	}
}

func TestWhatsAppReminderJobRechecksTheOfficerAndRecipientBeforeSending(t *testing.T) {
	for _, change := range []string{"payment", "reminder type opt-out", "unverified", "another phone", "shared number", "officer disabled", "officer unlinked", "access lost", "too late", "duplicate delivery"} {
		t.Run(change, func(t *testing.T) {
			f, queued := reminderOfficer(t)
			c := f.client
			ctx := c.Context()
			ada, member, due := f.reminderRecipient(t, "Ada Okafor", "15550100131")
			cmd := confirmAction(t, f.send(t, "REMIND Ada Okafor March 2026"))
			requireWhatsAppText(t, f.send(t, cmd), "WhatsApp reminders queued")
			queued.AssertPushedTimes[assistant.SendReminder](1)
			job := queued.Pushed[assistant.SendReminder]()[0].Job
			var err error
			switch change {
			case "payment":
				f.payment(t, member, due, 4000, 1)
			case "reminder type opt-out":
				err = model.Update(ctx, member, db.Values{"notification_preferences": db.JSON[map[string]any]{V: map[string]any{"reminder_types": []string{"contribution_follow_up"}}}})
			case "unverified":
				err = model.Update(ctx, &ada, db.Values{"whatsapp_verified_at": nil})
			case "another phone":
				err = model.Update(ctx, &ada, db.Values{"whatsapp_phone": "+15550100135"})
			case "shared number":
				f.reminderRecipient(t, "Another Member", "15550100131")
			case "officer disabled":
				f.transactions(t, "disable")
				f.transactions(t, "enable")
			case "officer unlinked":
				err = assistant.Disconnect(ctx, f.user.ID)
			case "access lost":
				err = model.Update(ctx, f.member, db.Values{"role": enums.RoleMember})
			case "too late":
				c.Travel(11 * time.Minute)
			case "duplicate delivery":
				err = model.Create(ctx, &models.ContributionReminderDelivery{ContributionID: due.ID, Channel: "whatsapp", ReminderType: "reminder", Status: "accepted"})
			}
			if err != nil {
				t.Fatal(err)
			}
			before := len(f.api.Recorded())
			if err := job.Handle(ctx); err != nil {
				t.Fatal(err)
			}
			if len(f.api.Recorded()) != before {
				t.Fatal("message sent after eligibility changed")
			}
			c.AssertDatabaseHas("contribution_reminder_deliveries", db.Values{"id": job.DeliveryID, "status": "unavailable", "attempted_at": nil})
		})
	}
}

func TestWhatsAppReminderFollowsThePeriodAndMembersOwnChannelPreferences(t *testing.T) {
	f, queued := reminderOfficer(t)
	c := f.client
	c.TravelTo(time.Date(2026, 3, 28, 0, 0, 0, 0, time.UTC))
	_, member, _ := f.reminderRecipient(t, "Ada Okafor", "15550100131")
	_, disabled, _ := f.reminderRecipient(t, "Ben Stone", "15550100132")
	for m, kind := range map[*models.FamilyMembership]string{member: "contribution_follow_up", disabled: "contribution_due"} {
		if err := model.Update(c.Context(), m, db.Values{"notification_preferences": db.JSON[map[string]any]{V: map[string]any{"reminder_types": []string{kind}}}}); err != nil {
			t.Fatal(err)
		}
	}
	preview := f.send(t, "Please prepare contribution reminders for all unpaid members this month.")
	requireWhatsAppText(t, preview, "Ada Okafor", "follow-up", "Recipients · *1*")
	if strings.Contains(preview, "Ben Stone") {
		t.Fatal(preview)
	}
	requireWhatsAppText(t, f.send(t, confirmAction(t, preview)), "WhatsApp reminders queued")
	queued.AssertPushedTimes[assistant.SendReminder](1)
	job := queued.Pushed[assistant.SendReminder]()[0].Job
	if err := job.Handle(c.Context()); err != nil {
		t.Fatal(err)
	}
	call := f.api.Recorded()[len(f.api.Recorded())-1].Request.Data()
	params := call["template"].(map[string]any)["components"].([]any)[0].(map[string]any)["parameters"].([]any)
	if call["to"] != "15550100131" || params[1].(map[string]any)["text"] != "follow-up" {
		t.Fatal(call)
	}
	c.AssertDatabaseHas("contribution_reminder_deliveries", db.Values{"id": job.DeliveryID, "reminder_type": "follow_up", "status": "accepted"})
}

func TestWhatsAppReminderCommandsStayPrivateAndRequireProfileConsent(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	f.reminderRecipient(t, "Ada Okafor", "15550100131")
	f.inbound(t, "private-request", waPhone, "456", "REMIND Ada Okafor 2026-03", c.Now())
	c.AssertDatabaseHas("whatsapp_messages", db.Values{"wa_message_id": "private-request", "type": models.WhatsAppPrivate, "body": nil, "payload": nil})
	f.api.AssertNothingSent()
	f.connect(t)
	requireWhatsAppText(t, f.send(t, "REMIND ALL 2026-03"), "Access restricted")
	if err := model.Update(c.Context(), f.member, db.Values{"role": enums.RoleFinancialSecretary}); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.send(t, "REMIND ALL 2026-03"), "Enable transactions", "/settings/profile")
	f.transactions(t, "enable")
	requireWhatsAppText(t, f.send(t, "HELP"), "REMIND")
	requireWhatsAppText(t, f.send(t, "TRANSACTIONS"), "REMIND Ada Okafor")
	requireWhatsAppText(t, f.send(t, "REMIND 2099-04"), "Check the month")
	c.AssertDatabaseHas("whatsapp_assistant_links", db.Values{"pending_transaction": nil}).AssertDatabaseCount("contribution_reminder_deliveries", 0)
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppReminderRestrictsCurrentAndPriorBalancesToOfficerBranches(t *testing.T) {
	f, queued := reminderOfficer(t)
	c := f.client
	ctx := c.Context()
	if err := model.Update(ctx, &f.family, db.Values{"branches_enabled": true}); err != nil {
		t.Fatal(err)
	}
	east := models.FamilyBranch{FamilyID: f.family.ID, Name: "East", Slug: "east"}
	west := models.FamilyBranch{FamilyID: f.family.ID, Name: "West", Slug: "west"}
	for _, b := range []*models.FamilyBranch{&east, &west} {
		if err := model.Create(ctx, b); err != nil {
			t.Fatal(err)
		}
	}
	role := models.FamilyRole{FamilyID: f.family.ID, Name: "Restricted treasurer", Slug: "treasurer", AllBranches: boolPtr(false), Permissions: db.JSON[[]string]{V: []string{"reports.view", "reports.cross_branch", "members.view", "payments.record"}}}
	if err := model.Create(ctx, &role); err != nil {
		t.Fatal(err)
	}
	if err := model.Update(ctx, f.member, db.Values{"family_role_id": role.ID, "primary_branch_id": east.ID}); err != nil {
		t.Fatal(err)
	}
	for i, r := range []struct {
		name                 string
		member, contribution int64
	}{
		{"East Member", east.ID, east.ID}, {"West Member", west.ID, west.ID}, {"Moved Member", east.ID, west.ID}, {"Previous Debt", east.ID, east.ID},
	} {
		user, member, due := f.reminderRecipient(t, r.name, fmt.Sprintf("1555010013%d", i))
		if err := model.Update(ctx, member, db.Values{"primary_branch_id": r.member}); err != nil {
			t.Fatal(err)
		}
		if err := model.Update(ctx, &due, db.Values{"branch_id": r.contribution}); err != nil {
			t.Fatal(err)
		}
		if r.name == "Previous Debt" {
			prior := createContribution(t, c, f.family, user, 2026, 2, 99888)
			if err := model.Update(ctx, &prior, db.Values{"branch_id": west.ID}); err != nil {
				t.Fatal(err)
			}
		}
	}
	preview := f.send(t, "REMIND ALL 2026-03")
	requireWhatsAppText(t, preview, "East Member", "Recipients · *1*", "assigned branches")
	for _, s := range []string{"West Member", "Moved Member", "Previous Debt", "99,888"} {
		if strings.Contains(preview, s) {
			t.Fatal(preview)
		}
	}
	if err := model.Update(ctx, f.member, db.Values{"primary_branch_id": west.ID}); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.send(t, confirmAction(t, preview)), "No matching confirmation")
	queued.AssertNotPushed[assistant.SendReminder]()
}

func TestWhatsAppReminderRespectsBatchLimitAndQuotaAtBothSteps(t *testing.T) {
	t.Run("never truncates the recipient list", func(t *testing.T) {
		f, queued := reminderOfficer(t)
		for i := 0; i < 21; i++ {
			f.reminderRecipient(t, fmt.Sprintf("Active Member %d", i), fmt.Sprintf("155501003%02d", i))
		}
		reply := f.send(t, "REMIND March 2026")
		requireWhatsAppText(t, reply, "up to 20 recipients", "Nothing was queued")
		if strings.Contains(reply, "CONFIRM") {
			t.Fatal(reply)
		}
		f.client.AssertDatabaseHas("whatsapp_assistant_links", db.Values{"pending_transaction": nil})
		queued.AssertNotPushed[assistant.SendReminder]()
	})
	for _, stage := range []string{"before preview", "after preview", "exactly enough"} {
		t.Run(stage, func(t *testing.T) {
			f, queued := reminderOfficer(t)
			f.reminderRecipient(t, "Ada Okafor", "15550100131")
			c := f.client
			consume := func(target int) {
				t.Helper()
				used, err := plans.WhatsAppMessagesThisMonth(c.Context(), f.family.ID)
				if err != nil {
					t.Fatal(err)
				}
				for i := used; i < target; i++ {
					if err := db.Table("whatsapp_messages").Insert(c.Context(), db.Values{"family_id": f.family.ID, "direction": "outbound", "status": "sent", "created_at": c.Now()}); err != nil {
						t.Fatal(err)
					}
				}
			}
			consume(97)
			if stage == "before preview" {
				consume(98)
				requireWhatsAppText(t, f.send(t, "REMIND March 2026"), "WhatsApp limit")
			} else {
				cmd := confirmAction(t, f.send(t, "REMIND March 2026"))
				if stage == "exactly enough" {
					requireWhatsAppText(t, f.send(t, cmd), "WhatsApp reminders queued")
					queued.AssertPushedTimes[assistant.SendReminder](1)
					return
				}
				consume(99)
				requireWhatsAppText(t, f.send(t, cmd), "WhatsApp limit")
			}
			queued.AssertNotPushed[assistant.SendReminder]()
			c.AssertDatabaseCount("contribution_reminder_deliveries", 0)
		})
	}
}

func TestWhatsAppReminderPreventsAutomaticRetriesOfUncertainProviderResults(t *testing.T) {
	f := newAssistantFixture(t, httpclienttest.Status(200), httpclienttest.Status(200), httpclienttest.Status(200), httpclienttest.Status(503))
	c := f.client
	c.TravelTo(time.Date(2026, 3, 15, 10, 0, 0, 0, time.UTC))
	f.treasurer(t)
	f.transactions(t, "enable")
	queued := queuetest.New(c, queuetest.Only(assistant.SendReminder{}))
	f.reminderRecipient(t, "Ada Okafor", "15550100132")
	cmd := confirmAction(t, f.send(t, "REMIND March 2026"))
	requireWhatsAppText(t, f.send(t, cmd), "WhatsApp reminders queued")
	queued.AssertPushedTimes[assistant.SendReminder](1)
	job := queued.Pushed[assistant.SendReminder]()[0].Job
	before := len(f.api.Recorded())
	err := job.Handle(c.Context())
	if err == nil {
		t.Fatal("expected delivery failure")
	}
	if err := job.Failed(c.Context(), err); err != nil {
		t.Fatal(err)
	}
	if err := job.Handle(c.Context()); err != nil {
		t.Fatal(err)
	}
	if len(f.api.Recorded()) != before+1 {
		t.Fatal("repeated provider attempt")
	}
	c.AssertDatabaseHas("contribution_reminder_deliveries", db.Values{"id": job.DeliveryID, "status": "failed", "provider_message_id": nil})
	requireWhatsAppText(t, f.send(t, "REMIND March 2026"), "No eligible recipients")
}

func TestWhatsAppReminderAndScheduledRemindersShareDeliveryHistory(t *testing.T) {
	for _, first := range []string{"officer queued", "officer sent", "scheduled"} {
		t.Run(first, func(t *testing.T) {
			f, queued := reminderOfficer(t)
			c := f.client
			c.TravelTo(time.Date(2026, 3, 25, 7, 0, 0, 0, time.UTC))
			ctx := c.Context()
			_, _, due := f.reminderRecipient(t, "Ada Okafor", "15550100131")
			cmd := confirmAction(t, f.send(t, "REMIND 2026-03"))
			if first != "scheduled" {
				requireWhatsAppText(t, f.send(t, cmd), "WhatsApp reminders queued")
				queued.AssertPushedTimes[assistant.SendReminder](1)
				if first == "officer sent" {
					if err := queued.Pushed[assistant.SendReminder]()[0].Job.Handle(ctx); err != nil {
						t.Fatal(err)
					}
				}
			}
			c.Travel(time.Minute)
			c.Command("contributions:remind").AssertSuccessful()
			if first == "scheduled" {
				requireWhatsAppText(t, f.send(t, cmd), "No eligible recipients")
				queued.AssertNotPushed[assistant.SendReminder]()
			}
			requireWhatsAppText(t, f.send(t, "REMIND 2026-03"), "No eligible recipients")
			for _, channel := range []string{"database", "mail", "webpush", "whatsapp"} {
				count, err := db.Table("contribution_reminder_deliveries").WhereEq("contribution_id", due.ID).WhereEq("channel", channel).Count(ctx)
				if err != nil || count != 1 {
					t.Fatalf("expected one %s delivery, got %d, err %v", channel, count, err)
				}
			}
			if first == "officer sent" {
				c.Travel(72 * time.Hour)
				c.Command("contributions:remind").AssertSuccessful()
				c.AssertDatabaseHas("contribution_reminder_deliveries", db.Values{
					"contribution_id": due.ID, "channel": "whatsapp", "reminder_type": "follow_up", "status": "queued",
				})
			}
		})
	}
}

func TestScheduledWhatsAppReminderRechecksDeliveryBeforeSending(t *testing.T) {
	for _, change := range []string{"unchanged", "recent delivery", "paid"} {
		t.Run(change, func(t *testing.T) {
			f, queued := reminderOfficer(t)
			c := f.client
			c.TravelTo(time.Date(2026, 3, 25, 7, 0, 0, 0, time.UTC))
			ctx := c.Context()
			_, member, due := f.reminderRecipient(t, "Ada Okafor", "15550100131")
			c.Command("contributions:remind").AssertSuccessful()
			row, err := model.Query[models.ContributionReminderDelivery]().WhereEq("contribution_id", due.ID).WhereEq("channel", "whatsapp").First(ctx)
			if err != nil {
				t.Fatal(err)
			}
			switch change {
			case "recent delivery":
				now := c.Now()
				if err := model.Create(ctx, &models.ContributionReminderDelivery{
					ContributionID: due.ID, Channel: "whatsapp", ReminderType: "reminder", Status: "accepted", AcceptedAt: &now,
				}); err != nil {
					t.Fatal(err)
				}
			case "paid":
				f.payment(t, member, due, 4000, 1)
			}
			before := len(f.api.Recorded())
			for _, j := range queued.Pushed[notifications.SendContributionReminder]() {
				if j.Job.DeliveryID == row.ID {
					if err := j.Job.Handle(ctx); err != nil {
						t.Fatal(err)
					}
				}
			}
			status, calls := "unavailable", 0
			if change == "unchanged" {
				status, calls = "accepted", 1
			}
			c.AssertDatabaseHas("contribution_reminder_deliveries", db.Values{"id": row.ID, "status": status})
			if len(f.api.Recorded()) != before+calls {
				t.Fatalf("expected %d provider calls", calls)
			}
		})
	}
}
