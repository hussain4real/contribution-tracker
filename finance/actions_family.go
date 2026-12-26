package finance

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/audit"
	"app/enums"
	"app/models"
	"app/plans"
)

// AssignFamilyCategory assigns (or clears) a membership's category with historical assignment tracking.
func AssignFamilyCategory(ctx context.Context, membership *models.FamilyMembership, category *models.FamilyCategory, actor *models.User, effectiveImmediately bool) (*models.FamilyMembership, error) {
	if category != nil && category.FamilyID != membership.FamilyID {
		return nil, errors.New("the selected category does not belong to this family")
	}

	var result *models.FamilyMembership
	err := db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := model.Query[models.FamilyMembership]().
			WhereEq("id", membership.ID).
			With("family_category").
			LockForUpdate().
			First(ctx)
		if err != nil {
			return err
		}

		now := date.Now(ctx).UTC()
		monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
		if !effectiveImmediately {
			monthStart = addMonthsNoOverflow(monthStart, 1)
		}
		effFrom := date.Date{Year: monthStart.Year(), Month: monthStart.Month(), Day: 1}
		effFromStr := effFrom.String()
		dayBefore := monthStart.AddDate(0, 0, -1)
		dayBeforeDate := date.Date{Year: dayBefore.Year(), Month: dayBefore.Month(), Day: dayBefore.Day()}

		// Ensure historical assignment exists before replacing.
		if locked.FamilyCategory != nil {
			hasExisting, err := model.Query[models.FamilyMembershipCategoryAssignment]().
				WhereEq("family_membership_id", locked.ID).
				Exists(ctx)
			if err != nil {
				return err
			}
			if !hasExisting {
				createdAt := locked.CreatedAt.UTC()
				startsAt := date.Date{Year: createdAt.Year(), Month: createdAt.Month(), Day: 1}
				var until *date.Date
				if startsAt.Before(effFrom) {
					u := dayBeforeDate
					until = &u
				}
				var actorID *int64
				if actor != nil {
					id := actor.ID
					actorID = &id
				}
				hist := models.FamilyMembershipCategoryAssignment{
					FamilyMembershipID: locked.ID,
					FamilyCategoryID:   locked.FamilyCategory.ID,
					AssignedBy:         actorID,
					CategoryName:       locked.FamilyCategory.Name,
					CategorySlug:       locked.FamilyCategory.Slug,
					MonthlyAmount:      locked.FamilyCategory.MonthlyAmount,
					EffectiveFrom:      startsAt,
					EffectiveUntil:     until,
				}
				if err := model.Create(ctx, &hist); err != nil {
					return err
				}
			}
		}

		if _, err := model.Query[models.FamilyMembershipCategoryAssignment]().
			WhereEq("family_membership_id", locked.ID).
			Where("effective_from", ">=", effFromStr).
			Delete(ctx); err != nil {
			return err
		}

		if _, err := model.Query[models.FamilyMembershipCategoryAssignment]().
			WhereEq("family_membership_id", locked.ID).
			Where("effective_from", "<", effFromStr).
			WhereRaw("(effective_until IS NULL OR effective_until >= ?)", effFromStr).
			Update(ctx, db.Values{
				"effective_until": dayBeforeDate,
				"updated_at":      now,
			}); err != nil {
			return err
		}

		var catID *int64
		if category != nil {
			id := category.ID
			catID = &id
			var actorID *int64
			if actor != nil {
				aid := actor.ID
				actorID = &aid
			}
			newAssign := models.FamilyMembershipCategoryAssignment{
				FamilyMembershipID: locked.ID,
				FamilyCategoryID:   category.ID,
				AssignedBy:         actorID,
				CategoryName:       category.Name,
				CategorySlug:       category.Slug,
				MonthlyAmount:      category.MonthlyAmount,
				EffectiveFrom:      effFrom,
			}
			if err := model.Create(ctx, &newAssign); err != nil {
				return err
			}
			if _, err := audit.RecordCategoryAssigned(ctx, locked.FamilyID, &newAssign); err != nil {
				return err
			}
		}

		if err := model.Update(ctx, &locked, db.Values{
			"family_category_id": catID,
			"category":           nil,
			"updated_at":         now,
		}); err != nil {
			return err
		}

		result = &locked
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// ArchiveFamily soft-archives a family with a 30-day purge window and deactivates report schedules.
func ArchiveFamily(ctx context.Context, family *models.Family, actor *models.User, reason string) (*models.Family, error) {
	if family.IsArchived() {
		return family, nil
	}

	var result *models.Family
	err := db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx).UTC()
		purgeAfter := now.AddDate(0, 0, 30)
		actorID := actor.ID
		trimmed := strings.TrimSpace(reason)

		if err := model.Update(ctx, family, db.Values{
			"archived_at":    now,
			"archived_by":    actorID,
			"archive_reason": trimmed,
			"purge_after":    purgeAfter,
			"updated_at":     now,
		}); err != nil {
			return err
		}

		if _, err := model.Query[models.ReportSchedule]().
			WhereEq("family_id", family.ID).
			Update(ctx, db.Values{"is_active": false, "updated_at": now}); err != nil {
			return err
		}

		result = family
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// RestoreFamily restores an archived family if the 30-day grace window has not expired.
func RestoreFamily(ctx context.Context, family *models.Family) (*models.Family, error) {
	if !family.IsArchived() {
		return family, nil
	}
	if family.PurgeAfter != nil && family.PurgeAfter.Before(date.Now(ctx).UTC()) {
		return nil, errors.New("the 30-day restoration window has expired")
	}

	if err := model.Update(ctx, family, db.Values{
		"archived_at":    nil,
		"archived_by":    nil,
		"archive_reason": nil,
		"purge_after":    nil,
		"updated_at":     date.Now(ctx).UTC(),
	}); err != nil {
		return nil, err
	}
	return family, nil
}

// OnboardNgoInput holds validated data for provisioning a new NGO family workspace and its two officers.
type OnboardNgoInput struct {
	Name                       string
	DueDay                     int64
	AdminName                  string
	AdminEmail                 string
	AdminWhatsApp              string
	FinancialSecretaryName     string
	FinancialSecretaryEmail    string
	FinancialSecretaryWhatsApp string
}

// OnboardNgoResult holds the created NGO family, default category, users, and one-time temporary passwords.
type OnboardNgoResult struct {
	Family            models.Family
	Category          models.FamilyCategory
	Admin             models.User
	AdminPassword     string
	Secretary         models.User
	SecretaryPassword string
}

// OnboardNgoFamily provisions a family workspace with trial window, default category, roles, admin, and financial secretary.
func OnboardNgoFamily(ctx context.Context, input OnboardNgoInput) (OnboardNgoResult, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return OnboardNgoResult{}, errors.New("family name is required")
	}
	adminEmail := strings.ToLower(strings.TrimSpace(input.AdminEmail))
	secEmail := strings.ToLower(strings.TrimSpace(input.FinancialSecretaryEmail))
	if adminEmail == "" || secEmail == "" {
		return OnboardNgoResult{}, errors.New("admin and financial secretary emails are required")
	}
	if adminEmail == secEmail {
		return OnboardNgoResult{}, errors.New("admin and financial secretary must have distinct email addresses")
	}
	dueDay := input.DueDay
	if dueDay < 1 || dueDay > 28 {
		dueDay = 28
	}

	adminPass, err := generateTempPassword()
	if err != nil {
		return OnboardNgoResult{}, err
	}
	secPass, err := generateTempPassword()
	if err != nil {
		return OnboardNgoResult{}, err
	}
	adminHash, err := hash.Make(ctx, adminPass)
	if err != nil {
		return OnboardNgoResult{}, err
	}
	secHash, err := hash.Make(ctx, secPass)
	if err != nil {
		return OnboardNgoResult{}, err
	}

	var out OnboardNgoResult
	err = db.Transaction(ctx, func(ctx context.Context) error {
		slug := slugify(name)
		if slug == "" {
			slug = "family"
		}
		if exists, err := model.Query[models.Family]().WhereEq("slug", slug).Exists(ctx); err != nil {
			return err
		} else if exists {
			suffix := make([]byte, 3)
			_, _ = rand.Read(suffix)
			slug = fmt.Sprintf("%s-%s", slug, hex.EncodeToString(suffix))
		}

		trial := plans.NewTrial(ctx)
		fam := models.Family{
			Name:           name,
			Slug:           slug,
			Currency:       "NGN",
			DueDay:         dueDay,
			TrialStartedAt: &trial.TrialStartedAt,
			TrialEndsAt:    &trial.TrialEndsAt,
		}
		if err := model.Create(ctx, &fam); err != nil {
			return err
		}

		cat := models.FamilyCategory{
			FamilyID:      fam.ID,
			Name:          "Member",
			Slug:          "member",
			MonthlyAmount: 1000,
			SortOrder:     1,
		}
		if err := model.Create(ctx, &cat); err != nil {
			return err
		}

		roles, err := EnsureBuiltInRoles(ctx, &fam)
		if err != nil {
			return err
		}

		now := date.Now(ctx).UTC()
		adminWA := strings.TrimSpace(input.AdminWhatsApp)
		secWA := strings.TrimSpace(input.FinancialSecretaryWhatsApp)

		admin := models.User{
			Name:                 strings.TrimSpace(input.AdminName),
			Email:                adminEmail,
			WhatsappPhone:        nullableNonEmpty(adminWA),
			Password:             adminHash,
			MustChangePasswordAt: &now,
			Role:                 enums.RoleAdmin,
			FamilyID:             &fam.ID,
			CurrentFamilyID:      &fam.ID,
			FamilyCategoryID:     &cat.ID,
		}
		if err := model.Create(ctx, &admin); err != nil {
			return err
		}

		sec := models.User{
			Name:                 strings.TrimSpace(input.FinancialSecretaryName),
			Email:                secEmail,
			WhatsappPhone:        nullableNonEmpty(secWA),
			Password:             secHash,
			MustChangePasswordAt: &now,
			Role:                 enums.RoleFinancialSecretary,
			FamilyID:             &fam.ID,
			CurrentFamilyID:      &fam.ID,
			FamilyCategoryID:     &cat.ID,
		}
		if err := model.Create(ctx, &sec); err != nil {
			return err
		}

		var ownerRoleID, secRoleID *int64
		if r := roles[models.FamilyRoleSystemOwner]; r != nil {
			id := r.ID
			ownerRoleID = &id
		}
		if r := roles[models.FamilyRoleSystemFinancialSecretary]; r != nil {
			id := r.ID
			secRoleID = &id
		}

		adminMem := models.FamilyMembership{
			FamilyID:         fam.ID,
			UserID:           admin.ID,
			Role:             enums.RoleAdmin,
			FamilyRoleID:     ownerRoleID,
			FamilyCategoryID: &cat.ID,
		}
		if err := model.Create(ctx, &adminMem); err != nil {
			return err
		}
		if _, err := audit.RecordMembershipCreated(ctx, &adminMem); err != nil {
			return err
		}

		secMem := models.FamilyMembership{
			FamilyID:         fam.ID,
			UserID:           sec.ID,
			Role:             enums.RoleFinancialSecretary,
			FamilyRoleID:     secRoleID,
			FamilyCategoryID: &cat.ID,
		}
		if err := model.Create(ctx, &secMem); err != nil {
			return err
		}
		if _, err := audit.RecordMembershipCreated(ctx, &secMem); err != nil {
			return err
		}

		out = OnboardNgoResult{
			Family:            fam,
			Category:          cat,
			Admin:             admin,
			AdminPassword:     adminPass,
			Secretary:         sec,
			SecretaryPassword: secPass,
		}
		return nil
	})
	if err != nil {
		return OnboardNgoResult{}, err
	}
	return out, nil
}

