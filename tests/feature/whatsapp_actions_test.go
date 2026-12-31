package feature_test

import (
	"strings"
	"testing"
	"time"

	"go.laravel.com/aitest"
	"go.laravel.com/db"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"app/agents"
	"app/enums"
	"app/listeners"
	"app/mails"
	"app/whatsapp/assistant"
)

func TestWhatsAppActionInvitesFromNaturalTextWithoutSendingContactDetailsToAI(t *testing.T) {
	f, queued := invitationOfficer(t)
	emails := mailtest.New(f.client)
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "invite"}))
	msg := "I'd like my cousins to join our family. Can you reach them at ada+family@example.test and 0803 123 4567?"
	preview := f.send(t, msg)
	requireWhatsAppText(t, preview, "Review 2 invitations", "ada+family@example.test", "+2348031234567", "*Member*")
	f.ai.AssertPrompted(func(r aitest.RecordedRequest) bool {
		prompt := r.LastUserText()
		return strings.Count(prompt, "[contact]") == 2 && !strings.ContainsAny(prompt, "@0123456789") &&
			!strings.Contains(prompt, "ada+family") && len(r.Request.Tools) == 0 && len(r.Request.Messages) == 1
	})
	f.client.AssertDatabaseCount("family_invitations", 0).AssertDatabaseMissing("whatsapp_messages", db.Values{"body": msg})
	emails.AssertNothingSent()
	cmd := confirmAction(t, preview)
	requireWhatsAppText(t, f.send(t, cmd), "2 invitations")
	requireWhatsAppText(t, f.send(t, cmd), "No matching confirmation")
	queued.AssertPushedTimes[listeners.SendInvitation](2)
	for _, push := range queued.Pushed[listeners.SendInvitation]() {
		if err := push.Job.Handle(f.client.Context()); err != nil {
			t.Fatal(err)
		}
	}
	emails.AssertSentTimes[mails.FamilyInvitationMail](1)
	f.client.AssertDatabaseCount("family_invitations", 2).
		AssertDatabaseHas("family_invitations", db.Values{"email": "ada+family@example.test", "role": enums.RoleMember}).
		AssertDatabaseHas("family_invitations", db.Values{"whatsapp_phone": "+2348031234567", "role": enums.RoleMember})
	f.ai.AssertPromptedCount(1)
}

func TestWhatsAppActionInvitationAsksForMissingContactAndForgetsIt(t *testing.T) {
	f := newAssistantFixture(t)
	f.enableInvitations(t)
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "invite"}))
	requireWhatsAppText(t, f.send(t, "Could you add my sister to this family?"), "number or email", "Member")
	preview := f.send(t, "sister@example.test")
	requireWhatsAppText(t, preview, "Review invitation", "sister@example.test", "Member")
	confirmAction(t, preview)
	requireWhatsAppText(t, f.send(t, "CANCEL"), "Draft cleared")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "invite"}))
	requireWhatsAppText(t, f.send(t, "Can my brother join the family too?"), "number or email")
	f.client.Travel(5 * time.Minute)
	if got := f.send(t, "brother@example.test"); strings.Contains(got, "CONFIRM TX-") {
		t.Fatal("expired question accepted a destination", got)
	}
	f.ai.AssertPromptedCount(2)
	f.client.AssertDatabaseCount("family_invitations", 0).AssertDatabaseHas("whatsapp_assistant_links", db.Values{"pending_transaction": nil})
}

func TestWhatsAppActionReminderTargetsOnlyTheNamedPerson(t *testing.T) {
	f, queued := reminderOfficer(t)
	f.reminderRecipient(t, "Ada Okafor", "15550100131")
	f.reminderRecipient(t, "Ben Stone", "15550100132")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "remind", Member: "Ada Okafor", Year: 2026, Month: 3}))
	preview := f.send(t, "Could you give Ada Okafor a gentle nudge about her dues for March?")
	requireWhatsAppText(t, preview, "WhatsApp reminder preview", "Ada Okafor", "March 2026", "Recipients · *1*")
	if strings.Contains(preview, "Ben Stone") {
		t.Fatal(preview)
	}
	queued.AssertNotPushed[assistant.SendReminder]()
	cmd := confirmAction(t, preview)
	requireWhatsAppText(t, f.send(t, cmd), "WhatsApp reminders queued")
	requireWhatsAppText(t, f.send(t, cmd), "No matching confirmation")
	queued.AssertPushedTimes[assistant.SendReminder](1)
	f.ai.AssertPromptedCount(1)
}

