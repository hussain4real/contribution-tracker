package authflow

import (
	"context"
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

// ResolveUserActiveFamily returns the user's current active (non-archived) family and membership.
func ResolveUserActiveFamily(ctx context.Context, user *models.User) (*models.Family, *models.FamilyMembership, error) {
	if user == nil {
		return nil, nil, nil
	}

	if familyID, ok := user.CurrentFamilyIDOrDefault(); ok {
		family, membership, err := activeFamilyWithMembership(ctx, user.ID, familyID)
		if err != nil {
			return nil, nil, err
		}
		if family != nil {
			return family, membership, nil
		}
	}

	memberships, err := model.Query[models.FamilyMembership]().
		WhereEq("user_id", user.ID).
		WhereNull("archived_at").
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, nil, err
	}

	for i := range memberships {
		m := &memberships[i]
		family, err := model.Query[models.Family]().
			WhereEq("id", m.FamilyID).
			WhereNull("archived_at").
			First(ctx)
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		return &family, m, nil
	}

	return nil, nil, nil
}

// HomeURL resolves /{slug}/dashboard for the user's active family, falling back to "/".
func HomeURL(ctx context.Context, user *models.User) (string, error) {
	family, _, err := ResolveUserActiveFamily(ctx, user)
	if err != nil {
		return "", err
	}
	if family == nil || family.Slug == "" {
		return "/", nil
	}

	return "/f/" + family.Slug + "/dashboard", nil
}

// RedirectHome redirects to the intended URL or the user's active family dashboard (or "/").
func RedirectHome(r *web.Request, user *models.User) *web.Response {
	target, err := HomeURL(r, user)
	if err != nil {
		return web.Fail(err)
	}

	return auth.RedirectIntended(target)
}

func activeFamilyWithMembership(ctx context.Context, userID, familyID int64) (*models.Family, *models.FamilyMembership, error) {
	membership, err := model.Query[models.FamilyMembership]().
		WhereEq("user_id", userID).
		WhereEq("family_id", familyID).
		WhereNull("archived_at").
		First(ctx)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}

	family, err := model.Query[models.Family]().
		WhereEq("id", familyID).
		WhereNull("archived_at").
		First(ctx)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}

	return &family, &membership, nil
}
