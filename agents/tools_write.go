package agents

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/urls"

	"app/enums"
	"app/mails"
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
	DeliveryMethod string `json:"delivery_method" description:"Delivery channel: email or whatsapp." ai:"enum=email|whatsapp"`
	Email          string `json:"email,omitzero" description:"Invitee email address when delivery_method is email."`
	WhatsappPhone  string `json:"whatsapp_phone,omitzero" description:"Invitee WhatsApp phone number in international E.164 format (e.g. +2348012345678) when delivery_method is whatsapp."`
	Role           string `json:"role" description:"Role to assign: admin, financial_secretary, or member." ai:"enum=admin|financial_secretary|member"`
	Category       string `json:"category" description:"Family contribution category slug."`
}

type preparedInvitation struct {
	DeliveryMethod enums.InvitationDeliveryMethod
	Email          *string
	WhatsappPhone  *string
	Role           enums.Role
	Category       models.FamilyCategory
	MissingCat     bool
}

func prepareInvitation(ctx context.Context, actor *models.User, family *models.Family, membership *models.FamilyMembership, in SendInvitationInput) (preparedInvitation, error) {
	if family == nil || family.IsArchived() || family.IsSuspended() || !canAddMembers(membership) {
		return preparedInvitation{}, newStatusError(http.StatusForbidden, "Only family admins and financial secretaries can send invitations.")
	}

	method := enums.InvitationDeliveryMethod(strings.TrimSpace(in.DeliveryMethod))
	if method == "" {
		method = enums.InvitationDeliveryMethodEmail
	}
	if !method.Valid() {
		return preparedInvitation{}, newStatusError(http.StatusUnprocessableEntity, "delivery_method must be email or whatsapp.")
	}

	role := enums.Role(strings.TrimSpace(in.Role))
	if !role.Valid() {
		return preparedInvitation{}, newStatusError(http.StatusUnprocessableEntity, "role must be admin, financial_secretary, or member.")
	}
	if !canManageRoles(membership) && role != enums.RoleMember {
		return preparedInvitation{}, newStatusError(http.StatusUnprocessableEntity, "Only family admins can invite admin or financial secretary roles.")
	}

	if limitErr, err := memberLimitError(ctx, family); err != nil {
		return preparedInvitation{}, err
	} else if limitErr != "" {
		return preparedInvitation{}, newStatusError(http.StatusUnprocessableEntity, limitErr)
	}

	var emailPtr, phonePtr *string
	if method == enums.InvitationDeliveryMethodEmail {
		email := strings.ToLower(strings.TrimSpace(in.Email))
		if email == "" || len(email) > 255 || !emailPattern.MatchString(email) {
			return preparedInvitation{}, newStatusError(http.StatusUnprocessableEntity, "Enter a valid email address for email invitations.")
		}
		emailPtr = &email

		memberExists, err := db.Table("family_members").
			Join("users", "users.id", "=", "family_members.user_id").
			WhereEq("family_members.family_id", family.ID).
			WhereNull("family_members.archived_at").
			WhereRaw("LOWER(users.email) = ?", email).
			Exists(ctx)
		if err != nil {
			return preparedInvitation{}, err
		}
		if memberExists {
			return preparedInvitation{}, newStatusError(http.StatusUnprocessableEntity, "This user is already a member of your family.")
		}

		pendingExists, err := db.Table("family_invitations").
			WhereEq("family_id", family.ID).
			WhereEq("delivery_method", string(method)).
			WhereNull("accepted_at").
			WhereGt("expires_at", date.Now(ctx).UTC()).
			WhereRaw("LOWER(email) = ?", email).
			Exists(ctx)
		if err != nil {
			return preparedInvitation{}, err
		}
		if pendingExists {
			return preparedInvitation{}, newStatusError(http.StatusUnprocessableEntity, "An invitation is already pending for this email.")
		}
	} else {
		phone := strings.TrimSpace(in.WhatsappPhone)
		if !e164PhonePattern.MatchString(phone) {
			return preparedInvitation{}, newStatusError(http.StatusUnprocessableEntity, "Enter a valid WhatsApp number in international format (e.g. +2348012345678).")
		}
		phonePtr = &phone

		memberExists, err := db.Table("family_members").
			Join("users", "users.id", "=", "family_members.user_id").
			WhereEq("family_members.family_id", family.ID).
			WhereNull("family_members.archived_at").
			WhereEq("users.whatsapp_phone", phone).
			Exists(ctx)
		if err != nil {
			return preparedInvitation{}, err
		}
		if memberExists {
			return preparedInvitation{}, newStatusError(http.StatusUnprocessableEntity, "This WhatsApp number already belongs to a member of your family.")
		}

		pendingExists, err := db.Table("family_invitations").
			WhereEq("family_id", family.ID).
			WhereEq("delivery_method", string(method)).
			WhereNull("accepted_at").
			WhereGt("expires_at", date.Now(ctx).UTC()).
			WhereEq("whatsapp_phone", phone).
			Exists(ctx)
		if err != nil {
			return preparedInvitation{}, err
		}
		if pendingExists {
			return preparedInvitation{}, newStatusError(http.StatusUnprocessableEntity, "An invitation is already pending for this WhatsApp number.")
		}
	}

	slug := strings.TrimSpace(in.Category)
	cat, err := model.Query[models.FamilyCategory]().
		WhereEq("family_id", family.ID).
		WhereEq("slug", slug).
		First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return preparedInvitation{MissingCat: true}, newStatusError(http.StatusUnprocessableEntity, "Choose a valid family contribution category slug.")
		}
		return preparedInvitation{}, err
	}

	return preparedInvitation{
		DeliveryMethod: method,
		Email:          emailPtr,
		WhatsappPhone:  phonePtr,
		Role:           role,
		Category:       cat,
	}, nil
}

