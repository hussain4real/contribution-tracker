package agents

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/finance"
	"app/models"
	"app/whatsapp"
)

const (
	ToolNameRecordPayment         = "record_payment"
	ToolNameRecordExpense         = "record_expense"
	ToolNameRecordFundAdjustment  = "record_fund_adjustment"
	ToolNameGenerateContributions = "generate_contributions"
	ToolNameSendInvitation        = "send_invitation"
	ToolNameChangeFamilyWorkflow  = "change_family_workflow"
)

// RecordPaymentInput is the schema input for record_payment (draft-only).
type RecordPaymentInput struct {
	MemberName  string `json:"member_name" description:"Name or display name of the family member making the payment."`
	Amount      int64  `json:"amount" description:"Payment amount in whole currency units (at least 1)." ai:"min=1"`
	PaidAt      string `json:"paid_at,omitzero" description:"Payment date in YYYY-MM-DD format. Defaults to today."`
	Notes       string `json:"notes,omitzero" description:"Optional notes about the payment."`
	TargetYear  *int   `json:"target_year,omitzero" description:"Optional target contribution year (2020-2030)." ai:"min=2020,max=2030"`
	TargetMonth *int   `json:"target_month,omitzero" description:"Optional target contribution month (1-12)." ai:"min=1,max=12"`
}

// RecordPaymentTool prepares a payment draft for human review in FamilyFund.
// It NEVER writes to payments or payment_batches.
func RecordPaymentTool(user *models.User) ai.FunctionTool[RecordPaymentInput] {
	drafts := NewAiActionDrafts()
	return ai.Function(
		ToolNameRecordPayment,
		"Prepares a payment draft for human review in FamilyFund. Return the review_url to the user. This tool never posts financial records, even if asked to confirm in chat.",
		func(ctx context.Context, in RecordPaymentInput) (any, error) {
			family, membership, err := activeFamilyAndMembership(ctx, user)
			if err != nil {
				return nil, err
			}
			if family == nil || membership == nil {
				return map[string]any{"error": "User is not associated with a family."}, nil
			}
			if !canRecordPayments(membership) {
				return map[string]any{"error": "You do not have permission to record payments. Only admins and financial secretaries can do this."}, nil
			}
			if !drafts.Allowed(ctx, user, family, enums.AiActionKindPayment) {
				return map[string]any{"error": "You do not have permission to prepare this action."}, nil
			}

			memberName := strings.TrimSpace(in.MemberName)
			if memberName == "" {
				return map[string]any{"error": "Please provide the member name."}, nil
			}
			if in.Amount < 1 {
				return map[string]any{"error": "Amount is required and must be at least 1."}, nil
			}

			paidAt := strings.TrimSpace(in.PaidAt)
			if paidAt == "" {
				paidAt = date.Now(ctx).UTC().Format("2006-01-02")
			}

			allActive, err := model.Query[models.FamilyMembership]().
				WhereEq("family_id", family.ID).
				WhereNull("archived_at").
				With("family_category", "user").
				Get(ctx)
			if err != nil {
				return nil, err
			}

			needle := strings.ToLower(memberName)
			var matches []models.FamilyMembership
			for _, m := range allActive {
				disp := strings.ToLower(m.DisplayName())
				userName := ""
				if m.User != nil {
					userName = strings.ToLower(m.User.Name)
				}
				if strings.Contains(disp, needle) || (userName != "" && strings.Contains(userName, needle)) {
					matches = append(matches, m)
				}
			}

			if len(matches) == 0 {
				return map[string]any{"error": fmt.Sprintf("No active family member found matching %q.", memberName)}, nil
			}
			if len(matches) > 1 {
				names := make([]string, len(matches))
				for i, m := range matches {
					names[i] = m.DisplayName()
				}
				return map[string]any{
					"error":            "Multiple members match that name. Please be more specific.",
					"matching_members": names,
				}, nil
			}

			target := matches[0]
			if target.MonthlyAmount() == nil {
				name := target.DisplayName()
				if target.User != nil && target.User.Name != "" {
					name = target.User.Name
				}
				return map[string]any{"error": fmt.Sprintf("%s does not have a contribution category assigned. Please assign one first.", name)}, nil
			}

			if in.TargetYear != nil && in.TargetMonth != nil {
				now := date.Now(ctx).UTC()
				targetDate := time.Date(*in.TargetYear, time.Month(*in.TargetMonth), 1, 0, 0, 0, 0, time.UTC)
				maxAdvance := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 6, 0)
				if targetDate.After(maxAdvance) {
					return map[string]any{"error": "Advance payments are limited to 6 months ahead."}, nil
				}
			}

			values := map[string]any{
				"member_id": target.UserID,
				"member":    target.DisplayName(),
				"amount":    in.Amount,
				"paid_at":   paidAt,
			}
			if strings.TrimSpace(in.Notes) != "" {
				values["notes"] = strings.TrimSpace(in.Notes)
			}
			if in.TargetYear != nil {
				values["target_year"] = *in.TargetYear
			}
			if in.TargetMonth != nil {
				values["target_month"] = *in.TargetMonth
			}

			res, err := drafts.Create(ctx, user, family, enums.AiActionKindPayment, values)
			if err != nil {
				return map[string]any{"error": err.Error()}, nil
			}
			return res, nil
		},
	)
}

