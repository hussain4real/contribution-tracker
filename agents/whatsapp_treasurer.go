package agents

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"app/campaigns"
	"app/enums"
	"app/finance"
	"app/models"
	"app/plans"
)

// WhatsAppMember is scoped to the linked family, independently of the user's web session.
type WhatsAppMember struct {
	*models.FamilyMembership
	Transactions                                     WhatsAppTransactions
	CanPayOnline, CanCheckPayments, CanViewCampaigns bool
	CampaignPayer                                    campaigns.Payer
	reports, fund, members, activity                 bool
	branches, reportBranches                         []int64
}

func NewWhatsAppMember(ctx context.Context, member *models.FamilyMembership, ent plans.Entitlements, paymentsConfigured bool) (*WhatsAppMember, error) {
	canCheck := plans.AllowsStrict(ent, plans.OnlinePayments)
	m := &WhatsAppMember{
		FamilyMembership: member,
		CanPayOnline:     paymentsConfigured && member.Family.HasBankDetails() && canCheck,
		CanCheckPayments: canCheck,
		CanViewCampaigns: plans.AllowsStrict(ent, plans.Campaigns),
	}
	if m.CanViewCampaigns {
		payer, err := campaigns.PayerFor(ctx, member)
		if err != nil {
			return nil, err
		}
		m.CampaignPayer = payer
	}
	if member.FamilyRoleID != nil && (member.FamilyRole == nil || member.FamilyRole.FamilyID != member.FamilyID) {
		return m, nil
	}
	var err error
	m.branches, err = finance.ResolveReadBranchIDs(ctx, member.User, member.Family, nil, false)
	if err != nil {
		return nil, err
	}
	if err := m.transactionAccess(ctx, ent); err != nil {
		return nil, err
	}
	if !plans.AllowsStrict(ent, plans.Reports) || !membershipHasPermission(member, enums.FamilyPermissionReportsView) {
		return m, nil
	}
	// Cross-branch reporting never expands individual lookups or the dashboard balance.
	m.reportBranches, err = finance.ResolveReadBranchIDs(ctx, member.User, member.Family, nil, true)
	if err != nil {
		return nil, err
	}
	m.reports = m.reportBranches == nil || len(m.reportBranches) > 0
	if !m.reports || (m.branches != nil && len(m.branches) == 0) {
		return m, nil
	}
	m.members = membershipHasPermission(member, enums.FamilyPermissionMembersView)
	m.Transactions.Remind = m.members && plans.AllowsStrict(ent, plans.WhatsappReminders) &&
		(membershipHasPermission(member, enums.FamilyPermissionPaymentsRecord) || membershipHasPermission(member, enums.FamilyPermissionExpensesRecord))
	m.fund, err = finance.CanViewTotals(ctx, member.User, member.Family)
	if err != nil {
		return nil, err
	}
	m.activity, err = finance.CanViewTransactions(ctx, member.User, member.Family)
	return m, err
}

func (m *WhatsAppMember) CanReport() bool {
	return m.reports
}

func (m *WhatsAppMember) SameAccess(other *WhatsAppMember) bool {
	return m.CanPayOnline == other.CanPayOnline && m.CanCheckPayments == other.CanCheckPayments && m.CanViewCampaigns == other.CanViewCampaigns && m.CampaignPayer == other.CampaignPayer &&
		m.Transactions == other.Transactions && m.reports == other.reports && m.members == other.members && m.fund == other.fund && m.activity == other.activity &&
		(m.branches == nil) == (other.branches == nil) && slices.Equal(m.branches, other.branches) &&
		(m.reportBranches == nil) == (other.reportBranches == nil) && slices.Equal(m.reportBranches, other.reportBranches)
}

func (m *WhatsAppMember) Welcome() string {
	lines := []string{
		"💬 *How can I help?*",
		"Ask in your own words, by text or voice. No commands needed.",
		"",
		"• What do I owe?",
		"• Did I pay last month?",
		"• Can I see my latest receipt?",
		"• Help me write a gentle message about dues.",
	}
	if m.fund {
		lines = append(lines, "• How much is in our family fund?")
	}
	if m.members {
		lines = append(lines, "• Who still owes this month?")
	}
	if a := m.Transactions; a.Enabled() {
		if a.Invite {
			lines = append(lines, "• Can you invite my sister?")
		}
		if a.Payment {
			lines = append(lines, "• Please record 4000 in cash from Ada Okafor.")
		}
		if a.Remind {
			lines = append(lines, "• Can you nudge everyone who still owes this month?")
		}
		if a.Expense {
			lines = append(lines, "• We spent 1500 on transport yesterday. Please log it.")
		}
		if a.Decide || a.ReviewProof || a.Requests {
			lines = append(lines, "• What’s waiting for my review?")
		}
		lines = append(lines, "", "For changes, I’ll show a preview and wait for you to type the confirmation.")
	}
	lines = append(lines, "", "You can follow up with “What about February?” Send *HELP* for more examples and optional shortcuts.", "", "🔒 Keep passwords, PINs and card details out of chat.")
	return strings.Join(lines, "\n")
}

