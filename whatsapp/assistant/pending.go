package assistant

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/urls"

	"app/agents"
	"app/expenses"
)

func pendingReviews(ctx context.Context, m *agents.WhatsAppMember, kind string) (string, error) {
	a := m.Transactions
	proofsAllowed := a.ReviewProof && kind != "pending_expenses"
	expensesAllowed := (a.Requests || a.Decide) && kind != "pending_proofs" && kind != "campaign_review"
	if !proofsAllowed && !expensesAllowed {
		return restricted, nil
	}
	if !a.Enabled() {
		return transactionHelp(ctx, m), nil
	}
	if kind == "campaign_review" {
		if !m.CanViewCampaigns {
			return restricted, nil
		}
		link, err := urls.Route(ctx, "payment-proofs.index", m.Family.Slug)
		if err != nil {
			return "", err
		}
		return "📎 *Review campaign proofs in FamilyFund*\n\nSign in to check the receipt and campaign allocation before deciding.\n" + link, nil
	}
	var lines []string
	if proofsAllowed {
		proofs, err := openProofs(m).With("membership.user").OrderBy("id").Limit(5).Get(ctx)
		if err != nil {
			return "", err
		}
		if len(proofs) > 0 {
			link, err := urls.Route(ctx, "payment-proofs.index", m.Family.Slug)
			if err != nil {
				return "", err
			}
			lines = append(lines, "📎 *Payment proofs*")
			for _, proof := range proofs {
				if proof.Membership == nil {
					continue
				}
				lines = append(lines, fmt.Sprintf("• #%d · %s · %s · %s", proof.ID, shortLabel(proof.Membership.DisplayName()), m.Money(proof.Amount), proof.PaidAt.Format("2 Jan 2006")))
			}
			lines = append(lines, fmt.Sprintf("Try “Show me payment proof #%d” to inspect it. Use *APPROVE PROOF %d* or *REJECT PROOF %d* with a reason.\n%s", proofs[0].ID, proofs[0].ID, proofs[0].ID, link))
		}
	}
	if expensesAllowed {
		requests, err := openRequests(m).WhereNotNull("requested_by").With("approvals").OrderBy("id").Limit(5).Get(ctx)
		if err != nil {
			return "", err
		}
		if len(requests) > 0 {
			link, err := urls.Route(ctx, "expense-requests.index", m.Family.Slug)
			if err != nil {
				return "", err
			}
			lines = append(lines, "📋 *Expense requests*")
			for i := range requests {
				r := &requests[i]
				required, err := expenses.RequiredForRequest(m.Family, r)
				if err != nil {
					return "Check the expense approval settings in FamilyFund.", nil
				}
				count := 0
				canVote := a.Decide && *r.RequestedBy != m.UserID
				for _, vote := range r.Approvals {
					if vote.UserID == m.UserID {
						canVote = false
					}
					if vote.Decision == "approved" && vote.UserID != *r.RequestedBy {
						count++
					}
				}
				hint := "Awaiting review"
				switch {
				case count >= required && a.Requests:
					hint = fmt.Sprintf("After payment · *POST EXPENSE %d*", r.ID)
				case count >= required:
					hint = "Awaiting posting"
				case canVote:
					hint = fmt.Sprintf("*APPROVE EXPENSE %d* or *REJECT EXPENSE %d* with a reason", r.ID, r.ID)
				}
				lines = append(lines, fmt.Sprintf("• #%d · %s · %s · %d/%d approvals\n%s", r.ID, shortLabel(r.Description), m.Money(r.Amount), count, required, hint))
			}
			lines = append(lines, fmt.Sprintf("Try “Show me expense request #%d” for details.", requests[0].ID), link)
		}
	}
	if len(lines) == 0 {
		return "✅ *Nothing pending* · No open items match that request.", nil
	}
	return strings.Join(lines, "\n") + "\n\nShowing up to five per category. Open FamilyFund for the full list.", nil
}

func shortLabel(value string) string {
	label := []rune(agents.WhatsAppLabel(value))
	if len(label) > 60 {
		return string(label[:59]) + "…"
	}
	return string(label)
}