// RecordExpenseInput is the schema input for record_expense (draft-only).
type RecordExpenseInput struct {
	Amount      int64  `json:"amount" description:"Expense amount in whole currency units (at least 1)." ai:"min=1"`
	Description string `json:"description" description:"Description of the family expense."`
	SpentAt     string `json:"spent_at,omitzero" description:"Expense date in YYYY-MM-DD format. Defaults to today."`
}

// RecordExpenseTool prepares an expense draft for human review in FamilyFund.
// It NEVER writes to expenses.
func RecordExpenseTool(user *models.User) ai.FunctionTool[RecordExpenseInput] {
	drafts := NewAiActionDrafts()
	return ai.Function(
		ToolNameRecordExpense,
		"Prepares an expense draft for human review in FamilyFund. Return the review_url to the user. This tool never posts financial records, even if asked to confirm in chat.",
		func(ctx context.Context, in RecordExpenseInput) (any, error) {
			family, membership, err := activeFamilyAndMembership(ctx, user)
			if err != nil {
				return nil, err
			}
			if family == nil || membership == nil {
				return map[string]any{"error": "User is not associated with a family."}, nil
			}
			if !canRecordPayments(membership) {
				return map[string]any{"error": "You do not have permission to record expenses. Only admins and financial secretaries can do this."}, nil
			}
			if in.Amount < 1 {
				return map[string]any{"error": "Amount is required and must be at least 1."}, nil
			}
			desc := strings.TrimSpace(in.Description)
			if desc == "" {
				return map[string]any{"error": "A description is required for the expense."}, nil
			}
			if !drafts.Allowed(ctx, user, family, enums.AiActionKindExpense) {
				return map[string]any{"error": "You do not have permission to prepare this action."}, nil
			}

			required, err := requiredExpenseApprovals(family, in.Amount)
			if err != nil {
				return map[string]any{"error": err.Error()}, nil
			}
			if required > 0 {
				return map[string]any{
					"status":  "approval_required",
					"message": "Submit an expense request and obtain independent approvals before recording this expense.",
					"url":     familyRouteURL(family.Slug, "expense-requests", nil),
				}, nil
			}

			spentAt := strings.TrimSpace(in.SpentAt)
			if spentAt == "" {
				spentAt = date.Now(ctx).UTC().Format("2006-01-02")
			}

			res, err := drafts.Create(ctx, user, family, enums.AiActionKindExpense, map[string]any{
				"amount":      in.Amount,
				"description": desc,
				"spent_at":    spentAt,
			})
			if err != nil {
				return map[string]any{"error": err.Error()}, nil
			}
			return res, nil
		},
	)
}

// RecordFundAdjustmentInput is the schema input for record_fund_adjustment (draft-only).
type RecordFundAdjustmentInput struct {
	Amount      int64  `json:"amount" description:"Non-zero whole number adjustment amount (positive for inflows, negative for outflows)."`
	Description string `json:"description" description:"Description of the fund adjustment (donation, correction, interest, refund, etc.)."`
	RecordedAt  string `json:"recorded_at,omitzero" description:"Date in YYYY-MM-DD format. Defaults to today."`
}

