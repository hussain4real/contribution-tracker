package authflow

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/model"

	"app/models"
)

// Users excludes archived accounts from session loading, login, and password resets.
type Users struct {
	auth.ModelUsers[models.User]
}

func (Users) Find(ctx context.Context, id string) (*models.User, error) {
	user, err := model.Query[models.User]().
		WhereNull("archived_at").
		With("family_memberships.family_role", "family_memberships.branch_memberships").
		Find(ctx, id)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (Users) FindForLogin(ctx context.Context, email string) (*models.User, error) {
	user, err := model.Query[models.User]().
		WhereNull("archived_at").
		WhereEq("email", email).
		With("family_memberships.family_role", "family_memberships.branch_memberships").
		First(ctx)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (u Users) FindByEmail(ctx context.Context, email string) (*models.User, error) {
	return u.FindForLogin(ctx, email)
}