func (m *WhatsAppMember) clarification() WhatsAppAnswer {
	options := "Do you want to know what you owe, which months are unpaid, or what you’ve paid?"
	if m.fund {
		options = "Do you mean what you owe, your recent payments, or how much is in the family fund?"
	}
	return WhatsAppAnswer{
		Text:   "💬 *What would you like to check?*\n\n" + options + " Ask one question at a time, in your own words.",
		Spoken: options,
	}
}

func (m *WhatsAppMember) Help() string {
	personal := personalHelp
	if m.CanCheckPayments {
		personal += "\n• *STATUS* · Check your online payments and receipts"
	}
	if m.CanPayOnline {
		personal += "\n• *PAY* · Open Self-Pay, or *PAY March* for one month"
	}
	if m.CanViewCampaigns {
		personal += "\n• *CAMPAIGNS* · Personal and household balances"
		if m.Transactions.Proof {
			personal += "\n• *PROOF CAMPAIGN #42 4000* · Submit a transfer receipt for item #42\n• *CAMPAIGN PROOFS* · Track your campaign submissions"
		}
	}
	if m.CanPayOnline {
		personal += "\n_Sign in to FamilyFund to review fees and pay. Never send card details in chat._"
	}
	sections := []string{personal}
	privacy := "🔒 _I can only look up your records. Never send passwords, PINs or card details._"
	if m.reports {
		lines := []string{"📊 *Treasurer tools*", "Try “How much did we collect this month?” or “Can I see our annual report?”"}
		if m.fund {
			lines = append(lines, "• *FUND* · How much is in our fund?")
		}
		lines = append(lines, "• *SUMMARY* · This month’s contributions", "• *REPORT* · Monthly report, or *REPORT 2026* for the year")
		if m.members {
			lines = append(lines, "• *UNPAID* · Who still owes this month", "• *MEMBER Ada Okafor* · One member’s contributions across all months")
		}
		lines = append(lines, "_Ask about a month, then follow up with “What about February?”_")
		sections = append(sections, strings.Join(lines, "\n"))
	}
	if m.reports || m.Transactions.Enabled() {
		privacy = "🔒 _Keep members’ information private. Never send passwords, PINs or card details._"
	}
	if help := m.Transactions.Help(); help != "" {
		sections = append(sections, help)
	}
	return strings.Join(append(sections, chatHelp, privacy), "\n\n")
}

func (m *WhatsAppMember) treasurerInstructions() string {
	allowed := "Use participation for how the family is doing with contributions, how consistently people contribute or how many have chipped in. It compares a month with the previous one, defaulting to this month. Use summary for how much the family collected in contributions, and report for a monthly or annual financial report. For an annual report without a specified year, use the current year and month 0. "
	if !m.reports {
		return allowed + "For other people's records use member or unpaid, for the shared fund use fund. Always select the lookup for a data request. FamilyFund will explain restricted access. Use chat for general advice only."
	}
	if m.fund {
		allowed += "Use fund for the amount held by the family now (for example, how much is in the pot?). Use balance for personal amounts owed. If an unspecified balance could mean either, ask which_balance. "
	}
	if m.members {
		allowed += "Use unpaid for who still owes or has not fully paid in one month. Use member for a single named person's contributions, copying their name verbatim without any possessive. "
	}
	return allowed + "Explain unsupported lookups briefly in chat. Follow the action instructions below for requests to make changes."
}

var treasurerPrefix = regexp.MustCompile("(?i)^/?(fund|summary|report|unpaid|member)(?:[[:space:]]|$)")

// Keep named enquiries private before linking, without swallowing ordinary messages such as "report a problem".
func IsTreasurerCommand(text string, now time.Time) bool {
	q, ok := treasurerCommand(text, now)
	return ok && (q.Intent != "invalid_period" || strings.HasPrefix(text, "/") ||
		strings.HasPrefix(strings.ToLower(text), "member") || strings.ContainsAny(text, "0123456789"))
}

func treasurerCommand(text string, now time.Time) (WhatsAppQuestion, bool) {
	match := treasurerPrefix.FindStringSubmatch(text)
	if match == nil {
		return WhatsAppQuestion{}, false
	}
	q := WhatsAppQuestion{Intent: strings.ToLower(match[1])}
	args := strings.Fields(text[len(match[0]):])
	if q.Intent == "fund" && strings.EqualFold(strings.Join(args, " "), "balance") {
		return q, true
	}
	if q.Intent != "member" && len(args) > 1 && strings.EqualFold(args[0], "for") {
		args = args[1:]
	}
	if q.Intent == "member" {
		if len(args) == 0 {
			return WhatsAppQuestion{Intent: "invalid_member"}, true
		}
		n := len(args)
		if n > 2 {
			if _, _, valid := WhatsAppPeriod(strings.Join(args[n-2:], " "), now); valid {
				n -= 2
			}
		}
		if n == len(args) && strings.ContainsAny(args[n-1], "0123456789") {
			n--
		}
		q.Member = strings.Join(args[:n], " ")
		args = args[n:]
	}
	if len(args) == 0 {
		return q, true
	}
	year, month, ok := WhatsAppPeriod(strings.Join(args, " "), now)
	if !ok || q.Intent == "fund" {
		return WhatsAppQuestion{Intent: "invalid_period"}, true
	}
	q.Year, q.Month = year, month
	return q, true
}

