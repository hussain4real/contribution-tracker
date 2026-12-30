package agents

import (
	"context"
	"strings"

	"app/enums"
	"app/expenses"
	"app/plans"
)

type WhatsAppTransactions struct {
	GrantID                                                        int64
	Proof, Payment, Expense, ReviewProof, Decide, Requests, Remind bool
	Invite, InviteOfficers                                         bool
}

func (a WhatsAppTransactions) Eligible() bool {
	return a.Payment || a.Expense || a.Decide || a.Remind || a.Invite
}

func (a WhatsAppTransactions) Enabled() bool {
	return a.GrantID > 0 && a.Eligible()
}

func (m *WhatsAppMember) BranchIDs() []int64 {
	return m.branches
}

func (m *WhatsAppMember) transactionAccess(ctx context.Context, ent plans.Entitlements) error {
	a := &m.Transactions
	a.Proof = plans.AllowsStrict(ent, plans.PaymentProofs)
	if m.branches != nil && len(m.branches) == 0 {
		return nil
	}
	can := func(p enums.FamilyPermission) bool { return membershipHasPermission(m.FamilyMembership, p) }
	officer := m.Role == enums.RoleAdmin || m.Role == enums.RoleFinancialSecretary
	a.Invite = m.branches == nil && m.CanInvite(enums.RoleMember)
	a.InviteOfficers = a.Invite && m.CanInvite(enums.RoleAdmin)
	a.Payment = plans.AllowsStrict(ent, plans.ManualPayments) && can(enums.FamilyPermissionPaymentsRecord) && can(enums.FamilyPermissionMembersView)
	a.Expense = can(enums.FamilyPermissionExpensesRecord)
	a.ReviewProof = a.Proof && a.Payment && officer
	// Expense requests have no branch column. An assigned-branch role cannot review family-wide requests.
	if !officer || m.branches != nil || !plans.AllowsStrict(ent, plans.ExpenseApprovals) {
		return nil
	}
	supported, err := expenses.SupportsApprovals(ctx, m.Family)
	if err != nil {
		return err
	}
	a.Requests = supported && a.Expense
	a.Decide = supported && can(enums.FamilyPermissionExpensesApprove)
	return nil
}

func (a WhatsAppTransactions) Help() string {
	var lines []string
	if a.Proof {
		lines = append(lines, "• *SCAN* · Caption a transfer photo to preview the amount and date",
			"• *PROOF 4000* · Attach your receipt with this caption for officer review",
			"• *PROOFS* · Track your submissions, or *PROOF #42* for details")
	}
	if a.Enabled() {
		if a.Invite {
			lines = append(lines, "• *INVITE* · Share up to 20 contact cards or type INVITE with numbers or emails separated by commas")
		}
		if a.Remind {
			lines = append(lines, "• *REMIND 2026-03* · Preview WhatsApp reminders for unpaid members")
		}
		if a.Payment {
			lines = append(lines, "• *PAYMENT 4000 Ada Okafor* · Record a contribution")
		}
		if a.Expense {
			lines = append(lines, "• *EXPENSE 1500 Transport* · Record spending or request approval")
		}
		if a.ReviewProof || a.Decide || a.Requests {
			lines = append(lines, "• *PENDING* · Review proofs or expense requests")
		}
	} else if a.Eligible() {
		lines = append(lines, "Enable transactions in your FamilyFund profile for officer actions.")
	}
	if len(lines) == 0 {
		return ""
	}
	lines = append(lines, "Send *TRANSACTIONS* for examples. Review each action before confirming or send *CANCEL*.")
	return "🧾 *Transactions*\n" + strings.Join(lines, "\n")
}

func (a WhatsAppTransactions) instructions() string {
	s := " For transactions, use transactions to explain how to proceed if details are missing, a date other than today is mentioned, or a review or approval is requested. Never confirm changes. " +
		"Only suggest a draft when one exact amount is given for today. For drafts set year, month and receipt to 0. Keep unused fields empty."
	if a.Proof {
		s += " Use submit_proof if the speaker reports making a contribution themselves or wants to submit a receipt."
	}
	if a.Enabled() && a.Payment {
		s += " Use record_payment for an explicit request to record a contribution from a named family member."
	}
	if a.Enabled() && a.Expense {
		s += " Use record_expense for an explicit request to record spending with a description."
	}
	return s
}

func SensitiveWhatsAppInput(text string) bool {
	return sensitiveInput.MatchString(text)
}