func TestWhatsAppActionReminderForTheGroupAndClarifyingMonth(t *testing.T) {
	f, queued := reminderOfficer(t)
	f.reminderRecipient(t, "Ada Okafor", "15550100131")
	f.reminderRecipient(t, "Ben Stone", "15550100132")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "remind_all"}))
	requireWhatsAppText(t, f.send(t, "Please follow up with everyone who still owes."), "Which contribution month")
	preview := f.send(t, "This month")
	requireWhatsAppText(t, preview, "WhatsApp reminder preview", "Ada Okafor", "Ben Stone", "Recipients · *2*")
	requireWhatsAppText(t, f.send(t, "CANCEL"), "Draft cleared")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "remind_all", Year: 2026, Month: 3}))
	preview = f.send(t, "Please remind everyone who's behind on their contributions for this month.")
	requireWhatsAppText(t, preview, "Recipients · *2*", "March 2026")
	queued.AssertNotPushed[assistant.SendReminder]()
	f.ai.AssertPromptedCount(2)
}

func TestWhatsAppActionReminderCannotExpandOrInventRecipients(t *testing.T) {
	f, queued := reminderOfficer(t)
	f.reminderRecipient(t, "Ada Okafor", "15550100131")
	f.reminderRecipient(t, "Ben Stone", "15550100132")
	for _, tc := range []struct{ text, intent, member string }{
		{"Could you give Ada Okafor a nudge for March?", "remind_all", ""},
		{"Give everyone except Ada a nudge for March", "remind_all", ""},
		{"Please follow up with our Lagos branch for March", "remind_all", ""},
		{"Please follow up with everyone in the Lagos branch for March", "remind_all", ""},
		{"Please follow up with everyone in Lagos for March", "remind_all", ""},
		{"Please follow up with Lagos members who owe for March", "remind_all", ""},
		{"Please follow up with everyone who paid for March", "remind_all", ""},
		{"Please follow up with all unpaid members whose last name is Stone for March", "remind_all", ""},
		{"Give Ben Stone a nudge for March", "remind", "Ada Okafor"},
		{"Give her a nudge about March", "remind_previous", ""},
		{"Did you already send everyone reminders for March?", "remind_all", ""},
	} {
		f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: tc.intent, Member: tc.member, Year: 2026, Month: 3}))
		got := f.send(t, tc.text)
		if strings.Contains(got, "CONFIRM TX-") || strings.Contains(got, "Recipients ·") {
			t.Fatal("unexpected reminder preview", tc.text, got)
		}
	}
	queued.AssertNotPushed[assistant.SendReminder]()
	f.client.AssertDatabaseHas("whatsapp_assistant_links", db.Values{"pending_transaction": nil})
}

func TestWhatsAppActionPaymentFromConversationalAmountAndMethod(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	c.TravelTo(time.Date(2026, 3, 28, 12, 0, 0, 0, time.UTC))
	f.treasurer(t)
	f.transactions(t, "enable")
	_, member := f.payer(t)
	c.ActingAs(&f.user).GetJSON(waSettings).AssertOK().AssertJSONPath("canRecordPayment", true)
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "record_payment", Amount: "4000", Member: "Ada Okafor"}))
	preview := f.send(t, "Payment from Ada Okafor came in today, please log ₦4,000 in cash.")
	requireWhatsAppText(t, preview, "Record contribution payment", "Ada Okafor", "NGN 4,000.00", "Cash", "28 Mar 2026")
	c.AssertDatabaseCount("payment_batches", 0)
	cmd := confirmAction(t, preview)
	requireWhatsAppText(t, f.send(t, cmd), "Payment recorded")
	requireWhatsAppText(t, f.send(t, cmd), "No matching confirmation")
	c.AssertDatabaseCount("payment_batches", 1).AssertDatabaseHas("payment_batches", db.Values{"family_membership_id": member.ID, "total_amount": 4000, "method": "cash"})
}

