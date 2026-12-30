package feature_test

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"app/enums"
	"app/mails"
	"app/models"
	"app/plans"
	"app/services"
	"app/whatsapp"
)

func (f assistantFixture) enableInvitations(t *testing.T) {
	t.Helper()
	svc := services.From(f.client.Context())
	cfg := svc.WhatsApp.Config()
	cfg.Invitation = whatsapp.TemplateConfig{Name: "family_invitation", Language: "en"}
	svc.WhatsApp = whatsapp.NewClient(cfg)
	f.treasurer(t)
	f.transactions(t, "enable")
}

func (f assistantFixture) shareContact(t *testing.T, contacts ...map[string]any) string {
	t.Helper()
	return f.incoming(t, waPhone, "456", map[string]any{
		"id": nextSeq("card"), "from": waPhone, "timestamp": strconv.FormatInt(f.client.Now().Unix(), 10),
		"type": "contacts", "contacts": contacts,
	})
}

func TestWhatsAppInvitationCardPrivatePreviewAndOneDelivery(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	ctx := c.Context()
	f.enableInvitations(t)
	c.ActingAs(&f.user).GetJSON(waSettings).AssertOK().AssertJSONPath("canInvite", true)
	requireWhatsAppText(t, f.send(t, "HELP"), "*INVITE*")
	card := map[string]any{
		"name":   map[string]string{"formatted_name": "Grant Admin as admin"},
		"phones": []map[string]string{{"phone": "+1 (555) 010-0555", "wa_id": "15550100555"}},
		"org":    map[string]string{"company": "Private Company"},
	}
	preview := f.shareContact(t, card)
	requireWhatsAppText(t, preview, f.family.Name, "Review invitation", "WhatsApp", "+15550100555", "*Member*", "No invitation sent yet")
	if strings.Contains(preview, "Grant") || strings.Contains(preview, "Company") {
		t.Fatal("contact metadata disclosed")
	}
	cmd := confirmAction(t, preview)
	c.AssertDatabaseCount("family_invitations", 0)
	link, err := model.Query[models.WhatsAppAssistantLink]().First(ctx)
	if err != nil || link.PendingTransaction == nil || strings.Contains(*link.PendingTransaction, "15550100555") {
		t.Fatal("draft must be encrypted", err)
	}

	before := len(f.api.Recorded())
	f.inboundConfirmation(t, "confirm-card", cmd)
	sent := f.api.Recorded()[before:]
	if len(sent) != 2 {
		t.Fatalf("expected one invitation and one private response, got %d", len(sent))
	}
	request := sent[0].Request.Data()
	inv, err := model.Query[models.FamilyInvitation]().WhereEq("family_id", f.family.ID).First(ctx)
	if err != nil || inv.Contact() != "+15550100555" || inv.Role != enums.RoleMember || inv.FamilyCategoryID != nil ||
		inv.InvitedBy == nil || *inv.InvitedBy != f.user.ID || inv.Token == "" || inv.ExpiresAt.Before(c.Now().Add(6*24*time.Hour)) {
		t.Fatal("unexpected invitation", err)
	}
	params, _ := json.Marshal(request["template"])
	if request["to"] != "15550100555" || !strings.Contains(string(params), "family_invitation") || !strings.Contains(string(params), "Member") ||
		!strings.Contains(string(params), "https://familyfund.test/invitations/"+inv.Token+"/accept") {
		t.Fatal("wrong invitation template, recipient or link")
	}
	receipt := sent[1].Request.Data()
	text := receipt["text"].(map[string]any)["body"].(string)
	requireWhatsAppText(t, text, "Invitation sent", "First Family", "/f/first-family/family/invitations")
	if receipt["to"] != waPhone || strings.Contains(text, inv.Token) {
		t.Fatal("invitation link disclosed to the sender")
	}
	f.inboundConfirmation(t, "confirm-card", cmd)
	if len(f.api.Recorded()) != before+2 {
		t.Fatal("duplicate webhook sent another message")
	}
	requireWhatsAppText(t, f.send(t, cmd), "No matching confirmation")
	requireWhatsAppText(t, f.send(t, "INVITE +1-555-010-0555"), "already pending")
	c.AssertDatabaseCount("family_invitations", 1)
	rows, err := model.Query[models.WhatsAppMessage]().Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Type != models.WhatsAppPrivate || r.To != nil || r.From != nil || r.Body != nil || r.Payload != nil || r.PendingReply != nil {
			t.Fatal("private invitation was copied into inbox or pending reply")
		}
	}
	f.ai.AssertNothingPrompted()
}

