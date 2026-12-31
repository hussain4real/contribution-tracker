package assistant

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/agents"
	"app/enums"
	"app/finance"
	"app/models"
	"app/reconciliation"
)

func prepare(ctx context.Context, m *agents.WhatsAppMember, in transactionInput) (review, error) {
	a := m.Transactions
	if in.Kind == "scan" {
		if !a.Proof {
			return review{}, refusal(restricted)
		}
		return proofPreview(ctx, m, in, date.Date{})
	}
	if in.Kind != "proof" && !a.Enabled() {
		if a.Eligible() {
			return review{}, refusal(transactionHelp(ctx, m))
		}
		return review{}, refusal(restricted)
	}
	switch in.Kind {
	case "invite":
		return in.Invitation.preview(ctx, m)
	case "remind":
		return reminderPreview(ctx, m, in)
	case "review_proof", "approve_proof", "reject_proof":
		if !a.ReviewProof {
			return review{}, refusal(restricted)
		}
		return proofReview(ctx, m, in)
	case "review_expense":
		if !a.Decide && !a.Requests {
			return review{}, refusal(restricted)
		}
		return requestReview(ctx, m, in)
	case "approve_expense", "reject_expense", "post_expense":
		if (in.Kind == "post_expense" && !a.Requests) || (in.Kind != "post_expense" && !a.Decide) {
			return review{}, refusal(restricted)
		}
		return requestReview(ctx, m, in)
	}
	day, err := date.Parse(in.Day)
	if err != nil || day.Year < 1 || day.After(date.Of(date.Now(ctx).UTC())) || in.Amount <= 0 || in.Amount > 999999999 {
		return review{}, refusal("📅 *Check the amount and date*\n\nUse a positive whole amount and a valid date no later than today.")
	}
	if in.Kind == "proof" && a.Proof {
		return proofPreview(ctx, m, in, day)
	}
	if in.Kind == "expense" && a.Expense {
		return expensePreview(ctx, m, in, day)
	}
	if in.Kind != "payment" || !a.Payment {
		return review{}, refusal(restricted)
	}
	member, hint, err := m.FindMember(ctx, in.Detail)
	if err != nil {
		return review{}, err
	}
	if member == nil {
		return review{}, refusal(hint)
	}
	return paymentPreview(ctx, m, member.ID, in.Amount, day, in.Method)
}

func paymentMember(ctx context.Context, m *agents.WhatsAppMember, id int64) (*models.FamilyMembership, error) {
	member, err := model.Query[models.FamilyMembership]().WhereEq("family_id", m.FamilyID).WhereEq("id", id).
		WhereNull("archived_at").With("user", "family_category").LockForUpdate().First(ctx)
	if db.IsNotFound(err) {
		return nil, refusal(restricted)
	}
	if err != nil {
		return nil, err
	}
	if member.User == nil || member.User.IsArchived() {
		return nil, refusal(restricted)
	}
	if err := finance.EnsureBranchAccessible(ctx, m.User, m.Family, member.PrimaryBranchID, false); err != nil {
		return nil, err
	}
	return &member, nil
}

