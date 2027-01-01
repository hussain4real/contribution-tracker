package feature_test

import (
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"go.laravel.com/aitest"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"

	"app/agents"
	"app/enums"
	"app/models"
	"app/plans"
)

func (f assistantFixture) treasurer(t *testing.T) {
	t.Helper()
	if err := model.Update(f.client.Context(), f.member, db.Values{"role": enums.RoleFinancialSecretary}); err != nil {
		t.Fatal(err)
	}
	f.connect(t)
	f.client.ActingAs(&f.user).GetJSON(waSettings).AssertOK().AssertJSONPath("treasurer", true)
}

func requireWhatsAppText(t *testing.T, got string, want ...string) {
	t.Helper()
	for _, s := range want {
		if !strings.Contains(got, s) {
			t.Fatalf("expected %q in %q", s, got)
		}
	}
}

func TestWhatsAppTreasurerUsesEffectiveFiguresAndSignedInReports(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	ctx := c.Context()
	c.TravelTo(time.Date(2026, 3, 10, 1, 0, 0, 0, time.UTC))
	f.treasurer(t)
	requireWhatsAppText(t, f.send(t, "HELP"), "*Treasurer tools*", "*FUND*", "*REPORT*", "*UNPAID*", "*MEMBER Ada Okafor*", "*BALANCE*")
	ada, member := createUser(t, c, userOpts{name: "Ada Okafor", family: &f.family})
	due := createContribution(t, c, f.family, ada, 2026, 3, 5000)
	f.payment(t, member, due, 1500, 1)
	reversed := f.payment(t, member, due, 2500, 2)
	if err := model.Create(ctx, &models.FinancialReversal{FamilyID: f.family.ID, ReversibleType: models.PaymentBatchMorphType, ReversibleID: reversed.ID, Reason: "fixture"}); err != nil {
		t.Fatal(err)
	}
	f.payment(t, f.member, createContribution(t, c, f.family, f.user, 2026, 3, 4000), 4000, 3)
	createContribution(t, c, f.family, ada, 2026, 2, 2000)
	prev := date.Date{Year: 2026, Month: time.February, Day: 28}
	march := date.Date{Year: 2026, Month: time.March, Day: 1}
	if err := model.Create(ctx, &models.FundAdjustment{FamilyID: &f.family.ID, Amount: 800, Description: "initial", RecordedAt: prev}); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, &models.FundAdjustment{FamilyID: &f.family.ID, Amount: -100, Description: "adjust", RecordedAt: march}); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, &models.Expense{FamilyID: &f.family.ID, Amount: 500, Description: "office", SpentAt: march}); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.send(t, "BALANCE"), "Fully paid", "4,000.00")
	requireWhatsAppText(t, f.send(t, "/fund"), "🏦 *Fund balance*", "*NGN 5,700.00*", "/f/first-family/dashboard")
	c.ActingAs(&f.user).Get("/f/first-family/dashboard").AssertOK().AssertInertia("Dashboard/Index").
		AssertProp("fund_balance", 5700).AssertProp("financial_overview.closing_balance", 5700)
	requireWhatsAppText(t, f.send(t, "SUMMARY"), "Contribution summary · March 2026", "Expected · NGN 9,000.00", "Collected · NGN 5,500.00", "Outstanding · *NGN 3,500.00*", "61.1%")
	requireWhatsAppText(t, f.send(t, "summary last month"), "February 2026", "Outstanding · *NGN 2,000.00*")
	report := f.send(t, "REPORT Mar 2026")
	requireWhatsAppText(t, report, "Financial report · March 2026", "Opening balance · NGN 800.00", "Payments and campaigns · NGN 5,500.00", "Expenses · NGN 500.00", "Adjustments · NGN -100.00", "Closing balance · *NGN 5,700.00*")
	annual := f.send(t, "REPORT 2026")
	requireWhatsAppText(t, annual, "Financial report · 2026", "Expected · NGN 11,000.00", "Outstanding · *NGN 5,500.00*", "Closing balance · *NGN 5,700.00*")
	for _, tc := range []struct {
		reply, page, prop string
		amount            int64
	}{
		{report, "Monthly", "summary.total_outstanding", 3500},
		{annual, "Annual", "total.outstanding", 5500},
	} {
		link, err := url.Parse(tc.reply[strings.LastIndex(tc.reply, "\n")+1:])
		if err != nil || link.Host != "familyfund.test" || link.Path != "/f/first-family/reports/"+strings.ToLower(tc.page) || link.Query().Get("year") != "2026" || (tc.page == "Monthly" && link.Query().Get("month") != "3") {
			t.Fatalf("wrong report link: %v %v", link, err)
		}
		c.ActingAs(&f.user).Get(link.RequestURI()).AssertOK().AssertInertia("Reports/"+tc.page).AssertProp(tc.prop, tc.amount)
		c.ActingAs(&ada).Get(link.RequestURI()).AssertForbidden()
	}
	f.ai.AssertNothingPrompted()
	c.AssertDatabaseCount("payment_batches", 3).AssertDatabaseCount("expenses", 1).AssertDatabaseCount("report_artifacts", 0)
}