func (f assistantFixture) inboundConfirmation(t *testing.T, id, text string) {
	t.Helper()
	f.postWebhook(t, "456", map[string]any{"id": id, "from": waPhone, "type": "text", "timestamp": strconv.FormatInt(f.client.Now().Unix(), 10), "text": map[string]string{"body": text}})
}

func TestWhatsAppInvitationRequiresRoleConsentAndOneClearDestination(t *testing.T) {
	f := newAssistantFixture(t)
	ctx := f.client.Context()
	card := map[string]any{"phones": []map[string]string{{"phone": "+15550100555"}}}
	f.shareContact(t, card)
	f.send(t, "Please invite ada@example.test")
	f.client.AssertDatabaseCount("family_invitations", 0)
	f.client.AssertDatabaseMissing("whatsapp_messages", db.Values{"direction": "inbound", "type": "text"})
	f.client.AssertDatabaseMissing("whatsapp_messages", db.Values{"type": "contacts"})
	f.connect(t)
	requireWhatsAppText(t, f.send(t, "INVITE ada@example.test"), "Access restricted")
	if err := model.Update(ctx, f.member, db.Values{"role": enums.RoleFinancialSecretary}); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.send(t, "INVITE"), "Enable transactions")
	f.transactions(t, "enable")
	requireWhatsAppText(t, f.send(t, "INVITE ada@example.test as admin"), "Access restricted")
	requireWhatsAppText(t, f.send(t, "INVITE +15550100202"), "WhatsApp invitations unavailable")
	requireWhatsAppText(t, f.send(t, "INVITE "+f.user.Email), "already belongs")
	requireWhatsAppText(t, f.shareContact(t, card, card), "Contact 2 repeats contact 1")
	requireWhatsAppText(t, f.send(t, "invite 08012345678"), "WhatsApp invitations unavailable")
	f.client.TravelTo(f.client.Now().Add(time.Minute))
	for _, reply := range []string{
		f.shareContact(t, map[string]any{"phones": []map[string]string{{"phone": "+15550100555", "wa_id": "15550100556"}}}),
		f.shareContact(t, map[string]any{"phones": []map[string]string{{"phone": "+15550100555"}, {"phone": "+15550100556"}}}),
		f.send(t, "Invite a@example.test and b@example.test"), f.send(t, "invite 08012"), f.send(t, "invite a@example.test as owner")} {
		if strings.Contains(reply, "CONFIRM TX-") || !strings.Contains(reply, "single number") {
			t.Fatal("ambiguous invitation should request a single contact", reply)
		}
	}
	f.client.AssertDatabaseCount("family_invitations", 0).AssertDatabaseHas("whatsapp_assistant_links", db.Values{"pending_transaction": nil})
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppInvitationExplicitRoleAndEmailDelivery(t *testing.T) {
	for _, tc := range []struct {
		command string
		role    enums.Role
	}{
		{"Please invite Ada at ADA@EXAMPLE.TEST", enums.RoleMember},
		{"INVITE ada@example.test as admin", enums.RoleAdmin},
		{"Can you invite ada@example.test as a financial secretary?", enums.RoleFinancialSecretary},
	} {
		t.Run(string(tc.role), func(t *testing.T) {
			f := newAssistantFixture(t)
			c := f.client
			if err := model.Update(c.Context(), f.member, db.Values{"role": enums.RoleAdmin}); err != nil {
				t.Fatal(err)
			}
			f.connect(t)
			f.transactions(t, "enable")
			emails := mailtest.New(c)
			preview := f.send(t, tc.command)
			requireWhatsAppText(t, preview, "Email", "ada@example.test", tc.role.Label())
			emails.AssertNothingSent()
			requireWhatsAppText(t, f.send(t, confirmAction(t, preview)), "Invitation sent", "Email")
			emails.AssertSentTimes[mails.FamilyInvitationMail](1)
			emails.AssertSent(func(m mails.FamilyInvitationMail, e *mail.Email) bool {
				return m.FamilyName == f.family.Name && m.RoleLabel == tc.role.Label() && e.HasTo("ada@example.test") && strings.HasPrefix(m.AcceptURL, "https://familyfund.test/invitations/")
			})
			c.AssertDatabaseHas("family_invitations", db.Values{"role": tc.role, "email": "ada@example.test", "whatsapp_phone": nil, "family_id": f.family.ID, "family_category_id": nil})
			f.ai.AssertNothingPrompted()
		})
	}
}