// Keep the selected period stable across delivery retries at a month boundary.
func (q WhatsAppQuestion) withDefaultPeriod(now time.Time) WhatsAppQuestion {
	if q.Year == 0 && q.Month == 0 && (q.Intent == "summary" || q.Intent == "participation" || q.Intent == "report" || q.Intent == "unpaid") {
		q.Year, q.Month = now.Year(), int(now.Month())
	}
	return q
}

func WhatsAppFollowUpPeriod(text string, now time.Time) (int, int, bool) {
	text = strings.ToLower(strings.TrimSpace(strings.TrimRight(text, ".?!")))
	for _, prefix := range []string{"what about ", "how about ", "and ", "for ", "in "} {
		if period, ok := strings.CutPrefix(text, prefix); ok {
			return WhatsAppPeriod(strings.TrimSpace(strings.TrimPrefix(period, "in ")), now)
		}
	}
	return WhatsAppPeriod(text, now)
}

func WhatsAppPeriod(input string, now time.Time) (int, int, bool) {
	switch strings.ToLower(input) {
	case "this month":
		return now.Year(), int(now.Month()), true
	case "last month":
		last := time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, time.UTC)
		return last.Year(), int(last.Month()), true
	case "this year":
		return now.Year(), 0, true
	case "last year":
		return now.Year() - 1, 0, true
	}
	for _, layout := range []string{"2006-01", "January 2006", "Jan 2006", "2006", "January", "Jan"} {
		if d, err := time.Parse(layout, input); err == nil {
			if layout == "January" || layout == "Jan" {
				return now.Year(), int(d.Month()), true
			}
			if layout == "2006" {
				return d.Year(), 0, d.Year() >= 2000 && d.Year() <= 2100
			}
			return d.Year(), int(d.Month()), d.Year() >= 2000 && d.Year() <= 2100
		}
	}
	return 0, 0, false
}

func nameInQuestion(name, text string) bool {
	if strings.TrimSpace(name) == "" {
		return false
	}
	words := func(s string) string {
		parts := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsMark(r) && !unicode.IsNumber(r)
		})
		return " " + strings.Join(parts, " ") + " "
	}
	return strings.Contains(words(text), words(name))
}

const noTreasurerAccess = "🔒 *Access restricted*\n\nYour role in this family doesn’t include that information. I can check your own contributions instead. Try “How much have I paid this month?”"
const invalidMemberName = "🔎 *Check the member’s name*\n\nUse the full name shown in this family. For example, “Has Ada Okafor paid for March?”"
const invalidTreasurerPeriod = "📅 *Check the period*\n\nTry “What did we collect in March 2026?” or “Can I see our 2026 report?” Years must be between 2000 and 2100."

func (m *WhatsAppMember) treasurerAnswer(ctx context.Context, q WhatsAppQuestion, subjectID int64) (WhatsAppAnswer, error) {
	if !m.reports || (q.Intent == "fund" && !m.fund) ||
		((q.Intent == "unpaid" || q.Intent == "member" || q.Intent == "invalid_member") && !m.members) {
		return WhatsAppAnswer{Text: noTreasurerAccess}, nil
	}
	if q.Intent == "invalid_member" {
		return WhatsAppAnswer{Text: invalidMemberName + " Reply with the full name to continue.", FollowUp: "member_name"}, nil
	}
	if q.Intent == "unpaid" && q.Year >= 2000 && q.Year <= 2100 && q.Month == 0 {
		const prompt = "Which month should I check for unpaid contributions?"
		return WhatsAppAnswer{
			Text:     "📅 *Check the period*\n\n" + prompt + " Reply with a month like *March* or *2026-03*.",
			Spoken:   prompt,
			FollowUp: "unpaid_month",
		}, nil
	}
	if q.Intent == "invalid_period" || (q.Year != 0 && (q.Year < 2000 || q.Year > 2100)) || (q.Intent == "fund" && q.Year != 0) {
		return WhatsAppAnswer{Text: invalidTreasurerPeriod}, nil
	}
	if q.Receipt != 0 || (q.Member != "" && q.Intent != "member") {
		return WhatsAppAnswer{Text: m.Help()}, nil
	}
	switch q.Intent {
	case "participation":
		return m.participation(ctx, q)
	case "fund":
		return m.fundBalance(ctx)
	case "member":
		match, hint, err := m.LookupMember(ctx, q.Member, subjectID)
		if err != nil || match == nil {
			return WhatsAppAnswer{Text: hint + " Reply with the full name to continue.", FollowUp: "member_name"}, err
		}
		text, err := m.memberContributions(ctx, q, match)
		return WhatsAppAnswer{Text: text, FollowUp: "member", MemberID: match.ID}, err
	}
	if q.Intent == "unpaid" {
		text, err := m.unpaidMembers(ctx, q)
		return WhatsAppAnswer{Text: text, FollowUp: "unpaid"}, err
	}
	return m.contributionReport(ctx, q)
}