func TestWhatsAppTreasurerEnquiriesArePrivateUnambiguousAndScheduled(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	ctx := c.Context()
	f.treasurer(t)
	ada, member := createUser(t, c, userOpts{name: "Ada Okafor", family: &f.family})
	other, _ := createUser(t, c, userOpts{name: "Ada Taylor", family: &f.family})
	f.payment(t, member, createContribution(t, c, f.family, ada, 2026, 3, 6000), 2100, 1)
	createContribution(t, c, f.family, ada, 2026, 2, 1000)
	createContribution(t, c, f.family, other, 2026, 3, 4000)
	category := createCategory(t, c, f.family, "Standard", 1234)
	createUser(t, c, userOpts{name: "Estimate Only", family: &f.family, category: &category})
	former, archived := createUser(t, c, userOpts{name: "Former Member", family: &f.family})
	createContribution(t, c, f.family, former, 2026, 3, 99999)
	if err := model.Update(ctx, archived, db.Values{"archived_at": c.Now()}); err != nil {
		t.Fatal(err)
	}
	otherFamily := createFamily(t, c, familyOpts{})
	outsider, _ := createUser(t, c, userOpts{name: "Other Person", family: &otherFamily})
	createContribution(t, c, otherFamily, outsider, 2026, 3, 50000)

	requireWhatsAppText(t, f.send(t, "SUMMARY 2026-03"), "category estimates", "11,234.00")
	got := f.send(t, "UNPAID 2026-03")
	requireWhatsAppText(t, got, "Members with a balance · *2*", "Outstanding · *NGN 7,900.00*", "Ada Taylor · NGN 4,000.00", "Ada Okafor · NGN 3,900.00", "date_from=2026-03-01", "date_to=2026-03-31", "min_outstanding=1")
	for _, hidden := range []string{ada.Email, "Former Member", "Estimate Only", "Other Person"} {
		if strings.Contains(got, hidden) {
			t.Fatal(got)
		}
	}
	requireWhatsAppText(t, f.send(t, "MEMBER ada okafor"), "👤 *Ada Okafor*", "Paid · NGN 2,100.00", "Outstanding · *NGN 4,900.00*", "February 2026, March 2026")
	requireWhatsAppText(t, f.send(t, "/member Okafor 2026-03"), "Scheduled contributions in March 2026", "Outstanding · *NGN 3,900.00*", "Due · 28 Mar 2026")
	for command, expected := range map[string]string{"MEMBER Ada": "More than one match", "MEMBER Other Person": "No matching member", "MEMBER Former Member": "No matching member", "MEMBER da": "No matching member", "MEMBER Estimate Only": "No scheduled contributions"} {
		got := f.send(t, command)
		requireWhatsAppText(t, got, expected)
		if strings.Contains(got, "NGN") || strings.Contains(got, "Okafor") {
			t.Fatalf("enquiry exposed data: %q", got)
		}
	}
	f.ai.AssertNothingPrompted()
	if count, err := db.Table("whatsapp_messages").WhereRaw("body IS NOT NULL OR payload IS NOT NULL OR pending_assistant_reply IS NOT NULL").Count(ctx); err != nil || count != 0 {
		t.Fatal("private content persisted", count, err)
	}
}

