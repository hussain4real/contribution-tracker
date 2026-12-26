package policies

import (
	"context"

	"go.laravel.com/auth"

	"app/models"
)

// ReconciliationPolicy mirrors App\Policies\ReconciliationPolicy.
func ManageReconciliation() auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		ok, err := CanReconcileFamilyFunds(ctx, user, nil)
		return allowOrErr(ok, err)
	}
}

func ReopenReconciliation() auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		ok, err := CanReopenReconciliation(ctx, user, nil)
		return allowOrErr(ok, err)
	}
}