func TestWhatsAppActionInvitationRolesAreExplicitAndAuthorized(t *testing.T) {
	f := newAssistantFixture(t)
	f.enableInvitations(t)
	msg := "Please bring my brother into the family at ben@example.test as an admin."
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "invite"}))
	requireWhatsAppText(t, f.send(t, msg), "Access restricted")
	if err := model.Update(f.client.Context(), f.member, db.Values{"role": enums.RoleAdmin}); err != nil {
		t.Fatal(err)
	}
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "invite"}))
	preview := f.send(t, msg)
	requireWhatsAppText(t, preview, "ben@example.test", "Admin", "officer permissions")
	confirmAction(t, preview)
	f.client.AssertDatabaseCount("family_invitations", 0)
}

func TestWhatsAppActionUnspecifiedAudienceAlwaysAsksBeforePreparing(t *testing.T) {
	f, queued := reminderOfficer(t)
	f.reminderRecipient(t, "Ada Okafor", "15550100131")
	f.reminderRecipient(t, "Ben Stone", "15550100132")
	requireWhatsAppText(t, f.send(t, "Can you send a reminder for March?"), "Who should I remind")
	requireWhatsAppText(t, f.send(t, "Ada Okafor"), "March 2026", "Recipients · *1*")
	requireWhatsAppText(t, f.send(t, "CANCEL"), "Draft cleared")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "remind_all", Year: 2026, Month: 3}))
	requireWhatsAppText(t, f.send(t, "Please follow up with everyone who has not paid for March."), "March 2026", "Recipients · *2*")
	queued.AssertNotPushed[assistant.SendReminder]()
	f.ai.AssertPromptedCount(1)
}

func TestWhatsAppActionNudgesUseOnlyTheRecentMemberOrUnpaidList(t *testing.T) {
	f, queued := reminderOfficer(t)
	f.reminderRecipient(t, "Ada Okafor", "15550100131")
	f.reminderRecipient(t, "Ben Stone", "15550100132")
	requireWhatsAppText(t, f.send(t, "MEMBER Ada Okafor 2026-03"), "Ada Okafor", "March 2026")
	q := aitest.Structured(agents.WhatsAppQuestion{Intent: "remind_previous"})
	f.ai.Respond(q)
	preview := f.send(t, "And give her a gentle nudge please")
	requireWhatsAppText(t, preview, "March 2026", "Recipients · *1*", "Ada Okafor")
	requireWhatsAppText(t, f.send(t, "CANCEL"), "Draft cleared")
	requireWhatsAppText(t, f.send(t, "UNPAID 2026-03"), "Ada Okafor", "Ben Stone")
	f.mockAudio(voiceNote)
	transcripts := aitest.FakeTranscriptions(f.client).Respond("Would you follow up with them for me?").PreventStray()
	f.ai.Respond(q)
	preview = f.incoming(t, waPhone, "456", f.note())
	requireWhatsAppText(t, preview, "Recipients · *2*", "Ada Okafor", "Ben Stone")
	transcripts.Respond(confirmAction(t, preview))
	requireWhatsAppText(t, f.incoming(t, waPhone, "456", f.note()), "Please type that action")
	requireWhatsAppText(t, f.send(t, "CANCEL"), "Draft cleared")
	requireWhatsAppText(t, f.send(t, "UNPAID 2026-03"), "Ada Okafor")
	f.client.Travel(5 * time.Minute)
	f.ai.Respond(q)
	requireWhatsAppText(t, f.send(t, "Please chase them up"), "Who should I remind")
	queued.AssertNotPushed[assistant.SendReminder]()
	f.ai.AssertPromptedCount(3)
}