func TestWhatsAppTreasurerRequiresPermissionAndPlanEvenForAITurns(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	ctx := c.Context()
	f.connect(t)
	ada, _ := createUser(t, c, userOpts{name: "Ada Okafor", family: &f.family})
	createContribution(t, c, f.family, ada, 2026, 3, 9899)
	c.ActingAs(&f.user).GetJSON(waSettings).AssertOK().AssertJSONPath("treasurer", false)
	if got := f.send(t, "HELP"); strings.Contains(got, "Treasurer tools") || !strings.Contains(got, "only look up your records") {
		t.Fatal(got)
	}
	for _, command := range []string{"FUND", "UNPAID", "SUMMARY", "REPORT 2026", "MEMBER Ada"} {
		got := f.send(t, command)
		requireWhatsAppText(t, got, "Access restricted")
		if strings.Contains(got, "Ada") || strings.Contains(got, "NGN") || strings.Contains(got, "/reports") {
			t.Fatal(got)
		}
	}
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "member", Member: "Ada"}))
	requireWhatsAppText(t, f.send(t, "Has Ada paid?"), "Access restricted")
	plan := createPlan(t, c, "no-reports", "No reports", 50000, nil, []string{plans.WhatsappMessaging, plans.AiAssistant})
	if err := model.Update(ctx, &f.family, db.Values{"platform_plan_id": plan.ID}); err != nil {
		t.Fatal(err)
	}
	if err := model.Update(ctx, f.member, db.Values{"role": enums.RoleAdmin}); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.send(t, "REPORT 2026"), "Access restricted")
	requireWhatsAppText(t, f.send(t, "BALANCE"), "No contributions scheduled")
}

func TestWhatsAppTreasurerConvertsQuestionsToReadOnlyLookups(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	f.treasurer(t)
	ada, _ := createUser(t, c, userOpts{name: "Ada Okafor", family: &f.family})
	createContribution(t, c, f.family, ada, 2026, 3, 6123)
	for _, tc := range []struct {
		text   string
		answer agents.WhatsAppQuestion
		want   string
	}{
		{"Who hasn't paid in March?", agents.WhatsAppQuestion{Intent: "unpaid", Year: 2026, Month: 3}, "Ada Okafor · NGN 6,123.00"},
		{"How much did Ada pay for March 2026?", agents.WhatsAppQuestion{Intent: "member", Member: "Ada", Year: 2026, Month: 3}, "Outstanding · *NGN 6,123.00*"},
		{"What is our current fund balance?", agents.WhatsAppQuestion{Intent: "fund"}, "🏦 *Fund balance*"},
		{"Show me our annual report", agents.WhatsAppQuestion{Intent: "report", Year: 2026}, "Financial report · 2026"},
		{"Did Adam pay?", agents.WhatsAppQuestion{Intent: "member", Member: "Ada"}, "Check the member’s name"},
		{"Did I pay?", agents.WhatsAppQuestion{Intent: "dues"}, "No contributions scheduled"},
		{"Please record her payment", agents.WhatsAppQuestion{Intent: "chat", Reply: "Whose payment do you mean?"}, "Whose payment"},
	} {
		f.ai.Respond(aitest.Structured(tc.answer))
		requireWhatsAppText(t, f.send(t, tc.text), tc.want)
	}
	f.ai.AssertPromptedCount(7)
	c.AssertDatabaseCount("payments", 0).AssertDatabaseCount("payment_batches", 0)
}

func TestWhatsAppTreasurerRechecksRoleDuringClassificationAndRetry(t *testing.T) {
	t.Run("during classification", func(t *testing.T) {
		f := newAssistantFixture(t)
		f.treasurer(t)
		f.ai.RespondFunc(func(_ aitest.RecordedRequest) (aitest.Reply, error) {
			return aitest.Structured(agents.WhatsAppQuestion{Intent: "fund"}), model.Update(f.client.Context(), f.member, db.Values{"role": enums.RoleMember})
		})
		if got := f.send(t, "What is the family balance?"); got != "" && !strings.Contains(got, "Access restricted") {
			t.Fatal(got)
		}
		requireWhatsAppText(t, f.send(t, "FUND"), "Access restricted")
	})
	t.Run("retry", func(t *testing.T) {
		f := newAssistantFixture(t, httpclienttest.Status(200), httpclienttest.Status(503))
		f.treasurer(t)
		ctx := f.client.Context()
		f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "report", Year: 2026}))
		job := f.queuedMessage(t, "Show me the annual report for 2026")
		if err := job.Handle(ctx); err == nil {
			t.Fatal("expected temporary failure")
		}
		if err := model.Update(ctx, f.member, db.Values{"role": enums.RoleMember}); err != nil {
			t.Fatal(err)
		}
		if err := job.Handle(ctx); err != nil {
			t.Fatal(err)
		}
		f.ai.AssertPromptedCount(1)
		f.api.AssertSentCount(3)
		requireWhatsAppText(t, f.api.Recorded()[2].Request.Data()["text"].(map[string]any)["body"].(string), "Access restricted")
		f.client.AssertDatabaseHas("whatsapp_messages", db.Values{"wa_message_id": "retry-me", "body": nil, "pending_assistant_reply": nil})
	})
}

