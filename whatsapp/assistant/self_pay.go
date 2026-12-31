package assistant

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/urls"

	"app/agents"
	"app/campaigns"
)

const (
	campaignPageSize    = 5
	payHint             = "💳 *What would you like to pay?*\n\nTry “How can I pay for March?” or “Show my campaigns”. Review the amount on FamilyFund. Keep card details out of chat."
	campaignUnavailable = "📋 *Installment unavailable*\n\nAsk “Show my campaigns” to see your personal and household balances."
)

var (
	privatePayment = regexp.MustCompile(`(?i)^/?(?:pay|campaigns?)\b|\b(?:payment link|pay online|my campaigns?|how (?:can|do) i pay)\b`)
	campaignItem   = regexp.MustCompile(`^/?(?:pay )?campaign #([1-9][0-9]*)$`)
	campaignPage   = regexp.MustCompile(`^campaigns ([1-9][0-9]{0,6})$`)
	campaignChoice = regexp.MustCompile(`^pay (?:the )?(first|second|third|fourth|fifth|[1-5])(?: one| item| installment)?$`)
)

func (p *pendingReply) paymentQuestion(text string, topic lookupTopic, now time.Time) (agents.WhatsAppQuestion, bool) {
	text = strings.TrimPrefix(text, "/")
	pay := agents.WhatsAppQuestion{Intent: "pay"}
	list := agents.WhatsAppQuestion{Intent: "campaigns"}
	hint := agents.WhatsAppQuestion{Intent: "which_payment"}
	switch text {
	case "pay", "pay online", "pay dues", "pay my dues", "pay contributions", "pay my contributions", "how do i pay", "how can i pay", "payment link", "send me a payment link", "send me my payment link":
		return pay, true
	case "campaigns", "campaign", "pay campaign", "pay campaigns", "my campaigns", "campaign balances", "my campaign balances", "what are my campaign balances", "show my campaigns", "pay my campaigns":
		return list, true
	case "pay it", "pay that", "pay that one", "how do i pay it", "send me the link":
		switch topic.Intent {
		case "campaigns":
			if len(topic.Obligations) == 1 {
				p.ObligationID = topic.Obligations[0]
				return list, true
			}
		case "pay", "balance", "dues":
			pay.Year, pay.Month = topic.Year, topic.Month
			return pay, true
		}
		return hint, true
	}
	if match := campaignItem.FindStringSubmatch(text); match != nil {
		id, err := strconv.ParseInt(match[1], 10, 64)
		if err != nil {
			return hint, true
		}
		p.ObligationID = id
		return list, true
	}
	if match := campaignPage.FindStringSubmatch(text); match != nil {
		p.CampaignPage, _ = strconv.Atoi(match[1])
		return list, true
	}
	if match := campaignChoice.FindStringSubmatch(text); match != nil {
		index := choiceIndex(match[1])
		if topic.Intent != "campaigns" || index < 1 || index > len(topic.Obligations) {
			return hint, true
		}
		p.ObligationID = topic.Obligations[index-1]
		return list, true
	}
	for _, prefix := range []string{"pay dues ", "pay contributions ", "pay ", "payment link ", "send me a payment link "} {
		period, ok := strings.CutPrefix(text, prefix)
		if !ok {
			continue
		}
		year, month, valid := agents.WhatsAppPeriod(strings.TrimPrefix(period, "for "), now)
		if !valid && agents.WhatsAppProse(text) {
			return agents.WhatsAppQuestion{}, false
		}
		if !valid || month == 0 {
			return hint, true
		}
		pay.Year, pay.Month = year, month
		return pay, true
	}
	if (strings.HasPrefix(text, "campaigns ") && !agents.WhatsAppProse(text)) || strings.HasPrefix(text, "campaign #") {
		return hint, true
	}
	return agents.WhatsAppQuestion{}, false
}

