package feature_test

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"go.laravel.com/aitest"
	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"

	"app/agents"
	"app/enums"
	"app/models"
	"app/whatsapp/assistant"
)

func TestWhatsAppConversationClarifiesMemberAndKeepsThePeriod(t *testing.T) {
	f, queued := reminderOfficer(t)
	c := f.client
	ada, _, _ := f.reminderRecipient(t, "Ada Okafor", "15550100131")
	f.reminderRecipient(t, "Ada Taylor", "15550100132")
	createContribution(t, c, f.family, ada, 2025, 2, 2541)
	createContribution(t, c, f.family, ada, 2025, 3, 3941)
	requireWhatsAppText(t, f.send(t, "UNPAID 2025"), "Which month")
	requireWhatsAppText(t, f.send(t, "February"), "February 2025", "NGN 2,541.00")
	got := f.send(t, "What about Ada?")
	requireWhatsAppText(t, got, "More than one match", "full name")
	if strings.Contains(got, "Okafor") || strings.Contains(got, "NGN") {
		t.Fatal(got)
	}
	requireWhatsAppText(t, f.send(t, "Ada Okafor"), "February 2025", "NGN 2,541.00")
	requireWhatsAppText(t, f.send(t, "And March?"), "March 2025", "Ada Okafor", "NGN 3,941.00")
	preview := f.send(t, "Can you remind her?")
	requireWhatsAppText(t, preview, "WhatsApp reminder preview · March 2025", "Recipients · *1*", "Ada Okafor", "NGN 6,482.00", "follow-up")
	confirmAction(t, preview)
	queued.AssertNotPushed[assistant.SendReminder]()
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppReminderClarifiesMissingDetailsInsteadOfExpandingRecipients(t *testing.T) {
	f, queued := reminderOfficer(t)
	f.reminderRecipient(t, "Ada Okafor", "15550100131")
	f.reminderRecipient(t, "Ada Taylor", "15550100132")
	requireWhatsAppText(t, f.send(t, "remind them"), "Who should I remind")
	requireWhatsAppText(t, f.send(t, "Ada"), "More than one match")
	requireWhatsAppText(t, f.send(t, "Ada Okafor"), "Which contribution month", "Ada Okafor")
	f.client.AssertDatabaseHas("whatsapp_assistant_links", db.Values{"pending_transaction": nil})
	preview := f.send(t, "this month")
	requireWhatsAppText(t, preview, "Recipients · *1*", "Ada Okafor", "March 2026")
	if strings.Contains(preview, "Taylor") {
		t.Fatal(preview)
	}
	requireWhatsAppText(t, f.send(t, "CANCEL"), "Draft cleared")
	requireWhatsAppText(t, f.send(t, "REMIND"), "Which contribution month", "all eligible members")
	requireWhatsAppText(t, f.send(t, "March 2026"), "Recipients · *2*")
	requireWhatsAppText(t, f.send(t, "CANCEL"), "Draft cleared")
	requireWhatsAppText(t, f.send(t, "REMIND ALL except Ada 2026-03"), "No matching member")
	queued.AssertNotPushed[assistant.SendReminder]()
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppConversationUsesReferencesOnlyForTheCurrentMemberAndFamily(t *testing.T) {
	f, queued := reminderOfficer(t)
	c := f.client
	ctx := c.Context()
	ada, member, _ := f.reminderRecipient(t, "Ada Okafor", "15550100131")
	other := createFamily(t, c, familyOpts{name: "Next Family", slug: "next", planID: f.family.PlatformPlanID})
	addMembership(t, c, &other, &f.user, enums.RoleFinancialSecretary, nil)
	createContribution(t, c, f.family, ada, 2026, 2, 2398)
	requireWhatsAppText(t, f.send(t, "MEMBER Ada Okafor 2026-03"), "Ada Okafor")
	state := c.ActingAs(&f.user).GetJSON(waSettings).JSON[assistant.Status]()
	sealed, ok, err := cache.Get[string](ctx, fmt.Sprintf("wa-conversation:%d", state.LinkID))
	if err != nil || !ok || strings.Contains(sealed, "Ada") || strings.Contains(sealed, "15550100131") || strings.Contains(sealed, "4,000") {
		t.Fatal("conversation context not private", err)
	}
	if err := model.Update(ctx, member, db.Values{"display_name": "New Name"}); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.send(t, "and February?"), "New Name", "NGN 2,398.00")
	c.Travel(5 * time.Minute)
	requireWhatsAppText(t, f.send(t, "remind her"), "Who should I remind")
	f.send(t, "UNPAID March 2026")
	f.send(t, "SWITCH next")
	requireWhatsAppText(t, f.send(t, "what about February"), "Which records")
	f.send(t, "SWITCH first-family")
	requireWhatsAppText(t, f.send(t, "remind them"), "Who should I remind")
	f.send(t, "MEMBER New Name 2026-03")
	if err := model.Update(ctx, f.member, db.Values{"role": enums.RoleMember}); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.send(t, "And February?"), "Access restricted")
	requireWhatsAppText(t, f.send(t, "remind her"), "Access restricted")
	queued.AssertNotPushed[assistant.SendReminder]()
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppConversationClarifiesReceiptsWithoutChangingTheOrder(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	f.connect(t)
	due := createContribution(t, c, f.family, f.user, 2026, 3, 8000)
	first := f.payment(t, f.member, due, 1100, 7)
	f.payment(t, f.member, due, 2200, 8)
	requireWhatsAppText(t, f.send(t, "PAYMENTS"), "#7", "#8")
	requireWhatsAppText(t, f.send(t, "Show me the receipt"), "Which payment", "*2*")
	f.payment(t, f.member, due, 3300, 9)
	reply := f.send(t, "the second one")
	requireWhatsAppText(t, reply, "Receipt #7", "NGN 1,100.00", fmt.Sprintf("/payment-batches/%d/receipt", first.ID))
	requireWhatsAppText(t, f.send(t, "the second one"), "Which receipt")
	f.send(t, "PAYMENTS")
	f.send(t, "HELP")
	requireWhatsAppText(t, f.send(t, "that receipt"), "Which receipt")
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppConversationAcceptsRecognizedQuestionsThenPrivateVoiceFollowUps(t *testing.T) {
	f, queued := reminderOfficer(t)
	c := f.client
	f.reminderRecipient(t, "Ada Okafor", "15550100131")
	f.mockAudio(voiceNote)
	speech := f.recordSpeech(t, httpclienttest.Status(500))
	f.spoken(t, true)
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "unpaid", Year: 2026, Month: 3}))
	requireWhatsAppText(t, f.send(t, "Who still needs to pay in March?"), "Ada Okafor")
	transcripts := aitest.FakeTranscriptions(c).Respond("Please remind them.").PreventStray()
	preview := f.incoming(t, waPhone, "456", f.note())
	requireWhatsAppText(t, preview, "Ada Okafor", "March 2026")
	cmd := confirmAction(t, preview)
	transcripts.Respond(cmd)
	requireWhatsAppText(t, f.incoming(t, waPhone, "456", f.note()), "Please type that action")
	if _, err := os.Stat(speech); !os.IsNotExist(err) {
		t.Fatal("named information read aloud", err)
	}
	queued.AssertNotPushed[assistant.SendReminder]()
	requireWhatsAppText(t, f.send(t, cmd), "WhatsApp reminders queued")
	queued.AssertPushedTimes[assistant.SendReminder](1)
	f.ai.AssertPromptedCount(1)
	transcripts.AssertGeneratedTimes(2)
}

func TestWhatsAppConversationNeverExpandsAnUnresolvedNameToTheFamily(t *testing.T) {
	f, queued := reminderOfficer(t)
	c := f.client
	c.TravelTo(time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC))
	may, _, _ := f.reminderRecipient(t, "May Green", "15550100131")
	other, _, _ := f.reminderRecipient(t, "Ada Okafor", "15550100132")
	for _, user := range []models.User{may, other} {
		createContribution(t, c, f.family, user, 2026, 5, 3500)
	}
	requireWhatsAppText(t, f.send(t, "Remind May"), "Who should I remind")
	c.AssertDatabaseHas("whatsapp_assistant_links", db.Values{"pending_transaction": nil})
	reply := f.send(t, "May Green")
	requireWhatsAppText(t, reply, "Recipients · *1*", "May Green", "May 2026")
	if strings.Contains(reply, "Ada Okafor") {
		t.Fatal(reply)
	}
	requireWhatsAppText(t, f.send(t, "CANCEL"), "Draft cleared")
	requireWhatsAppText(t, f.send(t, "REMIND ALL May"), "Recipients · *2*")
	queued.AssertNotPushed[assistant.SendReminder]()
	f.ai.AssertNothingPrompted()
}