func TestWhatsAppTreasurerCommandsStayPrivateBeforeLinking(t *testing.T) {
	f := newAssistantFixture(t)
	f.send(t, "Report a problem with my statement")
	f.client.AssertDatabaseHas("whatsapp_messages", db.Values{"body": "Report a problem with my statement", "family_id": f.family.ID})
	for i, command := range []string{"MEMBER Ada Okafor 2026-03", "/unpaid 2026-03", "summary", "FUND", "report 2026"} {
		id := fmt.Sprintf("treasurer-%d", i)
		f.inbound(t, id, waPhone, "456", command, f.client.Now())
		f.client.AssertDatabaseHas("whatsapp_messages", db.Values{"wa_message_id": id, "type": models.WhatsAppPrivate, "body": nil, "payload": nil})
	}
	f.api.AssertNothingSent()
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppTreasurerHonoursCustomRolesAndBranchAssignments(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	ctx := c.Context()
	if err := model.Update(ctx, &f.family, db.Values{"branches_enabled": true}); err != nil {
		t.Fatal(err)
	}
	first := models.FamilyBranch{FamilyID: f.family.ID, Name: "East", Slug: "east"}
	second := models.FamilyBranch{FamilyID: f.family.ID, Name: "West", Slug: "west"}
	for _, branch := range []*models.FamilyBranch{&first, &second} {
		if err := model.Create(ctx, branch); err != nil {
			t.Fatal(err)
		}
	}
	role := models.FamilyRole{FamilyID: f.family.ID, Name: "Branch reporter", Slug: "branch-reporter", AllBranches: boolPtr(false), Permissions: db.JSON[[]string]{V: []string{"reports.view"}}}
	if err := model.Create(ctx, &role); err != nil {
		t.Fatal(err)
	}
	if err := model.Update(ctx, f.member, db.Values{"family_role_id": role.ID, "role": enums.RoleAdmin}); err != nil {
		t.Fatal(err)
	}
	f.connect(t)
	requireWhatsAppText(t, f.send(t, "SUMMARY"), "Access restricted")
	if err := model.Update(ctx, f.member, db.Values{"primary_branch_id": first.ID}); err != nil {
		t.Fatal(err)
	}
	for i, tc := range []struct {
		branch int64
		name   string
		amount int64
	}{{first.ID, "East Member", 3000}, {second.ID, "West Member", 7000}} {
		user, member := createUser(t, c, userOpts{name: tc.name, family: &f.family})
		if err := model.Update(ctx, member, db.Values{"primary_branch_id": tc.branch}); err != nil {
			t.Fatal(err)
		}
		due := createContribution(t, c, f.family, user, 2026, 3, tc.amount)
		if err := model.Update(ctx, &due, db.Values{"branch_id": tc.branch}); err != nil {
			t.Fatal(err)
		}
		f.payment(t, member, due, tc.amount/2, int64(i+1))
	}
	if got := f.send(t, "HELP"); !strings.Contains(got, "*SUMMARY*") || strings.Contains(got, "*UNPAID*") || strings.Contains(got, "*MEMBER ") {
		t.Fatal(got)
	}
	requireWhatsAppText(t, f.send(t, "MEMBER East"), "Access restricted")
	requireWhatsAppText(t, f.send(t, "UNPAID"), "Access restricted")
	requireWhatsAppText(t, f.send(t, "REPORT 2026-03"), "Only your assigned branches", "Expected · NGN 3,000.00", "Closing balance · *NGN 1,500.00*")
	requireWhatsAppText(t, f.send(t, "REPORT 2026"), "Expected · NGN 3,000.00")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "participation", Year: 2026, Month: 3}))
	participation := f.send(t, "How many contributed in March?")
	requireWhatsAppText(t, participation, "Only your assigned branches", "1 of 1", "NGN 1,500.00")
	if strings.Contains(participation, "Member") || strings.Contains(participation, "3,500") {
		t.Fatal(participation)
	}
	if err := model.Update(ctx, &role, db.Values{"permissions": db.JSON[[]string]{V: []string{"reports.view", "members.view", "reports.cross_branch"}}}); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.send(t, "SUMMARY 2026-03"), "Expected · NGN 10,000.00")
	requireWhatsAppText(t, f.send(t, "FUND"), "Only your assigned branches", "*NGN 1,500.00*")
	requireWhatsAppText(t, f.send(t, "MEMBER West"), "No matching member")
	got := f.send(t, "UNPAID March 2026")
	requireWhatsAppText(t, got, "East Member · NGN 1,500.00")
	if strings.Contains(got, "West Member") {
		t.Fatal(got)
	}
	c.Travel(time.Minute + time.Second)
	f.mockAudio(voiceNote)
	file := f.recordSpeech(t, httpclienttest.JSON(map[string]any{"id": "206"}))
	f.spoken(t, true)
	aitest.FakeTranscriptions(c).Respond("Unpaid March 2026").PreventStray()
	f.postWebhook(t, "456", f.note())
	if spoken, err := os.ReadFile(file); err != nil || string(spoken) != "I checked your assigned branches. One member still owes for March 2026. You can check the list in our chat." {
		t.Fatalf("unexpected branch summary %q: %v", spoken, err)
	}
	f.ai.AssertPromptedCount(1)
}