func (p pendingReply) campaignBalance(ctx context.Context, m *agents.WhatsAppMember) (agents.WhatsAppAnswer, error) {
	if !m.CanViewCampaigns {
		return agents.WhatsAppAnswer{Text: "🔒 *Campaigns unavailable*\n\nCampaigns aren’t included in your family’s current plan."}, nil
	}
	if p.ObligationID > 0 {
		item, err := m.CampaignPayer.Installment(ctx, p.ObligationID)
		if err != nil {
			return agents.WhatsAppAnswer{}, err
		}
		if item == nil || item.RemainingAmount <= 0 {
			return agents.WhatsAppAnswer{Text: campaignUnavailable}, nil
		}
		return campaignReply(ctx, m, "🎯 *Campaign installment*", []campaigns.Installment{*item}, true, "")
	}
	items, err := m.CampaignPayer.OpenInstallments(ctx)
	if err != nil {
		return agents.WhatsAppAnswer{}, err
	}
	if len(items) == 0 {
		return agents.WhatsAppAnswer{Text: "✅ *No outstanding campaign balances*\n\nYou and your household have no open installments in active campaigns."}, nil
	}
	page := max(1, p.CampaignPage)
	start := (page - 1) * campaignPageSize
	if start >= len(items) {
		return agents.WhatsAppAnswer{Text: "📋 *No more installments*\n\nAsk “Show my campaigns” to see the first page."}, nil
	}

	var personal, household int64
	for _, item := range items {
		if item.SubjectType == "household" {
			household += item.RemainingAmount
		} else {
			personal += item.RemainingAmount
		}
	}
	heading := "🎯 *Campaign balances*"
	if personal > 0 {
		heading += "\nPersonal · *" + m.Money(personal) + "*"
	}
	if household > 0 {
		heading += "\nHousehold (shared) · *" + m.Money(household) + "*"
	}
	end := min(start+campaignPageSize, len(items))
	tip := "Send *CAMPAIGN #" + strconv.FormatInt(items[start].ID, 10) + "* for the first item’s breakdown."
	if end < len(items) {
		tip += fmt.Sprintf("\nShowing %d–%d of %d. Send *CAMPAIGNS %d* for more.", start+1, end, len(items), page+1)
	}
	return campaignReply(ctx, m, heading, items[start:end], false, tip)
}

func installmentLabel(campaign string, id int64, installment int, household bool) string {
	name := shortLabel(campaign)
	if name == "" || unsafeNote.MatchString(name) || agents.SensitiveWhatsAppInput(name) {
		name = "Campaign"
	}
	owner := "Personal"
	if household {
		owner = "Household"
	}
	return fmt.Sprintf("*%s* · %s\nItem #%d · Installment %d", name, owner, id, installment)
}

func campaignReply(ctx context.Context, m *agents.WhatsAppMember, heading string, items []campaigns.Installment, detail bool, tip string) (agents.WhatsAppAnswer, error) {
	parts := []string{heading}
	answer := agents.WhatsAppAnswer{FollowUp: "campaigns"}
	for _, item := range items {
		line := installmentLabel(item.CampaignName, item.ID, item.InstallmentNumber, item.SubjectType == "household") + " · Due " + item.DueDate.Format("2 Jan 2006")
		if detail {
			line += fmt.Sprintf("\nExpected · %s\nPaid · %s\nWaived · %s", m.Money(item.ExpectedAmount), m.Money(item.PaidAmount), m.Money(item.WaivedAmount))
		}
		line += "\nRemaining · *" + m.Money(item.RemainingAmount) + "*"
		if m.CanPayOnline {
			link, err := urls.Route(ctx, "pay.index", "current_family", m.Family.Slug, "obligation", item.ID)
			if err != nil {
				return agents.WhatsAppAnswer{}, err
			}
			line += "\n🔗 " + link
		}
		parts = append(parts, line)
		answer.Obligations = append(answer.Obligations, item.ID)
	}
	if m.CanPayOnline {
		parts = append(parts, "Sign in to FamilyFund to review the installment and fees before paying.")
	} else {
		parts = append(parts, "Online payments are unavailable for this family. Ask your family officer how to pay.")
	}
	if m.Transactions.Proof {
		parts = append(parts, fmt.Sprintf("Already transferred? Attach your receipt with *PROOF CAMPAIGN #%d 4000*, replacing the item number and amount with yours.", items[0].ID))
	}
	if tip != "" {
		parts = append(parts, tip)
	}
	answer.Text = strings.Join(parts, "\n\n")
	return answer, nil
}
