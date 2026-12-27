package finance

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
)

// RoleTemplate defines one of the four built-in family role templates.
type RoleTemplate struct {
	Name        string
	Slug        string
	AllBranches bool
	Permissions []string
}

// SystemRoleTemplates returns the four immutable built-in role templates.
func SystemRoleTemplates() map[string]RoleTemplate {
	allPerms := enums.AllFamilyPermissionValues()
	return map[string]RoleTemplate{
		models.FamilyRoleSystemOwner: {
			Name:        "Owner",
			Slug:        "owner",
			AllBranches: true,
			Permissions: allPerms,
		},
		models.FamilyRoleSystemAdmin: {
			Name:        "Administrator",
			Slug:        "administrator",
			AllBranches: true,
			Permissions: allPerms,
		},
		models.FamilyRoleSystemFinancialSecretary: {
			Name:        "Financial Secretary",
			Slug:        "financial-secretary",
			AllBranches: true,
			Permissions: []string{
				string(enums.FamilyPermissionMembersView),
				string(enums.FamilyPermissionPaymentsRecord),
				string(enums.FamilyPermissionExpensesRecord),
				string(enums.FamilyPermissionExpensesApprove),
				string(enums.FamilyPermissionReportsView),
				string(enums.FamilyPermissionExportsDownload),
				string(enums.FamilyPermissionReconciliationManage),
				string(enums.FamilyPermissionCampaignsManage),
				string(enums.FamilyPermissionSchedulesManage),
				string(enums.FamilyPermissionAuditsView),
			},
		},
		models.FamilyRoleSystemMember: {
			Name:        "Member",
			Slug:        "member",
			AllBranches: false,
			Permissions: []string{},
		},
	}
}

// EnsureBuiltInRoles creates any missing built-in system roles for family.
func EnsureBuiltInRoles(ctx context.Context, family *models.Family) (map[string]*models.FamilyRole, error) {
	roles := make(map[string]*models.FamilyRole, 4)
	for key, tpl := range SystemRoleTemplates() {
		existing, err := model.Query[models.FamilyRole]().
			WhereEq("family_id", family.ID).
			WhereEq("system_key", key).
			First(ctx)
		if err == nil {
			r := existing
			roles[key] = &r
			continue
		} else if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}

		sk := key
		ab := tpl.AllBranches
		role := models.FamilyRole{
			FamilyID:    family.ID,
			Name:        tpl.Name,
			Slug:        tpl.Slug,
			SystemKey:   &sk,
			IsSystem:    true,
			AllBranches: &ab,
			Permissions: db.JSON[[]string]{V: tpl.Permissions},
		}
		if err := model.Create(ctx, &role); err != nil {
			return nil, err
		}
		roles[key] = &role
	}
	return roles, nil
}

// GoalProgressRow is a family goal paired with its computed current amount and percentage.
type GoalProgressRow struct {
	Goal          models.FamilyGoal `json:"goal"`
	CurrentAmount int64             `json:"current_amount"`
	ProgressPct   float64           `json:"progress_pct"`
}

// ListGoalProgress returns all non-archived goals for family with live ledger progress.
func ListGoalProgress(ctx context.Context, family *models.Family) ([]GoalProgressRow, error) {
	goals, err := model.Query[models.FamilyGoal]().
		WhereEq("family_id", family.ID).
		WhereNull("archived_at").
		OrderBy("deadline").
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	return BuildGoalProgress(ctx, family, goals)
}

// BuildGoalProgress computes period-bounded ledger progress for the given family goals.
func BuildGoalProgress(ctx context.Context, family *models.Family, goals []models.FamilyGoal) ([]GoalProgressRow, error) {
	today := date.Of(date.Now(ctx).UTC())
	out := make([]GoalProgressRow, 0, len(goals))
	for _, g := range goals {
		endDate := g.Deadline
		if today.Before(endDate) {
			endDate = today
		}

		var current int64
		if !g.StartsOn.After(endDate) {
			from := g.StartsOn.String()
			before := time.Date(endDate.Year, endDate.Month, endDate.Day, 0, 0, 0, 0, time.UTC).
				AddDate(0, 0, 1).
				Format("2006-01-02")

			p, errP := effectivePaymentsSum(ctx, family.ID, nil, from, before)
			if errP != nil {
				return nil, errP
			}
			c, errC := effectiveCampaignAllocationsSum(ctx, family.ID, nil, from, before)
			if errC != nil {
				return nil, errC
			}
			if g.Measure == enums.GoalMeasureNetSavings {
				a, errA := effectiveAdjustmentsSum(ctx, family.ID, nil, from, before)
				if errA != nil {
					return nil, errA
				}
				e, errE := effectiveExpensesSum(ctx, family.ID, nil, from, before)
				if errE != nil {
					return nil, errE
				}
				current = p + c + a - e
			} else {
				current = p + c
			}
		}

		pct := 0.0
		if g.TargetAmount > 0 {
			pct = (float64(current) / float64(g.TargetAmount)) * 100
			if pct < 0 {
				pct = 0
			} else if pct > 100 {
				pct = 100
			}
		}
		out = append(out, GoalProgressRow{
			Goal:          g,
			CurrentAmount: current,
			ProgressPct:   pct,
		})
	}
	return out, nil
}