func TestWhatsAppActionPaymentRequiresAnUnambiguousDateMethodAndAmount(t *testing.T) {
	f := newAssistantFixture(t)
	f.client.TravelTo(time.Date(2026, 3, 28, 12, 0, 0, 0, time.UTC))
	f.treasurer(t)
	f.transactions(t, "enable")
	f.payer(t)
	q := agents.WhatsAppQuestion{Intent: "record_payment", Amount: "4000", Member: "Ada Okafor"}
	for _, day := range []string{"yesterday", "27 March 2026", "2026-03-27"} {
		q.PaidOn = day
		f.ai.Respond(aitest.Structured(q))
		preview := f.send(t, "Please credit Ada Okafor's bank transfer of 4,000 on "+day)
		requireWhatsAppText(t, preview, "Record contribution payment", "27 Mar 2026", "Bank Transfer")
		confirmAction(t, preview)
		requireWhatsAppText(t, f.send(t, "CANCEL"), "Draft cleared")
	}
	f.client.Travel(time.Minute)
	for _, tc := range []struct{ text, day string }{
		{"Please record Ada Okafor's 4000 transfer", "yesterday"},
		{"Please record Ada Okafor's 4000 transfer the day before yesterday", "yesterday"},
		{"Please record Ada Okafor's 4000 transfer today or yesterday", "yesterday"},
		{"Please record Ada Okafor's 4000 on 2026-04-01", "2026-04-01"},
		{"Don't record Ada Okafor's 4000 in cash", ""},
		{"Did you record Ada Okafor's 4000 in cash?", ""},
		{"Please record Ada Okafor's 4000 by card", ""},
		{"Please record Ada Okafor's 4000 by cash or bank transfer", ""},
		{"Please record Ada Okafor's USD4000 transfer", ""},
		{"Please record Ada Okafor's 4000 or 5000 transfer", ""},
	} {
		q.PaidOn = tc.day
		f.ai.Respond(aitest.Structured(q))
		requireWhatsAppText(t, f.send(t, tc.text), "Check the details")
	}
	f.ai.AssertPromptedCount(13)
	f.client.AssertDatabaseCount("payment_batches", 0).AssertDatabaseHas("whatsapp_assistant_links", db.Values{"pending_transaction": nil})
}

func TestWhatsAppActionNeverAcceptsModelContactDetailsOrInferredRoles(t *testing.T) {
	f, queued := invitationOfficer(t)
	for _, proposal := range []agents.WhatsAppQuestion{
		{Intent: "invite", Member: "someone@example.test"},
		{Intent: "invite", Description: "admin"},
		{Intent: "record_payment", Amount: "1000", Member: "Ada"},
	} {
		f.ai.Respond(aitest.Structured(proposal))
		requireWhatsAppText(t, f.send(t, "Would you help my sister join us on 08031234567?"), "Nothing has been sent")
	}
	requireWhatsAppText(t, f.send(t, "Invite a@example.test and b@example.test"), "Review 2 invitations", "a@example.test", "b@example.test", "*Member*")
	f.ai.AssertPromptedCount(3)
	queued.AssertNotPushed[listeners.SendInvitation]()
	f.client.AssertDatabaseCount("family_invitations", 0)
}

func TestWhatsAppActionNeedsOfficerPermissionAndConsentEvenWhenTheModelProposesIt(t *testing.T) {
	f := newAssistantFixture(t)
	f.connect(t)
	f.payer(t)
	current := f.client.Context()
	for _, want := range []string{"Access restricted", "Enable transactions"} {
		f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "record_payment", Member: "Ada Okafor", Amount: "4000"}))
		requireWhatsAppText(t, f.send(t, "Can you credit Ada Okafor with 4000 in cash?"), want)
		f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "remind", Member: "Ada Okafor", Month: 3, Year: 2026}))
		requireWhatsAppText(t, f.send(t, "Give Ada Okafor a nudge for March 2026"), want)
		requireWhatsAppText(t, f.send(t, "Would you add my cousin at ada@example.test?"), want)
		if want == "Access restricted" {
			if err := model.Update(current, f.member, db.Values{"role": enums.RoleFinancialSecretary}); err != nil {
				t.Fatal(err)
			}
		}
	}
	f.ai.AssertPromptedCount(4)
	f.client.AssertDatabaseCount("family_invitations", 0).AssertDatabaseCount("payment_batches", 0).
		AssertDatabaseCount("contribution_reminder_deliveries", 0).AssertDatabaseHas("whatsapp_assistant_links", db.Values{"pending_transaction": nil})
}

func TestWhatsAppActionModelCannotConfirmARequestOrCarryARecipientToADifferentAction(t *testing.T) {
	f := newAssistantFixture(t)
	f.treasurer(t)
	f.transactions(t, "enable")
	f.payer(t)
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "payment_details"}))
	requireWhatsAppText(t, f.send(t, "Please log Ada Okafor's contribution."), "Who paid and how much")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "record_payment", Member: "Ada Okafor", Amount: "4000"}))
	requireWhatsAppText(t, f.send(t, "Put her down for 4000."), "Check the details")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "record_payment", Member: "Ada Okafor", Amount: "4000"}))
	cmd := confirmAction(t, f.send(t, "Please put down 4000 for Ada Okafor."))
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "confirm"}))
	if got := f.send(t, "Yes, go ahead."); strings.Contains(got, "Payment recorded") {
		t.Fatal(got)
	}
	f.client.AssertDatabaseCount("payments", 0)
	f.transactions(t, "disable")
	requireWhatsAppText(t, f.send(t, cmd), "No matching confirmation")
	f.client.AssertDatabaseCount("payments", 0)
}

