package jobs

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/models"
	"app/paystack"
	"app/services"
)

type SyncPaystackSubaccount struct {
	FamilyID int64
}

func (j SyncPaystackSubaccount) JobOptions() queue.Options {
	return queue.Options{
		Tries:   3,
		Backoff: []time.Duration{10 * time.Second},
	}
}

func (j SyncPaystackSubaccount) Handle(ctx context.Context) error {
	family, err := model.Find[models.Family](ctx, j.FamilyID)
	if err != nil {
		return err
	}
	if family.BankCode == nil || *family.BankCode == "" || family.AccountNumber == nil || *family.AccountNumber == "" {
		slog.WarnContext(ctx, "Skipping Paystack subaccount sync because bank details are incomplete", "family_id", family.ID)
		return nil
	}

	client := services.From(ctx).Paystack
	if client == nil {
		client = paystack.NewClient()
	}
	payload := map[string]any{
		"business_name":     family.Name,
		"bank_code":         *family.BankCode,
		"account_number":    *family.AccountNumber,
		"percentage_charge": 0.0,
	}

	if family.PaystackSubaccountCode != nil && *family.PaystackSubaccountCode != "" {
		_, err = client.UpdateSubaccount(ctx, *family.PaystackSubaccountCode, payload)
		return err
	}

	resp, err := client.CreateSubaccount(ctx, payload)
	if err != nil {
		return err
	}
	data, ok := resp["data"].(map[string]any)
	if !ok {
		return errors.New("Paystack response did not include a data payload.")
	}
	code, ok := data["subaccount_code"].(string)
	if !ok || code == "" {
		return errors.New("Paystack response did not include subaccount_code.")
	}

	_, err = db.Table("families").WhereEq("id", family.ID).Update(ctx, db.Values{
		"paystack_subaccount_code": code,
		"updated_at":               date.Now(ctx).UTC(),
	})
	return err
}

func (j SyncPaystackSubaccount) Failed(ctx context.Context, err error) error {
	slog.ErrorContext(ctx, "Failed to sync Paystack subaccount", "family_id", j.FamilyID, "error", err)
	return nil
}