// PaystackSubscriptionClient is the minimal Paystack API interface required by SubscribeFamilyToPlan.
type PaystackSubscriptionClient interface {
	CreatePlan(ctx context.Context, payload map[string]any) (map[string]any, error)
	CreateCustomer(ctx context.Context, payload map[string]any) (map[string]any, error)
	InitializeTransaction(ctx context.Context, payload map[string]any) (map[string]any, error)
}

// SubscriptionInitResult is returned by SubscribeFamilyToPlan.
type SubscriptionInitResult struct {
	AccessCode       string `json:"access_code"`
	AuthorizationURL string `json:"authorization_url"`
	Reference        string `json:"reference"`
}

// SubscribeFamilyToPlan creates missing Paystack plan/customer records, records a pending PaystackTransaction, and initializes checkout.
func SubscribeFamilyToPlan(ctx context.Context, client PaystackSubscriptionClient, user *models.User, family *models.Family, plan *models.PlatformPlan, callbackURL string) (SubscriptionInitResult, error) {
	if plan.PaystackPlanCode == nil || *plan.PaystackPlanCode == "" {
		resp, err := client.CreatePlan(ctx, map[string]any{
			"name":     plan.Name + " - FamilyFund",
			"amount":   plan.Price * 100,
			"interval": "monthly",
		})
		if err != nil {
			return SubscriptionInitResult{}, err
		}
		code, err := extractRequiredString(resp, "plan_code")
		if err != nil {
			return SubscriptionInitResult{}, err
		}
		if err := model.Update(ctx, plan, db.Values{"paystack_plan_code": code, "updated_at": date.Now(ctx).UTC()}); err != nil {
			return SubscriptionInitResult{}, err
		}
		plan.PaystackPlanCode = &code
	}

	if family.PaystackCustomerCode == nil || *family.PaystackCustomerCode == "" {
		resp, err := client.CreateCustomer(ctx, map[string]any{
			"email":      user.Email,
			"first_name": user.Name,
		})
		if err != nil {
			return SubscriptionInitResult{}, err
		}
		code, err := extractRequiredString(resp, "customer_code")
		if err != nil {
			return SubscriptionInitResult{}, err
		}
		if err := model.Update(ctx, family, db.Values{"paystack_customer_code": code, "updated_at": date.Now(ctx).UTC()}); err != nil {
			return SubscriptionInitResult{}, err
		}
		family.PaystackCustomerCode = &code
	}

	randBytes := make([]byte, 8)
	if _, err := rand.Read(randBytes); err != nil {
		return SubscriptionInitResult{}, err
	}
	reference := "SUB_" + strings.ToUpper(hex.EncodeToString(randBytes))

	meta := db.JSON[map[string]any]{V: map[string]any{
		"plan_id":   plan.ID,
		"plan_slug": plan.Slug,
	}}
	tx := models.PaystackTransaction{
		Reference: reference,
		UserID:    user.ID,
		FamilyID:  family.ID,
		Type:      enums.TransactionTypeSubscription,
		Amount:    plan.Price,
		Status:    enums.TransactionStatusPending,
		Metadata:  &meta,
	}
	if err := model.Create(ctx, &tx); err != nil {
		return SubscriptionInitResult{}, err
	}
	if _, err := audit.RecordPaystackInitiated(ctx, &tx); err != nil {
		return SubscriptionInitResult{}, err
	}

	resp, err := client.InitializeTransaction(ctx, map[string]any{
		"email":        user.Email,
		"amount":       plan.Price * 100,
		"reference":    reference,
		"plan":         *plan.PaystackPlanCode,
		"callback_url": callbackURL,
		"metadata": map[string]any{
			"family_id": family.ID,
			"plan_id":   plan.ID,
			"type":      "subscription",
		},
	})
	if err != nil {
		return SubscriptionInitResult{}, err
	}

	accessCode, err := extractRequiredString(resp, "access_code")
	if err != nil {
		return SubscriptionInitResult{}, err
	}
	authURL, err := extractRequiredString(resp, "authorization_url")
	if err != nil {
		return SubscriptionInitResult{}, err
	}

	return SubscriptionInitResult{
		AccessCode:       accessCode,
		AuthorizationURL: authURL,
		Reference:        reference,
	}, nil
}

func extractRequiredString(resp map[string]any, key string) (string, error) {
	data, ok := resp["data"].(map[string]any)
	if !ok {
		return "", fmt.Errorf("missing Paystack response data for %q", key)
	}
	val, ok := data[key].(string)
	if !ok || val == "" {
		return "", fmt.Errorf("missing Paystack field %q", key)
	}
	return val, nil
}

func generateTempPassword() (string, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "Ff!" + hex.EncodeToString(b), nil
}

func nullableNonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