func paymentPreview(ctx context.Context, m *agents.WhatsAppMember, id, amount int64, day date.Date, method enums.PaymentMethod) (review, error) {
	if err := reconciliation.EnsureDateIsWritable(ctx, m.FamilyID, day); err != nil {
		return review{}, err
	}
	target, err := paymentMember(ctx, m, id)
	if err != nil {
		return review{}, err
	}
	if target.MonthlyAmount() == nil {
		return review{}, refusal("Assign this member a contribution category in FamilyFund first.")
	}
	preview, err := finance.PreviewPaymentAllocation(ctx, target.User, m.Family, target, amount, nil, nil)
	if err != nil || len(preview.Allocations) == 0 {
		return review{}, refusal("I couldn’t allocate this payment. Check the contribution category, amount and six-month advance limit in FamilyFund.")
	}
	lines := []string{"💳 *Record contribution payment?*",
		"Member · " + agents.WhatsAppLabel(target.DisplayName()),
		"Amount · *" + m.Money(amount) + "*",
		"Paid · " + day.Format("2 Jan 2006") + " · " + method.Label(),
	}
	if m.Family.BranchesEnabled {
		branch, err := paymentBranch(ctx, m, target)
		if err != nil {
			return review{}, err
		}
		lines = append(lines, "Branch · "+agents.WhatsAppLabel(branch.Name))
		target.PrimaryBranchID = &branch.ID
	}
	lines = append(lines, "\n*Allocation · oldest balance first*")
	for _, line := range preview.Allocations {
		if m.BranchIDs() != nil {
			c, err := model.Query[models.Contribution]().WhereEq("family_id", m.FamilyID).WhereEq("user_id", target.UserID).
				WhereEq("year", line.Year).WhereEq("month", line.Month).First(ctx)
			if err != nil && !db.IsNotFound(err) {
				return review{}, err
			}
			if err == nil && (c.BranchID == nil || !slices.Contains(m.BranchIDs(), *c.BranchID)) {
				return review{}, refusal(restricted)
			}
		}
		lines = append(lines, "• "+line.Period+" · "+m.Money(line.Amount))
	}
	duplicate, err := model.Query[models.PaymentBatch]().WhereEq("family_id", m.FamilyID).
		WhereEq("family_membership_id", target.ID).WhereEq("paid_at", day).WhereEq("total_amount", amount).
		WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = payment_batches.id)", models.PaymentBatchMorphType).
		Exists(ctx)
	if err != nil {
		return review{}, err
	}
	if duplicate {
		lines = append(lines, "\n⚠️ *Possible duplicate* · This member already has a payment for this amount on this date. Confirm only if this is a separate payment.")
	}
	lines = append(lines, "\nThis posts a payment and queues the member’s receipt.")
	return review{Body: strings.Join(lines, "\n"), Target: target.ID, BranchID: target.PrimaryBranchID, Allocations: preview.Allocations, Version: fmt.Sprint(target.UserID)}, nil
}

func paymentBranch(ctx context.Context, m *agents.WhatsAppMember, target *models.FamilyMembership) (models.FamilyBranch, error) {
	q := model.Query[models.FamilyBranch]().WhereEq("family_id", m.FamilyID)
	if target.PrimaryBranchID != nil {
		q = q.WhereEq("id", *target.PrimaryBranchID)
	}
	branch, err := q.OrderByDesc("is_head_office").OrderBy("id").First(ctx)
	if err != nil || branch.IsArchived() {
		return branch, refusal(restricted)
	}
	return branch, nil
}

func (d *draft) apply(ctx context.Context, m *agents.WhatsAppMember, file *proofFile, key uuid.UUID, guard *transactionGuard) (string, error) {
	switch d.Input.Kind {
	case "invite":
		return d.Input.Invitation.create(ctx, m, guard, d.LinkID)
	case "remind":
		return d.queueReminders(ctx, m)
	case "proof":
		return d.submitProof(ctx, m, file)
	case "approve_proof", "reject_proof":
		return d.decideProof(ctx, m)
	case "expense", "approve_expense", "reject_expense", "post_expense":
		return d.applyExpense(ctx, m, key)
	case "payment":
		member, err := paymentMember(ctx, m, d.Review.Target)
		if err != nil {
			return "", err
		}
		day, err := date.Parse(d.Input.Day)
		if err != nil {
			return "", err
		}
		batch, err := finance.CreateBatch(ctx, finance.CreateBatchInput{
			Member: member.User, Family: m.Family, RecordedBy: m.User, Amount: d.Input.Amount, PaidAt: day,
			Method: d.Input.Method, Source: enums.PaymentSourceManual, IdempotencyKey: d.ID,
			ExpectedAllocations: d.Review.Allocations, ReviewExpiresAt: &d.Expires,
		})
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("✅ *Payment recorded* · Receipt #%d\n\n%s · %s · %s", batch.ReceiptNumber,
			agents.WhatsAppLabel(batch.MemberName), m.Money(batch.TotalAmount), batch.PaidAt.Format("2 Jan 2006")), nil
	}
	return "", refusal(restricted)
}
