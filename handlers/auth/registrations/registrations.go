package registrations

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authflow"
	"app/enums"
	"app/familymw"
	"app/models"
	"app/plans"
)

type StoreInput struct {
	Name            string `json:"name"`
	Email           string `json:"email" transform:"lowercase"`
	Password        string `json:"password"`
	FamilyName      string `json:"family_name"`
	InvitationToken string `json:"invitation_token"`
}

func (f *StoreInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255), model.Unique[models.User]()),
		rule.Field(&f.Password, rule.Required, rule.Min(8), hash.Password, rule.Confirmed),
		rule.Field(&f.FamilyName, rule.When(strings.TrimSpace(f.InvitationToken) == "", rule.Required), rule.Max(255)),
		rule.Field(&f.InvitationToken, rule.Max(128)),
	)
}

func Create(r *web.Request) *web.Response {
	if !authflow.AllowRegistration() {
		return web.Abort(http.StatusNotFound)
	}

	return inertia.Render("auth/Register")
}

func Store(r *web.Request) *web.Response {
	if !authflow.AllowRegistration() {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[StoreInput]()
	if err != nil {
		return web.Fail(err)
	}

	hashed, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}

	user, err := db.TransactionValue(r, func(ctx context.Context) (models.User, error) {
		if strings.TrimSpace(form.InvitationToken) != "" {
			return createUserViaInvitation(ctx, form, hashed)
		}
		return createUserWithNewFamily(ctx, form, hashed)
	})
	if err != nil {
		return web.Fail(err)
	}

	if err := event.Dispatch(r, auth.Registered[models.User]{User: user}); err != nil {
		return web.Fail(err)
	}

	if err := auth.Login(r, &user, false); err != nil {
		return web.Fail(err)
	}

	if err := auth.SendVerificationLink(r, &user); err != nil {
		r.Report(err)
	}

	if strings.TrimSpace(form.InvitationToken) != "" {
		if r.HasSession() {
			r.Session().Forget("url.intended")
		}
	} else if r.Header.Get("X-Inertia") != "" {
		// Discard the public document and its analytics before entering the account.
		return inertia.Location("/register/complete")
	}

	return authflow.RedirectHome(r, &user)
}

func Show(r *web.Request) *web.Response {
	return authflow.RedirectHome(r, models.CurrentUser(r))
}

func createUserWithNewFamily(ctx context.Context, form StoreInput, hashedPassword string) (models.User, error) {
	trial := plans.NewTrial(ctx)
	familyName := strings.TrimSpace(form.FamilyName)
	if familyName == "" {
		familyName = "Family"
	}

	suffix, err := randomSuffix(5)
	if err != nil {
		return models.User{}, err
	}
	slugBase := str.Slug(familyName)
	if slugBase == "" {
		slugBase = "family"
	}

	family := models.Family{
		Name:                      familyName,
		Slug:                      slugBase + "-" + suffix,
		Currency:                  "NGN",
		DueDay:                    28,
		SubscriptionStatus:        "free",
		MemberFinancialVisibility: "summary",
		TrialStartedAt:            &trial.TrialStartedAt,
		TrialEndsAt:               &trial.TrialEndsAt,
	}
	if err := model.Create(ctx, &family); err != nil {
		return models.User{}, err
	}

	defaultCategories := []struct {
		name      string
		slug      string
		amount    int64
		sortOrder int64
	}{
		{name: "Employed", slug: "employed", amount: 4000, sortOrder: 0},
		{name: "Unemployed", slug: "unemployed", amount: 2000, sortOrder: 1},
		{name: "Student", slug: "student", amount: 1000, sortOrder: 2},
	}
	for _, cat := range defaultCategories {
		record := models.FamilyCategory{
			FamilyID:      family.ID,
			Name:          cat.name,
			Slug:          cat.slug,
			MonthlyAmount: cat.amount,
			SortOrder:     cat.sortOrder,
		}
		if err := model.Create(ctx, &record); err != nil {
			return models.User{}, err
		}
	}

	user := models.User{
		Name:            strings.TrimSpace(form.Name),
		Email:           form.Email,
		Password:        hashedPassword,
		Role:            enums.RoleAdmin,
		FamilyID:        &family.ID,
		CurrentFamilyID: &family.ID,
	}
	if err := model.Create(ctx, &user); err != nil {
		return models.User{}, err
	}

	membership := models.FamilyMembership{
		FamilyID: family.ID,
		UserID:   user.ID,
		Role:     enums.RoleAdmin,
	}
	if err := model.Create(ctx, &membership); err != nil {
		return models.User{}, err
	}

	if err := model.Update(ctx, &family, db.Values{"created_by": user.ID}); err != nil {
		return models.User{}, err
	}

	return user, nil
}