// SendInvitationTool creates a human-approval-gated tool for proposing and
// sending family invitations via email or WhatsApp.
func SendInvitationTool(user *models.User, approved map[string]string) ai.FunctionTool[SendInvitationInput] {
	approvals := NewAiToolApprovals()

	return ai.Function(
		ToolNameSendInvitation,
		"Propose sending a family invitation. Choose email or WhatsApp, a contact, an allowed role, and the family contribution category slug. An invitee sets up their own account. The app asks the user to approve delivery.",
		func(ctx context.Context, in SendInvitationInput) (any, error) {
			family, membership, err := activeFamilyAndMembership(ctx, user)
			if err != nil {
				return nil, err
			}
			if family == nil || membership == nil {
				return map[string]any{"error": "User is not associated with a family."}, nil
			}
			if !canAddMembers(membership) {
				return map[string]any{"error": "Only family admins and financial secretaries can send invitations."}, nil
			}

			prepared, prepErr := prepareInvitation(ctx, user, family, membership, in)
			if prepErr != nil {
				resp := map[string]any{"error": prepErr.Error()}
				if prepared.MissingCat {
					cats, _ := model.Query[models.FamilyCategory]().
						WhereEq("family_id", family.ID).
						OrderBy("sort_order").
						Get(ctx)
					avail := make(map[string]string, len(cats))
					for _, c := range cats {
						avail[c.Slug] = c.Name
					}
					resp["available_categories"] = avail
				}
				return resp, nil
			}

			tc, _ := ai.ToolContextFrom(ctx)
			consumed, err := approvals.Consume(ctx, membership, ToolNameSendInvitation, tc.CallID, in, approved)
			if err != nil {
				return nil, err
			}
			if !consumed {
				return map[string]any{"error": "Use the app's approval controls to send this invitation."}, nil
			}

			now := date.Now(ctx).UTC()
			token := str.Random(64)
			catID := prepared.Category.ID
			inviterID := user.ID
			inv := models.FamilyInvitation{
				FamilyID:         family.ID,
				Email:            prepared.Email,
				DeliveryMethod:   prepared.DeliveryMethod,
				WhatsappPhone:    prepared.WhatsappPhone,
				Role:             prepared.Role,
				FamilyCategoryID: &catID,
				Token:            token,
				InvitedBy:        &inviterID,
				ExpiresAt:        now.AddDate(0, 0, 7),
				CreatedAt:        now,
				UpdatedAt:        now,
			}

			if err := db.Table("family_invitations").Insert(ctx, db.Values{
				"family_id":          inv.FamilyID,
				"email":              inv.Email,
				"delivery_method":    string(inv.DeliveryMethod),
				"whatsapp_phone":     inv.WhatsappPhone,
				"role":               string(inv.Role),
				"family_category_id": catID,
				"token":              inv.Token,
				"invited_by":         inviterID,
				"expires_at":         inv.ExpiresAt,
				"created_at":         inv.CreatedAt,
				"updated_at":         inv.UpdatedAt,
			}); err != nil {
				return nil, err
			}

			acceptPath := "/invitations/" + inv.Token + "/accept"
			acceptURL := urls.To(ctx, acceptPath)
			if acceptURL == "" {
				acceptURL = acceptPath
			}
			deliveryWarning := deliverInvitation(ctx, family, &inv, acceptURL)

			resp := map[string]any{
				"status":     "success",
				"message":    fmt.Sprintf("Invitation sent to %s via %s.", inv.Contact(), inv.DeliveryMethod.Label()),
				"source_url": familyRouteURL(family.Slug, "invitations", nil),
			}
			if deliveryWarning != "" {
				resp["warning"] = deliveryWarning
				resp["message"] = deliveryWarning
			}
			return resp, nil
		},
	).NeedsApprovalWhen(func(ctx context.Context, in SendInvitationInput) (bool, error) {
		family, membership, err := activeFamilyAndMembership(ctx, user)
		if err != nil || family == nil || membership == nil || !canAddMembers(membership) {
			return false, nil
		}
		if _, err := prepareInvitation(ctx, user, family, membership, in); err != nil {
			// Invalid or unauthorized input returns false so the handler can
			// report the structured validation error back to the model cleanly.
			return false, nil
		}
		return true, nil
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

// SendInvitationWhatsApp delivers an invitation via WhatsApp. Defaults to
// whatsapp.NewClient().SendInvitation; tests or services.New may override it.
var SendInvitationWhatsApp = func(ctx context.Context, to, familyName, roleLabel, acceptURL string) whatsapp.SendResult {
	return whatsapp.NewClient().SendInvitation(ctx, to, familyName, roleLabel, acceptURL)
}

func deliverInvitation(ctx context.Context, family *models.Family, inv *models.FamilyInvitation, acceptURL string) string {
	if inv.DeliveryMethod == enums.InvitationDeliveryMethodWhatsApp {
		if inv.WhatsappPhone == nil || *inv.WhatsappPhone == "" {
			return "Invitation created, but WhatsApp phone number is missing."
		}
		res := SendInvitationWhatsApp(ctx, *inv.WhatsappPhone, family.Name, inv.Role.Label(), acceptURL)
		if !res.Success {
			if res.Error != "" {
				return "Invitation created, but WhatsApp delivery failed: " + res.Error
			}
			return "Invitation created, but WhatsApp delivery failed."
		}
		return ""
	}
	if inv.Email == nil || *inv.Email == "" {
		return "Invitation created, but email address is missing."
	}
	if err := mail.To(mail.Addr(*inv.Email)).Send(ctx, mails.FamilyInvitationMail{
		Invitation: *inv,
		FamilyName: family.Name,
		RoleLabel:  inv.Role.Label(),
		ExpiresAt:  inv.ExpiresAt.Format("Jan 2, 2006"),
		AcceptURL:  acceptURL,
	}); err != nil {
		return "Invitation created, but email delivery failed: " + err.Error()
	}
	return ""
}