// RecordFundAdjustmentTool prepares a fund adjustment draft for human review in
// FamilyFund. It NEVER writes to fund_adjustments.
func RecordFundAdjustmentTool(user *models.User) ai.FunctionTool[RecordFundAdjustmentInput] {
	drafts := NewAiActionDrafts()
	return ai.Function(
		ToolNameRecordFundAdjustment,
		"Prepares an adjustment draft for human review in FamilyFund. Return the review_url to the user. This tool never posts financial records, even if asked to confirm in chat.",
		func(ctx context.Context, in RecordFundAdjustmentInput) (any, error) {
			family, membership, err := activeFamilyAndMembership(ctx, user)
			if err != nil {
				return nil, err
			}
			if family == nil || membership == nil {
				return map[string]any{"error": "User is not associated with a family."}, nil
			}
			if !canRecordPayments(membership) {
				return map[string]any{"error": "You do not have permission to record fund adjustments. Only admins and financial secretaries can do this."}, nil
			}
			if in.Amount == 0 {
				return map[string]any{"error": "Amount is required and must be a non-zero whole number."}, nil
			}
			desc := strings.TrimSpace(in.Description)
			if desc == "" {
				return map[string]any{"error": "A description is required for the fund adjustment."}, nil
			}
			if !drafts.Allowed(ctx, user, family, enums.AiActionKindAdjustment) {
				return map[string]any{"error": "You do not have permission to prepare this action."}, nil
			}

			recordedAt := strings.TrimSpace(in.RecordedAt)
			if recordedAt == "" {
				recordedAt = date.Now(ctx).UTC().Format("2006-01-02")
			}

			res, err := drafts.Create(ctx, user, family, enums.AiActionKindAdjustment, map[string]any{
				"amount":      in.Amount,
				"description": desc,
				"recorded_at": recordedAt,
			})
			if err != nil {
				return map[string]any{"error": err.Error()}, nil
			}
			return res, nil
		},
	)
}

// GenerateContributionsInput is the schema input for generate_contributions (draft-only).
type GenerateContributionsInput struct {
	Year  *int `json:"year,omitzero" description:"Year (2020-2030). Defaults to current year." ai:"min=2020,max=2030"`
	Month *int `json:"month,omitzero" description:"Month (1-12). Defaults to current month." ai:"min=1,max=12"`
}

// GenerateContributionsTool prepares a contributions generation draft for human
// review in FamilyFund. It NEVER inserts into contributions.
func GenerateContributionsTool(user *models.User) ai.FunctionTool[GenerateContributionsInput] {
	drafts := NewAiActionDrafts()
	return ai.Function(
		ToolNameGenerateContributions,
		"Prepares a contributions draft for human review in FamilyFund. Return the review_url to the user. This tool never posts financial records, even if asked to confirm in chat.",
		func(ctx context.Context, in GenerateContributionsInput) (any, error) {
			family, membership, err := activeFamilyAndMembership(ctx, user)
			if err != nil {
				return nil, err
			}
			if family == nil || membership == nil {
				return map[string]any{"error": "User is not associated with a family."}, nil
			}
			if !isAdmin(membership) {
				return map[string]any{"error": "Only family admins can generate contributions."}, nil
			}
			if !drafts.Allowed(ctx, user, family, enums.AiActionKindContributions) {
				return map[string]any{"error": "You do not have permission to prepare this action."}, nil
			}

			now := date.Now(ctx).UTC()
			year := now.Year()
			month := int(now.Month())
			if in.Year != nil {
				year = *in.Year
			}
			if in.Month != nil {
				month = *in.Month
			}

			res, err := drafts.Create(ctx, user, family, enums.AiActionKindContributions, map[string]any{
				"year":  year,
				"month": month,
			})
			if err != nil {
				return map[string]any{"error": err.Error()}, nil
			}
			return res, nil
		},
	)
}

