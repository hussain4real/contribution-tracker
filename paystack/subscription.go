package paystack

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
)

// SettleSubscription accepts the same verified charge from the browser callback or the webhook.
func SettleSubscription(ctx context.Context, tx *models.PaystackTransaction, data map[string]any) error {
	if tx.Type != enums.TransactionTypeSubscription || data["reference"] != tx.Reference || data["status"] != "success" {
		return errors.New("subscription charge does not match the transaction")
	}
	amount, err := requiredInt64(data["amount"])
	if err != nil || amount <= 0 || data["currency"] != "NGN" {
		return errors.New("verified amount does not match the subscription charge")
	}
	if raw, ok := data["amount"].(float64); ok && raw != float64(amount) {
		return errors.New("subscription charge must be a whole number of kobo")
	}
	paidAt, _ := data["paid_at"].(string)
	paid, err := time.Parse(time.RFC3339, paidAt)
	if err != nil {
		return errors.New("subscription charge is missing its payment date")
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := model.Query[models.PaystackTransaction]().
			WhereEq("id", tx.ID).
			WhereEq("family_id", tx.FamilyID).
			WhereEq("reference", tx.Reference).
			WhereEq("type", enums.TransactionTypeSubscription).
			LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if locked.IsSuccessful() {
			return nil
		}
		if locked.Status != enums.TransactionStatusPending {
			return errors.New("subscription transaction is no longer pending")
		}
		if amount != locked.ExpectedGrossAmountKobo() {
			return errors.New("verified amount does not match the subscription charge")
		}
		if locked.Metadata == nil {
			return errors.New("subscription transaction is missing its plan")
		}
		planID, ok := optionalInt64Ptr(locked.Metadata.V["plan_id"])
		if !ok || planID <= 0 {
			return errors.New("subscription transaction has an invalid plan")
		}
		family, err := model.Query[models.Family]().WhereEq("id", locked.FamilyID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		now := date.Now(ctx).UTC()
		if err := model.Update(ctx, &locked, db.Values{
			"status":            enums.TransactionStatusSuccess,
			"paystack_response": db.JSON[map[string]any]{V: data},
			"verified_at":       now,
			"updated_at":        now,
		}); err != nil {
			return err
		}
		return model.Update(ctx, &family, db.Values{
			"platform_plan_id":    planID,
			"subscription_status": "active",
			"current_period_end":  paid.UTC().AddDate(0, 1, 0),
			"updated_at":          now,
		})
	})
}