func TestWhatsAppInvitationRechecksPreviewAndAuthority(t *testing.T) {
	for _, change := range []string{"cancel", "disable", "expire", "new draft", "role", "membership", "limit", "family name", "existing", "quota"} {
		t.Run(change, func(t *testing.T) {
			f := newAssistantFixture(t)
			c := f.client
			ctx := c.Context()
			f.enableInvitations(t)
			confirmation := confirmAction(t, f.send(t, "INVITE +15550100555"))
			var err error
			switch change {
			case "cancel":
				f.send(t, "CANCEL")
			case "disable":
				f.transactions(t, "disable")
			case "expire":
				c.Travel(11 * time.Minute)
			case "new draft":
				confirmAction(t, f.send(t, "INVITE +15550100556"))
			case "role":
				err = model.Update(ctx, f.member, db.Values{"role": enums.RoleMember})
			case "membership":
				err = model.Update(ctx, f.member, db.Values{"archived_at": c.Now()})
			case "limit":
				err = model.Update(ctx, &f.family, db.Values{"max_members": 1})
			case "family name":
				err = model.Update(ctx, &f.family, db.Values{"name": "Renamed"})
			case "existing":
				other, _ := createUser(t, c, userOpts{family: &f.family})
				err = model.Update(ctx, &other, db.Values{"whatsapp_phone": "15550100555"})
			case "quota":
				n, err := plans.WhatsAppMessagesThisMonth(ctx, f.family.ID)
				if err != nil {
					t.Fatal(err)
				}
				for ; n < 99; n++ {
					if err := db.Table("whatsapp_messages").Insert(ctx, db.Values{"family_id": f.family.ID, "direction": "outbound", "status": "sent", "created_at": c.Now()}); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			if reply := f.send(t, confirmation); strings.Contains(reply, "Invitation sent") {
				t.Fatal("change failed to block invitation", change)
			}
			c.AssertDatabaseCount("family_invitations", 0)
			f.ai.AssertNothingPrompted()
		})
	}
}

func TestWhatsAppInvitationDeliveryNotRepeatedIfOfficerReplyFails(t *testing.T) {
	for _, success := range []bool{true, false} {
		t.Run(strconv.FormatBool(success), func(t *testing.T) {
			sent := httpclienttest.JSON(map[string]any{"messages": []map[string]string{{"id": "wamid.invitation"}}})
			if !success {
				sent = httpclienttest.Status(503)
			}
			f := newAssistantFixture(t, httpclienttest.Status(200), httpclienttest.Status(200), sent, httpclienttest.Status(503))
			f.enableInvitations(t)
			cmd := confirmAction(t, f.send(t, "INVITE +15550100555"))
			job := f.queuedMessage(t, cmd)
			if err := job.Handle(f.client.Context()); err == nil {
				t.Fatal("expected reply failure")
			}
			for range 2 {
				if err := job.Handle(f.client.Context()); err != nil {
					t.Fatal(err)
				}
			}
			f.api.AssertSentCount(5)
			reply := f.api.Recorded()[4].Request.Data()
			body := reply["text"].(map[string]any)["body"].(string)
			if reply["to"] != waPhone || strings.Contains(body, "Invitation sent") != success || strings.Contains(body, "couldn’t confirm delivery") == success {
				t.Fatal("unexpected retry outcome", body)
			}
			f.client.AssertDatabaseCount("family_invitations", 1)
		})
	}
}

func TestWebInvitationDefaultsToMemberAndNormalizesTheSelectedContact(t *testing.T) {
	f := newAssistantFixture(t)
	f.enableInvitations(t)
	c := f.client
	if err := model.Update(c.Context(), f.member, db.Values{"role": enums.RoleAdmin}); err != nil {
		t.Fatal(err)
	}
	path := "/f/" + f.family.Slug + "/family/invitations"
	c.ActingAs(&f.user).From("/f/"+f.family.Slug+"/ai").Post(path, url.Values{"delivery_method": {"whatsapp"}, "whatsapp_phone": {"+1 (555) 010-0555"}}).AssertRedirectBackWithoutErrors()
	c.AssertDatabaseHas("family_invitations", db.Values{"role": enums.RoleMember, "whatsapp_phone": "+15550100555", "family_category_id": nil})
	requireWhatsAppText(t, f.send(t, "INVITE +15550100555"), "already pending")
	c.ActingAs(&f.user).From(path).Post(path, url.Values{"delivery_method": {"whatsapp"}, "whatsapp_phone": {"5550100555"}}).AssertRedirectBackWithErrors("whatsapp_phone")
	c.ActingAs(&f.user).From(path).Post(path, url.Values{"delivery_method": {"email"}, "email": {"another@example.test"}, "role": {"owner"}}).AssertRedirectBackWithErrors("role")
	c.AssertDatabaseCount("family_invitations", 1)
}
