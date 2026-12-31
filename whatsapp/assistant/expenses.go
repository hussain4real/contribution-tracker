package assistant

import (
	"context"
	"fmt"
	"strings"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"app/agents"
	"app/expenses"
	"app/finance"
	"app/models"
	"app/reconciliation"
)

func expensePreview(ctx context.Context, m *agents.WhatsAppMember, in transactionInput, day date.Date) (review, error) {
	if err := reconciliation.EnsureDateIsWritable(ctx, m.FamilyID, day); err != nil {
		return review{}, err
	}
	required, err := expenses.RequiredApprovals(m.Family, in.Amount)
	if err != nil {
		return review{}, refusal("The family owner needs to check the expense approval settings.")
	}
	r := review{Required: required}
	action := "🧾 *Record expense?*"
	effect := "This will reduce the fund balance."
	if required > 0 {
		if !m.Transactions.Requests {
			return review{}, refusal("This expense requires independent approval. Open FamilyFund to check the family’s approval settings and branch permissions.")
		}
		action = "📋 *Submit expense for approval?*"
		effect = fmt.Sprintf("Independent approvals required · *%d*\nThe balance changes only when an approved expense is posted.", required)
	} else if m.Family.BranchesEnabled {
		id, err := finance.ResolveWriteBranchID(ctx, m.User, m.Family, nil, nil)
		if err != nil || id == nil {
			return review{}, refusal(restricted)
		}
		branch, err := model.Query[models.FamilyBranch]().WhereEq("family_id", m.FamilyID).WhereEq("id", *id).WhereNull("archived_at").First(ctx)
		if err != nil {
			return review{}, refusal(restricted)
		}
		r.BranchID = id
		effect = "Branch · " + agents.WhatsAppLabel(branch.Name) + "\n" + effect
	}
	r.Body = fmt.Sprintf("%s\n\n%s · *%s*\nSpent · %s\n%s", action, agents.WhatsAppLabel(in.Detail), m.Money(in.Amount), day.Format("2 Jan 2006"), effect)
	return r, nil
}

func openRequests(m *agents.WhatsAppMember) *model.Builder[models.ExpenseRequest] {
	return model.Query[models.ExpenseRequest]().WhereEq("family_id", m.FamilyID).
		WhereIn("status", []string{"submitted", "approved"}).
		WhereRaw("NOT EXISTS (SELECT 1 FROM expenses WHERE expense_request_id = expense_requests.id)")
}

func requestReview(ctx context.Context, m *agents.WhatsAppMember, in transactionInput) (review, error) {
	req, err := openRequests(m).WhereEq("id", in.Record).With("approvals", "category").First(ctx)
	if db.IsNotFound(err) {
		return review{}, refusal("That expense request isn’t available. Send *PENDING* to check open items.")
	}
	if err != nil {
		return review{}, err
	}
	if req.RequestedBy == nil || (req.ExpenseCategoryID != nil && (req.Category == nil || req.Category.FamilyID != m.FamilyID)) {
		return review{}, refusal(restricted)
	}
	if in.Kind != "post_expense" && in.Kind != "review_expense" {
		if *req.RequestedBy == m.UserID {
			return review{}, refusal("🔒 Another officer must review your expense request.")
		}
		for _, approval := range req.Approvals {
			if approval.UserID == m.UserID {
				return review{}, refusal("You’ve already reviewed this expense request.")
			}
		}
	}
	required, err := expenses.RequiredForRequest(m.Family, &req)
	if err != nil {
		return review{}, refusal("The family owner needs to check the expense approval settings.")
	}
	count, err := expenses.ApprovedCount(ctx, &req)
	if err != nil {
		return review{}, err
	}
	action := "Approve"
	effect := "This records your decision. Posting the expense is a separate step."
	switch in.Kind {
	case "post_expense":
		if count < required {
			return review{}, refusal(fmt.Sprintf("⏳ *More approvals needed* · %d of %d received.", count, required))
		}
		if err := reconciliation.EnsureDateIsWritable(ctx, m.FamilyID, req.SpentAt); err != nil {
			return review{}, err
		}
		action = "Post"
		effect = "Confirm only after payment. This records spending and reduces the balance. No money will be transferred."
	case "reject_expense":
		action = "Reject"
		effect = "Reason · " + agents.WhatsAppLabel(in.Detail)
	}
	link, err := urls.Route(ctx, "expense-requests.index", "current_family", m.Family.Slug, "entry", req.ID)
	if err != nil {
		return review{}, err
	}
	description := agents.WhatsAppLabel(req.Description)
	if req.Category != nil {
		description += " · " + agents.WhatsAppLabel(req.Category.Name)
	}
	if in.Kind == "review_expense" {
		return review{Body: fmt.Sprintf("📋 *Expense request #%d*\n\n%s\n%s · *%s*\nApprovals · %d of %d\n\n🔗 *Review in FamilyFund*\n%s\n\n_Viewing this request doesn’t change it._",
			req.ID, description, req.SpentAt.Format("2 Jan 2006"), m.Money(req.Amount), count, required, link)}, nil
	}
	body := fmt.Sprintf("📋 *%s expense #%d?*\n\n%s\n%s · *%s*\nApprovals · %d of %d\n%s\n\n🔗 *Review in FamilyFund*\n%s",
		action, req.ID, description, req.SpentAt.Format("2 Jan 2006"), m.Money(req.Amount), count, required, effect, link)
	return review{Body: body, Target: req.ID, Required: required, Version: fmt.Sprintf("%d/%s/%d", *req.RequestedBy, req.Status, req.UpdatedAt.UnixNano())}, nil
}