func createUserViaInvitation(ctx context.Context, form StoreInput, hashedPassword string) (models.User, error) {
	now := date.Now(ctx).UTC()
	token := strings.TrimSpace(form.InvitationToken)

	initialInv, err := model.Query[models.FamilyInvitation]().
		WhereEq("token", token).
		WhereNull("accepted_at").
		WhereGt("expires_at", now).
		First(ctx)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return models.User{}, inputError("invitation_token", "This invitation link is invalid or has expired.")
	}
	if err != nil {
		return models.User{}, err
	}

	family, err := model.Query[models.Family]().
		WhereEq("id", initialInv.FamilyID).
		LockForUpdate().
		First(ctx)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return models.User{}, &web.Error{Status: http.StatusForbidden, Message: "This family is unavailable."}
	}
	if err != nil {
		return models.User{}, err
	}
	if family.IsArchived() || family.IsSuspended() {
		return models.User{}, &web.Error{Status: http.StatusForbidden, Message: "This family is unavailable."}
	}

	invitation, err := model.Query[models.FamilyInvitation]().
		WhereEq("id", initialInv.ID).
		WhereNull("accepted_at").
		WhereGt("expires_at", now).
		LockForUpdate().
		First(ctx)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return models.User{}, inputError("invitation_token", "This invitation link is invalid or has expired.")
	}
	if err != nil {
		return models.User{}, err
	}

	access, err := familymw.ResolveFamilyAccess(ctx, &family)
	if err != nil {
		return models.User{}, err
	}
	if access.MaxMembers != nil {
		count, err := model.Query[models.FamilyMembership]().
			WhereEq("family_id", family.ID).
			WhereNull("archived_at").
			Count(ctx)
		if err != nil {
			return models.User{}, err
		}
		if int64(count) >= *access.MaxMembers {
			return models.User{}, inputError("invitation", fmt.Sprintf("This family has reached its limit of %d active members.", *access.MaxMembers))
		}
	}

	if invitation.Email != nil && !strings.EqualFold(*invitation.Email, form.Email) {
		return models.User{}, inputError("email", "Use the email address that received this invitation.")
	}

	user := models.User{
		Name:             strings.TrimSpace(form.Name),
		Email:            form.Email,
		Password:         hashedPassword,
		Role:             invitation.Role,
		FamilyID:         &invitation.FamilyID,
		CurrentFamilyID:  &invitation.FamilyID,
		FamilyCategoryID: invitation.FamilyCategoryID,
		WhatsappPhone:    invitation.WhatsappPhone,
	}
	if err := model.Create(ctx, &user); err != nil {
		return models.User{}, err
	}

	membership := models.FamilyMembership{
		FamilyID:         family.ID,
		UserID:           user.ID,
		Role:             invitation.Role,
		FamilyCategoryID: invitation.FamilyCategoryID,
	}
	if err := model.Create(ctx, &membership); err != nil {
		return models.User{}, err
	}

	if err := model.Update(ctx, &invitation, db.Values{"accepted_at": now}); err != nil {
		return models.User{}, err
	}

	return user, nil
}

func inputError(field, message string) *web.InputError {
	var errs validation.Errors
	errs.Add(field, message)
	return &web.InputError{Fields: errs}
}

func randomSuffix(n int) (string, error) {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	max := big.NewInt(int64(len(alphabet)))
	var b strings.Builder
	b.Grow(n)
	for range n {
		idx, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b.WriteByte(alphabet[idx.Int64()])
	}
	return b.String(), nil
}