// SendInvitationInput is the schema input for send_invitation (approval-gated).
type SendInvitationInput struct {
	Contacts       []string `json:"contacts,omitzero" description:"For 2 to 20 recipients, one explicit email or international WhatsApp number per person. Omit single-recipient fields when using this list."`
	DeliveryMethod string   `json:"delivery_method,omitzero" description:"For one recipient only, email or whatsapp." ai:"enum=email|whatsapp"`
	Email          string   `json:"email,omitzero" description:"Invitee email address when delivery_method is email."`
	WhatsappPhone  string   `json:"whatsapp_phone,omitzero" description:"Invitee WhatsApp phone number in international E.164 format (e.g. +2348012345678) when delivery_method is whatsapp."`
	Role           string   `json:"role,omitzero" description:"Default member. Only specify another role when the user explicitly requests it." ai:"enum=member|admin|financial_secretary"`
	Category       string   `json:"category,omitzero" description:"Optional family contribution category slug. Omit unless requested."`
}

func (in SendInvitationInput) prepare(ctx context.Context, user *models.User, family *models.Family, membership *models.FamilyMembership) (finance.CreateInvitationInput, error) {
	input := finance.CreateInvitationInput{
		Family: family, InvitedBy: user, DeliveryMethod: enums.InvitationDeliveryMethod(strings.TrimSpace(in.DeliveryMethod)),
		Role: enums.Role(strings.TrimSpace(in.Role)), Email: &in.Email, WhatsappPhone: &in.WhatsappPhone,
	}
	if input.DeliveryMethod == "" {
		input.DeliveryMethod = enums.InvitationDeliveryMethodEmail
	}
	if !canAddMembers(membership) {
		return input, finance.ErrCannotInvite
	}
	if input.Role != "" && input.Role != enums.RoleMember && !canManageRoles(membership) {
		return input, newStatusError(http.StatusUnprocessableEntity, "Only family admins can invite admin or financial secretary roles.")
	}
	if strings.TrimSpace(in.Email) != "" && strings.TrimSpace(in.WhatsappPhone) != "" {
		return input, newStatusError(http.StatusUnprocessableEntity, "Choose just one email address or WhatsApp number.")
	}
	if slug := strings.TrimSpace(in.Category); slug != "" {
		id, err := db.Table("family_categories").WhereEq("family_id", family.ID).WhereEq("slug", slug).Value[int64](ctx, "id")
		if db.IsNotFound(err) {
			return input, newStatusError(http.StatusUnprocessableEntity, "Choose a valid family contribution category slug or leave it blank.")
		}
		if err != nil {
			return input, err
		}
		input.FamilyCategoryID = &id
	}
	if len(in.Contacts) > 0 {
		if in.DeliveryMethod != "" || in.Email != "" || in.WhatsappPhone != "" {
			return input, newStatusError(http.StatusUnprocessableEntity, "Use contacts alone for multiple recipients.")
		}
		if input.Role == "" {
			input.Role = enums.RoleMember
		}
		batch := finance.InvitationBatch{Base: input, Contacts: in.Contacts}
		return input, batch.Check(ctx, whatsapp.NewClient())
	}
	return finance.CheckInvitation(ctx, input)
}

func invitationFailure(err error) (any, error) {
	var invalid *finance.InvitationError
	var status *StatusError
	if errors.As(err, &invalid) || errors.As(err, &status) || errors.Is(err, finance.ErrCannotInvite) {
		return map[string]any{"error": err.Error()}, nil
	}
	return nil, err
}