func (d *draft) applyExpense(ctx context.Context, m *agents.WhatsAppMember, key uuid.UUID) (string, error) {
	in := d.Input
	if in.Kind == "expense" {
		day, err := date.Parse(in.Day)
		if err != nil {
			return "", err
		}
		if d.Review.Required > 0 {
			req := models.ExpenseRequest{FamilyID: m.FamilyID, RequestedBy: &m.UserID, Amount: in.Amount, Description: in.Detail, SpentAt: day, IdempotencyKey: key}
			if err := expenses.SubmitRequest(ctx, m.Family, &req); err != nil {
				return "", err
			}
			return fmt.Sprintf("📋 *Expense request #%d submitted*\n\n%s · Independent approvals required · *%d*\nThe fund balance is unchanged.", req.ID, m.Money(in.Amount), req.RequiredApprovals), nil
		}
		exp, err := expenses.PostExpense(ctx, &models.Expense{FamilyID: &m.FamilyID, BranchID: d.Review.BranchID, RecordedBy: &m.UserID,
			Amount: in.Amount, Description: in.Detail, SpentAt: day, IdempotencyKey: &key})
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("✅ *Expense #%d recorded*\n\n%s · %s", exp.ID, agents.WhatsAppLabel(exp.Description), m.Money(exp.Amount)), nil
	}
	req, err := openRequests(m).WhereEq("id", in.Record).LockForUpdate().First(ctx)
	if err != nil {
		return "", err
	}
	if in.Kind == "post_expense" {
		exp, err := expenses.Pay(ctx, &req, m.User)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("✅ *Expense request #%d posted*\n\nExpense #%d · %s", req.ID, exp.ID, m.Money(exp.Amount)), nil
	}
	decision := "approved"
	var reason *string
	if in.Kind == "reject_expense" {
		decision = "rejected"
		reason = &in.Detail
	}
	if err := expenses.Decide(ctx, &req, m.User, decision, reason); err != nil {
		return "", err
	}
	if decision == "rejected" {
		return fmt.Sprintf("✅ *Expense request #%d rejected* · No expense was posted.", req.ID), nil
	}
	count, err := expenses.ApprovedCount(ctx, &req)
	if err != nil {
		return "", err
	}
	lines := []string{fmt.Sprintf("✅ *Approval recorded for expense #%d* · %d of %d", req.ID, count, d.Review.Required)}
	if count >= d.Review.Required && m.Transactions.Requests {
		lines = append(lines, fmt.Sprintf("After payment, type “Mark expense request #%d as paid” or *POST EXPENSE %d* to review and record it.", req.ID, req.ID))
	} else {
		lines = append(lines, "The expense has not been posted.")
	}
	return strings.Join(lines, "\n\n"), nil
}