// OnboardingStep is one checklist item in the family onboarding flow.
type OnboardingStep struct {
	Key         string `json:"key"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Completed   bool   `json:"completed"`
	Optional    bool   `json:"optional"`
	URL         string `json:"url"`
}

// OnboardingCounts tracks invitation statuses.
type OnboardingCounts struct {
	Pending  int `json:"pending"`
	Expired  int `json:"expired"`
	Accepted int `json:"accepted"`
}

// OnboardingRule summarizes a contribution category rule.
type OnboardingRule struct {
	Name          string `json:"name"`
	MonthlyAmount int64  `json:"monthly_amount"`
}

// OnboardingNext points to the next incomplete required step.
type OnboardingNext struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// OnboardingStatus summarizes a family's setup checklist.
type OnboardingStatus struct {
	Completed   int              `json:"completed"`
	Total       int              `json:"total"`
	Next        *OnboardingNext  `json:"next"`
	Steps       []OnboardingStep `json:"steps"`
	Invitations OnboardingCounts `json:"invitations"`
	Rules       []OnboardingRule `json:"rules"`
}

// OnboardingForFamily computes setup progress for family.
func OnboardingForFamily(ctx context.Context, family *models.Family) (OnboardingStatus, error) {
	settingsURL := fmt.Sprintf("/f/%s/family/settings", family.Slug)
	invitationsURL := fmt.Sprintf("/f/%s/family/invitations?invite=1", family.Slug)
	paymentsURL := fmt.Sprintf("/f/%s/payments", family.Slug)

	cats, err := model.Query[models.FamilyCategory]().
		WhereEq("family_id", family.ID).
		OrderBy("sort_order").
		OrderBy("name").
		Get(ctx)
	if err != nil {
		return OnboardingStatus{}, err
	}
	rules := make([]OnboardingRule, 0, len(cats))
	for _, c := range cats {
		rules = append(rules, OnboardingRule{Name: c.Name, MonthlyAmount: c.MonthlyAmount})
	}

	now := date.Now(ctx).UTC()
	invs, err := model.Query[models.FamilyInvitation]().WhereEq("family_id", family.ID).Get(ctx)
	if err != nil {
		return OnboardingStatus{}, err
	}
	var counts OnboardingCounts
	for _, inv := range invs {
		if inv.AcceptedAt != nil {
			counts.Accepted++
		} else if inv.ExpiresAt.After(now) {
			counts.Pending++
		} else {
			counts.Expired++
		}
	}

	memberCount, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereNull("archived_at").
		Count(ctx)
	if err != nil {
		return OnboardingStatus{}, err
	}
	payTotal, err := EffectivePaymentsTotal(ctx, family.ID, nil)
	if err != nil {
		return OnboardingStatus{}, err
	}

	legacy := family.TrialStartedAt == nil
	steps := []OnboardingStep{
		{
			Key:         "workspace",
			Title:       "Review family details",
			Description: fmt.Sprintf("Check your family name (%s), currency (%s), and contribution due day (%d).", family.Name, family.Currency, family.DueDay),
			URL:         settingsURL,
			Completed:   legacy || family.DetailsReviewedAt != nil,
		},
		{
			Key:         "rules",
			Title:       "Review contribution rules",
			Description: "Check the categories and monthly amounts that apply to your family.",
			URL:         settingsURL + "#contribution-categories",
			Completed:   len(rules) > 0 && (legacy || family.ContributionRulesReviewedAt != nil),
		},
		{
			Key:         "members",
			Title:       "Invite or add a member",
			Description: "Send an invitation so your family member can create their own password or sign in with an existing account.",
			URL:         invitationsURL,
			Completed:   memberCount > 1 || counts.Pending > 0,
		},
		{
			Key:         "payment",
			Title:       "Receive the first contribution",
			Description: "Record a real payment or let a member pay online.",
			URL:         paymentsURL,
			Completed:   payTotal > 0,
			Optional:    true,
		},
		{
			Key:         "bank",
			Title:       "Add bank details",
			Description: "Set up the bank details needed for online payments.",
			URL:         settingsURL,
			Completed:   family.HasBankDetails(),
			Optional:    true,
		},
		{
			Key:         "reminders",
			Title:       "Choose a reminder schedule",
			Description: "Choose reminder days, a time, and delivery channels.",
			URL:         settingsURL + "#reminder-settings",
			Completed:   family.ReminderSettings != nil,
			Optional:    true,
		},
	}

	var completed, total int
	var next *OnboardingNext
	for _, s := range steps {
		if s.Optional {
			continue
		}
		total++
		if s.Completed {
			completed++
		} else if next == nil {
			next = &OnboardingNext{Title: s.Title, URL: s.URL}
		}
	}

	return OnboardingStatus{
		Completed:   completed,
		Total:       total,
		Next:        next,
		Steps:       steps,
		Invitations: counts,
		Rules:       rules,
	}, nil
}

// CreateInvitationInput holds validated inputs to invite a member to a family.
type CreateInvitationInput struct {
	Family           *models.Family
	InvitedBy        *models.User
	DeliveryMethod   enums.InvitationDeliveryMethod
	Email            *string
	WhatsappPhone    *string
	Role             enums.Role
	FamilyCategoryID *int64
	ExpiresIn        time.Duration
}

// CreateInvitation validates uniqueness and creates a pending FamilyInvitation row with a random token.
func CreateInvitation(ctx context.Context, input CreateInvitationInput) (*models.FamilyInvitation, error) {
	if input.FamilyCategoryID != nil {
		if *input.FamilyCategoryID <= 0 {
			return nil, errors.New("the selected category does not belong to this family")
		}
		catExists, err := model.Query[models.FamilyCategory]().
			WhereEq("family_id", input.Family.ID).
			WhereEq("id", *input.FamilyCategoryID).
			Exists(ctx)
		if err != nil {
			return nil, err
		}
		if !catExists {
			return nil, errors.New("the selected category does not belong to this family")
		}
	}
	if input.DeliveryMethod == enums.InvitationDeliveryMethodEmail {
		if input.Email == nil || strings.TrimSpace(*input.Email) == "" {
			return nil, errors.New("an email address is required")
		}
		lower := strings.ToLower(strings.TrimSpace(*input.Email))
		input.Email = &lower
		input.WhatsappPhone = nil

		isMember, err := db.Table("family_members").
			Join("users", "users.id", "=", "family_members.user_id").
			WhereEq("family_members.family_id", input.Family.ID).
			WhereRaw("LOWER(users.email) = ?", lower).
			Exists(ctx)
		if err != nil {
			return nil, err
		}
		if isMember {
			return nil, errors.New("this user is already a member of your family")
		}

		pending, err := model.Query[models.FamilyInvitation]().
			WhereEq("family_id", input.Family.ID).
			WhereEq("delivery_method", input.DeliveryMethod).
			WhereNull("accepted_at").
			Where("expires_at", ">", date.Now(ctx).UTC()).
			WhereRaw("LOWER(email) = ?", lower).
			Exists(ctx)
		if err != nil {
			return nil, err
		}
		if pending {
			return nil, errors.New("an invitation is already pending for this email")
		}
	} else {
		if input.WhatsappPhone == nil || strings.TrimSpace(*input.WhatsappPhone) == "" {
			return nil, errors.New("a WhatsApp phone number is required")
		}
		phone := strings.TrimSpace(*input.WhatsappPhone)
		input.WhatsappPhone = &phone
		input.Email = nil

		isMember, err := db.Table("family_members").
			Join("users", "users.id", "=", "family_members.user_id").
			WhereEq("family_members.family_id", input.Family.ID).
			WhereEq("users.whatsapp_phone", phone).
			Exists(ctx)
		if err != nil {
			return nil, err
		}
		if isMember {
			return nil, errors.New("this WhatsApp number already belongs to a member of your family")
		}

		pending, err := model.Query[models.FamilyInvitation]().
			WhereEq("family_id", input.Family.ID).
			WhereEq("delivery_method", input.DeliveryMethod).
			WhereNull("accepted_at").
			Where("expires_at", ">", date.Now(ctx).UTC()).
			WhereEq("whatsapp_phone", phone).
			Exists(ctx)
		if err != nil {
			return nil, err
		}
		if pending {
			return nil, errors.New("an invitation is already pending for this WhatsApp number")
		}
	}

	if input.ExpiresIn <= 0 {
		input.ExpiresIn = 7 * 24 * time.Hour
	}

	tokBytes := make([]byte, 32)
	if _, err := rand.Read(tokBytes); err != nil {
		return nil, err
	}
	inv := models.FamilyInvitation{
		FamilyID:         input.Family.ID,
		Email:            input.Email,
		DeliveryMethod:   input.DeliveryMethod,
		WhatsappPhone:    input.WhatsappPhone,
		Role:             input.Role,
		FamilyCategoryID: input.FamilyCategoryID,
		Token:            hex.EncodeToString(tokBytes),
		InvitedBy:        &input.InvitedBy.ID,
		ExpiresAt:        date.Now(ctx).UTC().Add(input.ExpiresIn),
	}
	if err := model.Create(ctx, &inv); err != nil {
		return nil, err
	}
	return &inv, nil
}

var nonSlugChars = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	lower := strings.ToLower(strings.TrimSpace(s))
	slug := nonSlugChars.ReplaceAllString(lower, "-")
	return strings.Trim(slug, "-")
}
