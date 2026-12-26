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
	user, err := model.Query[models.User]().WhereNull("archived_at").Find(ctx, id)
	return auth.Found(&user, err)
}

func (Users) FindForLogin(ctx context.Context, email string) (*models.User, error) {
	user, err := model.Query[models.User]().WhereNull("archived_at").WhereEq("email", email).First(ctx)
	return auth.Found(&user, err)
}

func (u Users) FindByEmail(ctx context.Context, email string) (*models.User, error) {
	return u.FindForLogin(ctx, email)
}