func TestWhatsAppTreasurerSwitchKeepsBrowserAndMemberRightsSeparate(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	second := createFamily(t, c, familyOpts{name: "Second Family", slug: "second", planID: f.family.PlatformPlanID})
	addMembership(t, c, &second, &f.user, enums.RoleMember, nil)
	f.treasurer(t)
	requireWhatsAppText(t, f.send(t, "SWITCH second"), "Second Family")
	c.ActingAs(&f.user).GetJSON(waSettings).AssertJSONPath("family", second.Name).AssertJSONPath("treasurer", false)
	requireWhatsAppText(t, f.send(t, "FUND"), "Access restricted")
	requireWhatsAppText(t, f.send(t, "SWITCH first-family"), f.family.Name)
	requireWhatsAppText(t, f.send(t, "REPORT 2026"), "/f/first-family/reports/annual?year=2026")
	c.AssertDatabaseHas("users", db.Values{"id": f.user.ID, "current_family_id": f.family.ID})
}

func TestWhatsAppTreasurerDatesAndBoundedResults(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	c.TravelTo(time.Date(2027, 1, 31, 12, 0, 0, 0, time.UTC))
	f.treasurer(t)
	for i := 1; i <= 10; i++ {
		u, _ := createUser(t, c, userOpts{family: &f.family, name: fmt.Sprintf("Name_%d *Test*\nLine", i)})
		createContribution(t, c, f.family, u, 2026, 12, int64(i*1000))
	}
	got := f.send(t, "UNPAID last month")
	requireWhatsAppText(t, got, "December 2026", "*10*", "55,000.00", "Name＿10 ＊Test＊ Line", "Showing the 8 largest balances", "date_to=2026-12-31")
	if strings.Contains(got, "Name＿2 ") || strings.Count(got, "• ") != 8 {
		t.Fatal(got)
	}
	requireWhatsAppText(t, f.send(t, "SUMMARY December"), "December 2027")
	requireWhatsAppText(t, f.send(t, "unpaid"), "January 2027", "No scheduled contributions")
	for _, bad := range []string{"REPORT 2026-13", "REPORT 1999", "UNPAID 2026", "SUMMARY 0000-02", "FUND 2026"} {
		requireWhatsAppText(t, f.send(t, bad), "Check the period")
	}
	requireWhatsAppText(t, f.send(t, "MEMBER"), "Check the member’s name")
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppTreasurerKeepsTheQuestionMonthOnRetry(t *testing.T) {
	f := newAssistantFixture(t, httpclienttest.Status(200), httpclienttest.Status(503))
	c := f.client
	c.TravelTo(time.Date(2026, 12, 31, 23, 59, 58, 0, time.UTC))
	f.treasurer(t)
	job := f.queuedMessage(t, "SUMMARY")
	if err := job.Handle(c.Context()); err == nil {
		t.Fatal("expected temporary failure")
	}
	c.Travel(10 * time.Second)
	if err := job.Handle(c.Context()); err != nil {
		t.Fatal(err)
	}
	f.api.AssertSentCount(3)
	requireWhatsAppText(t, f.api.Recorded()[2].Request.Data()["text"].(map[string]any)["body"].(string), "December 2026")
	f.ai.AssertNothingPrompted()
}