func TestWhatsAppActionChecksQualifiersBeforeTheReminderAudience(t *testing.T) {
	f, queued := reminderOfficer(t)
	f.reminderRecipient(t, "Ada Okafor", "15550100131")
	f.reminderRecipient(t, "Ben Stone", "15550100132")
	for _, msg := range []string{"In Lagos, nudge everyone who owes for March 2026", "For our new joiners, follow up with everyone for March 2026", "For Ada Okafor please nudge all unpaid members in March 2026"} {
		f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "remind_all", Year: 2026, Month: 3}))
		requireWhatsAppText(t, f.send(t, msg), "Who should I remind")
	}
	requireWhatsAppText(t, f.send(t, "UNPAID 2026-03"), "Ada Okafor", "Ben Stone")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "remind_previous"}))
	requireWhatsAppText(t, f.send(t, "For the Lagos area, could you follow up with them?"), "Who should I remind")
	f.client.AssertDatabaseHas("whatsapp_assistant_links", db.Values{"pending_transaction": nil})
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "remind_all", Month: 3, Year: 2026}))
	requireWhatsAppText(t, f.send(t, "For March 2026, could you give everyone who owes a friendly nudge?"), "March 2026", "Recipients · *2*")
	f.ai.AssertPromptedCount(5)
	queued.AssertNotPushed[assistant.SendReminder]()
}

func TestWhatsAppActionPaymentAmountsAreNotInvitationDestinations(t *testing.T) {
	f := newAssistantFixture(t)
	f.client.TravelTo(time.Date(2026, 3, 28, 12, 0, 0, 0, time.UTC))
	f.enableInvitations(t)
	ada, _ := f.payer(t)
	createContribution(t, f.client, f.family, ada, 2026, 2, 30000000)
	for _, tc := range []struct{ msg, amount, formatted string }{
		{"Please record 1000000 in cash from member Ada Okafor", "1000000", "1,000,000.00"},
		{"Add a payment of 8200000 for Ada Okafor", "8200000", "8,200,000.00"},
		{"Credit member Ada Okafor with NGN 10000000.00 by transfer", "10000000.00", "10,000,000.00"},
	} {
		f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "record_payment", Member: "Ada Okafor", Amount: tc.amount}))
		preview := f.send(t, tc.msg)
		requireWhatsAppText(t, preview, "Record contribution payment", "Ada Okafor", tc.formatted)
		requireWhatsAppText(t, f.send(t, "CANCEL"), "Draft cleared")
	}
	f.ai.AssertPromptedCount(3)
	f.client.AssertDatabaseCount("family_invitations", 0).AssertDatabaseCount("payment_batches", 0)
}

func TestWhatsAppActionMasksLocalInvitationEvenWhenItLooksLikeAnAmount(t *testing.T) {
	f := newAssistantFixture(t)
	if err := model.Update(f.client.Context(), &f.family, db.Values{"currency": "QAR"}); err != nil {
		t.Fatal(err)
	}
	f.enableInvitations(t)
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "invite"}))
	requireWhatsAppText(t, f.send(t, "Could you add my brother using 55551234 so he can pay his dues?"), "Review invitation", "+97455551234", "Member")
	f.ai.AssertPrompted(func(r aitest.RecordedRequest) bool {
		return strings.Contains(r.LastUserText(), "[contact]") && !strings.Contains(r.LastUserText(), "55551234")
	})
	f.client.AssertDatabaseCount("family_invitations", 0)
}

func TestWhatsAppActionKeepsUnlinkedInvitationsPrivateWithoutSwallowingInboxMessages(t *testing.T) {
	f := newAssistantFixture(t)
	invite := "Please add my brother to the family at ada@example.test"
	ordinary := "My new phone number is +15550100554"
	f.send(t, invite)
	f.send(t, ordinary)
	f.client.AssertDatabaseMissing("whatsapp_messages", db.Values{"body": invite}).
		AssertDatabaseHas("whatsapp_messages", db.Values{"body": ordinary, "family_id": f.family.ID, "user_id": f.user.ID})
	f.ai.AssertNothingPrompted()
}