func SendInvitationTool(user *models.User, approved map[string]string) ai.FunctionTool[SendInvitationInput] {
	approvals := NewAiToolApprovals()
	return ai.Function(
		ToolNameSendInvitation,
		"Propose one invitation or one list of 2 to 20 invitations for approval. Use one shared role and category, defaulting to Member without a category.",
		func(ctx context.Context, in SendInvitationInput) (any, error) {
			family, membership, err := activeFamilyAndMembership(ctx, user)
			if err != nil {
				return nil, err
			}
			input, err := in.prepare(ctx, user, family, membership)
			if err != nil {
				return invitationFailure(err)
			}
			tc, _ := ai.ToolContextFrom(ctx)
			if approved == nil {
				return map[string]any{"error": "Use the app's approval controls to send this invitation."}, nil
			}
			consumed, err := approvals.Consume(ctx, membership, ToolNameSendInvitation, tc.CallID, in, approved)
			if err != nil {
				return nil, err
			}
			if !consumed {
				return map[string]any{"error": "Use the app's approval controls to send this invitation."}, nil
			}
			if len(in.Contacts) > 0 {
				batch := finance.InvitationBatch{Base: input, Contacts: in.Contacts}
				if err := batch.Queue(ctx, whatsapp.NewClient()); err != nil {
					return invitationFailure(err)
				}
				return map[string]any{
					"status":     "queued",
					"message":    fmt.Sprintf("%d invitations queued as %s. Check Family Invitations for sending and acceptance.", len(in.Contacts), input.Role.Label()),
					"source_url": familyRouteURL(family.Slug, "family/invitations", nil),
				}, nil
			}
			inv, err := finance.CreateInvitation(ctx, input)
			if err != nil {
				return invitationFailure(err)
			}
			resp := map[string]any{
				"status":     "success",
				"message":    fmt.Sprintf("Invitation sent via %s as %s.", inv.DeliveryMethod.Label(), inv.Role.Label()),
				"source_url": familyRouteURL(family.Slug, "family/invitations", nil),
			}
			if err := finance.DeliverInvitation(ctx, family, inv, whatsapp.NewClient()); err != nil {
				resp["status"] = "delivery_unconfirmed"
				resp["message"] = "Invitation created, but delivery couldn’t be confirmed. Check Family Invitations before trying again."
			}
			return resp, nil
		},
	).NeedsApprovalWhen(func(ctx context.Context, in SendInvitationInput) (bool, error) {
		family, membership, err := activeFamilyAndMembership(ctx, user)
		if err != nil {
			return false, err
		}
		_, err = in.prepare(ctx, user, family, membership)
		return err == nil, nil
	})
}

// ChangeFamilyWorkflowTool creates a human-approval-gated tool for proposing
// and applying routine family workflow changes.
func ChangeFamilyWorkflowTool(ctx context.Context, actor *models.User, family *models.Family, approved map[string]string) ai.FunctionTool[WorkflowOperationInput] {
	workflows := NewAiFamilyWorkflows()
	approvals := NewAiToolApprovals()

	available := workflows.availableSummary(ctx, actor, family, "change")
	description := fmt.Sprintf("Propose a family change for the user to approve. Use exact IDs and supplied values. Available actions and input fields: %s.", available)

	return ai.Function(ToolNameChangeFamilyWorkflow, description, func(ctx context.Context, in WorkflowOperationInput) (any, error) {
		if family == nil {
			return map[string]any{"error": "This action is unavailable for your family or permissions."}, nil
		}
		fresh, membership, err := freshMembershipForFamily(ctx, actor, family.ID)
		if err != nil || fresh == nil || membership == nil {
			return map[string]any{"error": "This action is unavailable for your family or permissions."}, nil
		}

		if _, err := workflows.ChangeData(ctx, actor, fresh, in.Operation, in.Input); err != nil {
			return map[string]any{"error": err.Error()}, nil
		}

		tc, _ := ai.ToolContextFrom(ctx)
		consumed, err := approvals.Consume(ctx, membership, ToolNameChangeFamilyWorkflow, tc.CallID, in, approved)
		if err != nil {
			return nil, err
		}
		if !consumed {
			return map[string]any{"error": "Use the app's approval controls for this change."}, nil
		}

		result, err := workflows.Apply(ctx, actor, fresh, in.Operation, in.Input)
		if err != nil {
			return map[string]any{"error": err.Error()}, nil
		}
		return result, nil
	}).NeedsApprovalWhen(func(ctx context.Context, in WorkflowOperationInput) (bool, error) {
		if family == nil {
			return false, nil
		}
		if _, err := workflows.ChangeData(ctx, actor, family, in.Operation, in.Input); err != nil {
			return false, nil
		}
		return true, nil
	})
}
