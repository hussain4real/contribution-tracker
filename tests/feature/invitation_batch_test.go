package feature_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/enums"
	"app/finance"
	"app/listeners"
	"app/mails"
	"app/models"
	"app/notifications"
	"app/plans"
	"app/services"
)

func invitationOfficer(t *testing.T) (assistantFixture, *queuetest.Fake) {
	t.Helper()
	f := newAssistantFixture(t)
	f.enableInvitations(t)
	return f, queuetest.New(f.client, queuetest.Only(listeners.SendInvitation{}))
}

func TestWhatsAppInvitationBatchReviewsAllCardsAndDeliversEachOnce(t *testing.T) {
	f, queued := invitationOfficer(t)
	c := f.client
	ctx := c.Context()
	mail := mailtest.New(c)
	preview := f.shareContact(t,
		map[string]any{"name": map[string]string{"formatted_name": "Adé Musa", "first_name": "Unused"}, "phones": []map[string]string{{"phone": "0803 123 4567"}}},
		map[string]any{"name": map[string]string{"first_name": "Nneka", "last_name": "Okafor"}, "emails": []map[string]string{{"email": "FIRST@example.test"}}},
		map[string]any{"phones": []map[string]string{{"phone": "5555 1234", "wa_id": "97455551234"}}},
	)
	requireWhatsAppText(t, preview, "Review 3 invitations", "1. WhatsApp", "+2348031234567", "2. Email", "first@example.test", "3. WhatsApp", "+97455551234", "*Member*", "No invitations sent yet")
	requireWhatsAppText(t, preview,
		"1. WhatsApp · *Adé Musa*\n   ```+2348031234567```",
		"2. Email · *Nneka Okafor*\n   ```first@example.test```",
		"3. WhatsApp · ```+97455551234```")
	if strings.Contains(preview, "Unused") {
		t.Fatal("included unused card metadata")
	}
	cmd := confirmAction(t, preview)
	c.AssertDatabaseCount("family_invitations", 0)
	queued.AssertNotPushed[listeners.SendInvitation]()
	requireWhatsAppText(t, f.send(t, cmd), "3 invitations queued", "/f/first-family/family/invitations")
	requireWhatsAppText(t, f.send(t, cmd), "No matching confirmation")
	c.AssertDatabaseCount("family_invitations", 3)
	queued.AssertPushedTimes[listeners.SendInvitation](3)
	mail.AssertNothingSent()
	before := len(f.api.Recorded())
	for _, push := range queued.Pushed[listeners.SendInvitation]() {
		if strings.Contains(push.Job.Authorization, "@example.test") || strings.Contains(push.Job.Authorization, "8031234567") {
			t.Fatal("raw contacts in queue")
		}
		for range 2 {
			if err := push.Job.Handle(ctx); err != nil {
				t.Fatal(err)
			}
		}
		c.AssertDatabaseHas("family_invitations", db.Values{"id": push.Job.ID, "delivery_status": "submitted", "role": "member", "family_id": f.family.ID})
	}
	calls := f.api.Recorded()[before:]
	if len(calls) != 2 || calls[0].Request.Data()["to"] != "2348031234567" || calls[1].Request.Data()["to"] != "97455551234" {
		t.Fatal("unexpected WhatsApp delivery")
	}
	for _, call := range calls {
		payload := fmt.Sprint(call.Request.Data())
		if strings.Contains(payload, "Adé Musa") || strings.Contains(payload, "Okafor") {
			t.Fatal("sent address book labels to a recipient")
		}
	}
	mail.AssertSentTimes[mails.FamilyInvitationMail](1)
	c.AssertDatabaseMissing("whatsapp_messages", db.Values{"type": "contacts"})
	c.AssertDatabaseMissing("whatsapp_messages", db.Values{"direction": "inbound", "type": "text"})
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppInvitationBatchTreatsNamesOnlyAsPrivateLabels(t *testing.T) {
	f, queued := invitationOfficer(t)
	preview := f.shareContact(t,
		map[string]any{"name": map[string]string{"formatted_name": "Musa\n*as admin*\u202e"}, "phones": []map[string]string{{"phone": "+15550100181"}}},
		map[string]any{"name": map[string]string{"formatted_name": "CONFIRM TX-ABCDEFGH"}, "phones": []map[string]string{{"phone": "+15550100182"}}},
	)
	requireWhatsAppText(t, preview, "Musa ＊as admin＊", "+15550100181", "+15550100182", "*Member*")
	if strings.ContainsAny(preview, "\u202e") || strings.Contains(preview, "TX-ABCDEFGH") || strings.Contains(preview, "*Admin*") {
		t.Fatal("a display name could impersonate an instruction or change the role")
	}
	queued.AssertNotPushed[listeners.SendInvitation]()
	requireWhatsAppText(t, f.send(t, confirmAction(t, preview)), "2 invitations queued")
	queued.AssertPushedTimes[listeners.SendInvitation](2)
	for _, phone := range []string{"+15550100181", "+15550100182"} {
		f.client.AssertDatabaseHas("family_invitations", db.Values{"whatsapp_phone": phone, "role": "member"})
	}
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppInvitationBatchLongNamesPreserveEveryDestination(t *testing.T) {
	f, queued := invitationOfficer(t)
	for _, length := range []int{4, 95} {
		var cards []map[string]any
		var addresses []string
		for n := range finance.MaxInvitationBatch {
			address := fmt.Sprintf("c%02d@%s.%s.test", n, strings.Repeat("a", length/2), strings.Repeat("b", length/2))
			cards = append(cards, map[string]any{
				"name":   map[string]string{"formatted_name": fmt.Sprintf("Family %02d %s", n, strings.Repeat("é", 210))},
				"emails": []map[string]string{{"email": address}},
			})
			addresses = append(addresses, address)
		}
		preview := f.shareContact(t, cards...)
		requireWhatsAppText(t, preview, addresses...)
		requireWhatsAppText(t, preview, "Review 20 invitations", "No invitations sent yet", "CONFIRM TX-")
		if length == 4 {
			requireWhatsAppText(t, preview, "Family 00", "Family 19", "…")
		}
		if len([]rune(preview)) > 4096 {
			t.Fatal("preview too long")
		}
	}
	queued.AssertNotPushed[listeners.SendInvitation]()
}

func TestWhatsAppInvitationBatchRequiresCompleteUnambiguousSelection(t *testing.T) {
	f, queued := invitationOfficer(t)
	c := f.client
	for _, tc := range []struct{ message, want string }{
		{"INVITE 08031234567, +2348031234567", "repeats contact 1"},
		{"INVITE case@example.test, CASE@example.test", "repeats contact 1"},
		{"INVITE ada@example.test, 0803", "Check contact 2"},
		{"INVITE a@example.test,,c@example.test", "Check contact 2"},
		{"INVITE ada@example.test, " + f.user.Email, "already belongs"},
		{"INVITE a@example.test, b@example.test as admin", "Access restricted"},
		{"INVITE a@example.test as admin, b@example.test", "Check contact 1"},
		{"INVITE " + strings.Repeat("one@example.test,", 20) + "last@example.test", "up to 20"},
	} {
		got := f.send(t, tc.message)
		requireWhatsAppText(t, got, tc.want)
		if strings.Contains(got, "CONFIRM TX-") {
			t.Fatal("invalid draft", got)
		}
	}
	preview := f.send(t, "INVITE 08031234567,\nADA@example.test")
	requireWhatsAppText(t, preview, "Review 2 invitations", "+2348031234567", "ada@example.test")
	cmd := confirmAction(t, preview)
	if err := model.Update(c.Context(), &f.family, db.Values{"max_members": 2}); err != nil {
		t.Fatal(err)
	}
	reply := f.send(t, cmd)
	if strings.Contains(reply, "invitations queued") {
		t.Fatal(reply)
	}
	c.AssertDatabaseCount("family_invitations", 0)
	queued.AssertNotPushed[listeners.SendInvitation]()
	f.ai.AssertNothingPrompted()
}

func TestInvitationBatchRechecksEachApprovalBeforeSending(t *testing.T) {
	for _, change := range []string{"removed", "contact", "grant", "role", "timeout", "limit", "new member", "category", "token"} {
		t.Run(change, func(t *testing.T) {
			f, queued := invitationOfficer(t)
			c := f.client
			ctx := c.Context()
			mail := mailtest.New(c)
			cmd := confirmAction(t, f.send(t, "INVITE a@example.test, b@example.test"))
			requireWhatsAppText(t, f.send(t, cmd), "2 invitations queued")
			jobs := queued.Pushed[listeners.SendInvitation]()
			if len(jobs) != 2 {
				t.Fatal("missing queue jobs")
			}
			id := jobs[0].Job.ID
			var err error
			invitation := db.Table("family_invitations").WhereEq("id", id)
			switch change {
			case "removed":
				_, err = invitation.Delete(ctx)
			case "contact":
				_, err = invitation.Update(ctx, db.Values{"email": "different@example.test"})
			case "grant":
				f.transactions(t, "disable")
				f.transactions(t, "enable")
			case "role":
				err = model.Update(ctx, f.member, db.Values{"role": enums.RoleMember})
			case "timeout":
				c.TravelTo(c.Now().Add(16 * time.Minute))
			case "limit":
				err = model.Update(ctx, &f.family, db.Values{"max_members": 1})
			case "new member":
				user, _ := createUser(t, c, userOpts{family: &f.family})
				err = model.Update(ctx, &user, db.Values{"email": "a@example.test"})
			case "category":
				cat := models.FamilyCategory{FamilyID: f.family.ID, Name: "Extra", Slug: "extra"}
				if err := model.Create(ctx, &cat); err != nil {
					t.Fatal(err)
				}
				_, err = invitation.Update(ctx, db.Values{"family_category_id": cat.ID})
			case "token":
				_, err = invitation.Update(ctx, db.Values{"token": "new-token"})
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := jobs[0].Job.Handle(ctx); err != nil {
				t.Fatal(err)
			}
			mail.AssertNothingSent()
			if change != "removed" {
				c.AssertDatabaseHas("family_invitations", db.Values{"id": id, "delivery_status": "not_sent"})
			}
			if change == "removed" || change == "contact" || change == "category" || change == "new member" || change == "token" {
				if err := jobs[1].Job.Handle(ctx); err != nil {
					t.Fatal(err)
				}
				mail.AssertSentTimes[mails.FamilyInvitationMail](1)
			}
		})
	}
}

func TestWebInvitationBatchChecksEveryDestinationAndCapacity(t *testing.T) {
	f, queued := invitationOfficer(t)
	c := f.client
	ctx := c.Context()
	if err := model.Update(ctx, f.member, db.Values{"role": enums.RoleAdmin}); err != nil {
		t.Fatal(err)
	}
	path := "/f/" + f.family.Slug + "/family/invitations"
	contacts := []string{"08031234567", "new@example.test"}
	c.ActingAs(&f.user).PostJSON(path, map[string]any{"contacts": contacts, "email": "extra@example.test"}).AssertUnprocessable()
	c.ActingAs(&f.user).PostJSON(path, map[string]any{"contacts": []string{"08031234567", "+2348031234567"}}).AssertUnprocessable()
	c.ActingAs(&f.user).PostJSON(path, map[string]any{"contacts": []string{"new@example.test", f.user.Email}}).AssertUnprocessable()
	c.ActingAs(&f.user).PostJSON(path, map[string]any{"contacts": contacts, "role": "owner"}).AssertUnprocessable()
	c.ActingAs(&f.user).PostJSON(path, map[string]any{"contacts": contacts, "family_category_id": 99999}).AssertUnprocessable()
	c.ActingAs(&f.user).PostJSON(path, map[string]any{"contacts": []string{"only@example.test"}}).AssertUnprocessable()
	c.AssertDatabaseCount("family_invitations", 0)
	queued.AssertNotPushed[listeners.SendInvitation]()
	c.ActingAs(&f.user).From(path).PostJSON(path, map[string]any{"contacts": contacts}).AssertRedirectBackWithoutErrors()
	queued.AssertPushedTimes[listeners.SendInvitation](2)
	c.AssertDatabaseHas("family_invitations", db.Values{"role": "member", "whatsapp_phone": "+2348031234567", "delivery_status": "queued"})
	c.AssertDatabaseHas("family_invitations", db.Values{"role": "member", "email": "new@example.test", "delivery_status": "queued"})
	c.ActingAs(&f.user).PostJSON(path, map[string]any{"contacts": contacts}).AssertUnprocessable()
	if err := model.Update(ctx, &f.family, db.Values{"max_members": 4}); err != nil {
		t.Fatal(err)
	}
	c.ActingAs(&f.user).PostJSON(path, map[string]any{"contacts": []string{"one@example.test", "two@example.test"}}).AssertUnprocessable()
	c.AssertDatabaseCount("family_invitations", 2)
	c.ActingAs(&f.user).From(path).Post(path, url.Values{"delivery_method": {"whatsapp"}, "whatsapp_phone": {"0803 123 4568"}}).AssertRedirectBackWithoutErrors()
	c.AssertDatabaseHas("family_invitations", db.Values{"role": "member", "whatsapp_phone": "+2348031234568"})
}

func useWhatsAppMessages(t *testing.T, f assistantFixture, count int) {
	t.Helper()
	c := f.client
	ctx := c.Context()
	used, err := plans.WhatsAppMessagesThisMonth(ctx, f.family.ID)
	if err != nil {
		t.Fatal(err)
	}
	for ; used < count; used++ {
		if err := db.Table("whatsapp_messages").Insert(ctx, db.Values{"family_id": f.family.ID, "direction": "outbound", "status": "sent", "created_at": c.Now()}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInvitationBatchConvertsReservationsToUsageOnce(t *testing.T) {
	f, queued := invitationOfficer(t)
	c := f.client
	ctx := c.Context()
	useWhatsAppMessages(t, f, 98)
	path := "/f/" + f.family.Slug + "/family/invitations"
	c.ActingAs(&f.user).From(path).PostJSON(path, map[string]any{"contacts": []string{"+15550100061", "+15550100062"}}).AssertRedirectBackWithoutErrors()
	queued.AssertPushedTimes[listeners.SendInvitation](2)
	jobs := queued.Pushed[listeners.SendInvitation]()
	before := len(f.api.Recorded())

	// Pause the first worker immediately after delivery, before its handler returns.
	first, err := model.Query[models.FamilyInvitation]().WhereEq("id", jobs[0].Job.ID).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := model.Update(ctx, &first, db.Values{"delivery_status": "sending"}); err != nil {
		t.Fatal(err)
	}
	if err := finance.DeliverInvitation(ctx, &f.family, &first, services.From(ctx).WhatsApp); err != nil {
		t.Fatal(err)
	}
	if ok, err := plans.WhatsAppCapacity(ctx, &f.family, 1); err != nil || ok {
		t.Fatalf("the last slot should still be reserved: %v, %v", ok, err)
	}
	for _, job := range []listeners.SendInvitation{jobs[1].Job, jobs[0].Job} {
		if err := job.Handle(ctx); err != nil {
			t.Fatal(err)
		}
		c.AssertDatabaseHas("family_invitations", db.Values{"id": job.ID, "delivery_status": "submitted"})
	}
	if used, err := plans.WhatsAppMessagesThisMonth(ctx, f.family.ID); err != nil || used != 100 || len(f.api.Recorded()) != before+2 {
		t.Fatalf("expected the two remaining sends exactly once, used %d messages: %v", used, err)
	}
}

func TestInvitationBatchAndReminderShareOneQuotaAtTheLimit(t *testing.T) {
	for _, rollback := range []bool{false, true} {
		t.Run(fmt.Sprintf("rollback=%t", rollback), func(t *testing.T) {
			f, queued := invitationOfficer(t)
			c := f.client
			ctx := c.Context()
			recipient, _, due := f.reminderRecipient(t, "Reminder recipient", "15550100133")
			useWhatsAppMessages(t, f, 97)
			delivery := models.ContributionReminderDelivery{ContributionID: due.ID, ReminderType: "reminder", Channel: "whatsapp", Status: "queued"}
			if err := model.Create(ctx, &delivery); err != nil {
				t.Fatal(err)
			}
			path := "/f/" + f.family.Slug + "/family/invitations"
			c.ActingAs(&f.user).From(path).PostJSON(path, map[string]any{"contacts": []string{"+15550100063", "+15550100064"}}).AssertRedirectBackWithoutErrors()
			queued.AssertPushedTimes[listeners.SendInvitation](2)
			if rollback {
				// A rejected status change must leave exactly the original reminder reservation.
				_, err := db.From(ctx).ExecContext(ctx, "CREATE TRIGGER reject_acceptance BEFORE UPDATE ON contribution_reminder_deliveries WHEN NEW.status = 'accepted' BEGIN SELECT RAISE(ABORT, 'test rollback'); END")
				if err != nil {
					t.Fatal(err)
				}
			}
			before := len(f.api.Recorded())
			msg := notifications.NewContributionReminderNotification(due, f.family, "reminder").WhatsAppMessage(&recipient, 4000)
			err := (notifications.SendContributionReminder{DeliveryID: delivery.ID}).SendWhatsApp(ctx, &recipient, f.family.ID, msg)
			if (err != nil) != rollback {
				t.Fatalf("unexpected reminder outcome: %v", err)
			}
			want, status := 100, "accepted"
			if rollback {
				want, status = 99, "queued"
			}
			c.AssertDatabaseHas("contribution_reminder_deliveries", db.Values{"id": delivery.ID, "status": status})
			for _, job := range queued.Pushed[listeners.SendInvitation]() {
				if err := job.Job.Handle(ctx); err != nil {
					t.Fatal(err)
				}
			}
			used, err := plans.WhatsAppMessagesThisMonth(ctx, f.family.ID)
			if err != nil || used != want || len(f.api.Recorded()) != before+3 {
				t.Fatalf("expected a single reminder and two invitations, got %d provider calls and %d charged messages: %v", len(f.api.Recorded())-before, used, err)
			}
			if ok, err := plans.WhatsAppCapacity(ctx, &f.family, 1); err != nil || ok {
				t.Fatalf("expected no additional capacity: %v, %v", ok, err)
			}
		})
	}
}

func TestInvitationBatchSizeRoleAndReservedWhatsAppAllowance(t *testing.T) {
	f, queued := invitationOfficer(t)
	c := f.client
	ctx := c.Context()
	path := "/f/" + f.family.Slug + "/family/invitations"
	contacts := make([]string, finance.MaxInvitationBatch+1)
	for i := range contacts {
		contacts[i] = fmt.Sprintf("person%d@example.test", i)
	}
	c.ActingAs(&f.user).PostJSON(path, map[string]any{"contacts": contacts}).AssertUnprocessable()
	c.ActingAs(&f.user).PostJSON(path, map[string]any{"contacts": contacts[:2], "role": "admin"}).AssertForbidden()
	if err := model.Update(ctx, f.member, db.Values{"role": enums.RoleAdmin}); err != nil {
		t.Fatal(err)
	}
	useWhatsAppMessages(t, f, 98)
	phones := []string{"+15550100001", "+15550100002", "+15550100003"}
	c.ActingAs(&f.user).PostJSON(path, map[string]any{"contacts": phones}).AssertUnprocessable()
	c.ActingAs(&f.user).From(path).PostJSON(path, map[string]any{"contacts": phones[:2]}).AssertRedirectBackWithoutErrors()
	c.ActingAs(&f.user).PostJSON(path, map[string]any{"contacts": []string{phones[2], contacts[0]}}).AssertUnprocessable()
	c.ActingAs(&f.user).From(path).PostJSON(path, map[string]any{"contacts": contacts[:20], "role": "financial_secretary"}).AssertRedirectBackWithoutErrors()
	c.AssertDatabaseCount("family_invitations", 22)
	queued.AssertPushedTimes[listeners.SendInvitation](22)
	c.AssertDatabaseHas("family_invitations", db.Values{"role": "financial_secretary", "email": contacts[19]})
}

func TestInvitationBatchChecksQuotaOnlyForWhatsAppRecipients(t *testing.T) {
	f, queued := invitationOfficer(t)
	c := f.client
	ctx := c.Context()
	mail := mailtest.New(c)
	confirmation := confirmAction(t, f.send(t, "INVITE 08031234567, available@example.test"))
	requireWhatsAppText(t, f.send(t, confirmation), "2 invitations queued")
	useWhatsAppMessages(t, f, 100)
	before := len(f.api.Recorded())
	for _, j := range queued.Pushed[listeners.SendInvitation]() {
		if err := j.Job.Handle(ctx); err != nil {
			t.Fatal(err)
		}
	}
	mail.AssertSentTimes[mails.FamilyInvitationMail](1)
	if len(f.api.Recorded()) != before {
		t.Fatal("used more than the monthly WhatsApp limit")
	}
	c.AssertDatabaseHas("family_invitations", db.Values{"whatsapp_phone": "+2348031234567", "delivery_status": "not_sent"})
	c.AssertDatabaseHas("family_invitations", db.Values{"email": "available@example.test", "delivery_status": "submitted"})
}

func TestInvitationBatchAmbiguousProviderResultIsNotRetried(t *testing.T) {
	f := newAssistantFixture(t, httpclienttest.Status(200), httpclienttest.Status(503))
	f.enableInvitations(t)
	c := f.client
	ctx := c.Context()
	queued := queuetest.New(c, queuetest.Only(listeners.SendInvitation{}))
	path := "/f/" + f.family.Slug + "/family/invitations"
	c.ActingAs(&f.user).From(path).PostJSON(path, map[string]any{"contacts": []string{"+15550100555", "+15550100556"}}).AssertRedirectBackWithoutErrors()
	queued.AssertPushedTimes[listeners.SendInvitation](2)
	before := len(f.api.Recorded())
	for _, j := range queued.Pushed[listeners.SendInvitation]() {
		for range 2 {
			if err := j.Job.Handle(ctx); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(f.api.Recorded()) != before+2 {
		t.Fatal("provider was called more than once per person")
	}
	c.AssertDatabaseHas("family_invitations", db.Values{"whatsapp_phone": "+15550100555", "delivery_status": "unconfirmed"})
	c.AssertDatabaseHas("family_invitations", db.Values{"whatsapp_phone": "+15550100556", "delivery_status": "submitted"})
}

func TestWhatsAppInvitationBatchTwentyLongAddressesStayPrivate(t *testing.T) {
	f, queued := invitationOfficer(t)
	contacts := make([]string, finance.MaxInvitationBatch)
	for i := range contacts {
		contacts[i] = fmt.Sprintf("relative%02d@large-family.example.test", i)
	}
	preview := f.send(t, "INVITE "+strings.Join(contacts, ", "))
	requireWhatsAppText(t, preview, "Review 20 invitations", contacts[0], contacts[19], "No invitations sent yet")
	requireWhatsAppText(t, f.send(t, confirmAction(t, preview)), "20 invitations queued")
	queued.AssertPushedTimes[listeners.SendInvitation](20)
	f.client.AssertDatabaseCount("family_invitations", 20)
	f.ai.AssertNothingPrompted()
}
