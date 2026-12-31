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
			lines = append(lines, "• *INVITE* · “Please invite ada@example.com” or share up to 20 contacts")
		}
		if a.Remind {
			lines = append(lines, "• *REMIND 2026-03* · “Give everyone who still owes for March 2026 a nudge”")
		}
		if a.Payment {
			lines = append(lines, "• *PAYMENT 4000 Ada Okafor* · “Log 4000 from Ada Okafor by bank transfer”")
		}
		if a.Expense {
			lines = append(lines, "• *EXPENSE 1500 Transport* · “We spent 1500 on transport yesterday. Please log it.”")
		}
		if a.ReviewProof || a.Decide || a.Requests {
			lines = append(lines, "• *PENDING* · “What’s waiting for my review?”")
		}
	} else if a.Eligible() {
		lines = append(lines, "Enable transactions in your FamilyFund profile for officer actions.")
	}
	if len(lines) == 0 {
		return ""
	}
	lines = append(lines, "Ask in your own words or send *TRANSACTIONS* for examples. Review the preview, then type the exact confirmation or send *CANCEL*.")
	return "🧾 *Transactions*\n" + strings.Join(lines, "\n")
}

func (a WhatsAppTransactions) instructions() string {
	s := `
Requests to act are proposals for review only. Never confirm changes. Do not propose an action for multiple requests, exceptions, a denial or a question about a past action.
- invite: the user wants to invite people to join the family, with or without contact details. [contact] stands for a destination handled privately by FamilyFund. Set only intent. Never return contacts, names or roles.
- remind: the user wants to nudge ONE named member to pay their dues. Copy that name exactly, without possessives.
- remind_all: only for an explicit request to follow up with everyone who owes. Never infer all when the person or group is unclear.
- remind_previous: explicit request about the member or unpaid list just discussed ("Could you give them a gentle nudge?").
- remind_scope: unclear recipients or unsupported subset. For reminders only use month/year when the speaker specifies the contribution period. Otherwise use 0 for both, even if today is known.
- transactions: a request for the full list of supported transaction shortcuts. Use chat for how-to questions and guidance. New payment, expense and proof drafts require one exact whole amount. Set year, month and receipt to 0. Keep unused fields empty. Only suggest new proof submissions for today.
- record_expense: the officer wants to log spending or submit a new expense for approval. Copy the exact expense purpose and amount, and any stated spending date verbatim into paid_on. Leave paid_on empty for an unspecified date. Use expense_details if the amount or purpose is missing. Never confuse money spent by the family with a member contribution.
- For existing items, [item] stands for the officer's exact item number, [reason] for their own reason. Return ONLY an intent, all other fields empty or zero. review_expense and review_proof mean inspect a single expense request or payment proof without deciding it. Never interpret a request to inspect something as approval.
- Requests to see the queue or review multiple items use pending_proofs or pending_expenses. Only explicit instructions to make a decision on one item can use approve_expense, reject_expense, approve_proof or reject_proof. Signing off means approve. Declining means reject. Use post_expense only to mark an already approved expense paid. Approving an expense never posts it. No bulk, conditional or implicit decisions.`
	if a.Proof {
		s += " Use submit_proof if the speaker reports making a contribution themselves or wants to submit a receipt."
	}
	if a.Enabled() && a.Payment {
		s += " Use record_payment for an officer asking to log a contribution received from a named family member, including casual wording like putting down cash or crediting a transfer. Copy the exact amount and payer. Copy a stated payment date into paid_on. FamilyFund defaults to bank transfer and today, so leave paid_on empty if no date appears. Use payment_details if the name or amount is missing, or the date or method is ambiguous. Never record a request to pay, check or chase a payment."
	}
	return s
}

func SensitiveWhatsAppInput(text string) bool {
	return sensitiveInput.MatchString(text)
}
