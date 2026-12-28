package paystack

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
)

type WebhookProcessor struct {
	settlement *ContributionSettlementService
}

func NewWebhookProcessor(settlement *ContributionSettlementService) *WebhookProcessor {
	if settlement == nil {
		settlement = NewContributionSettlementService(nil)
	}

	return &WebhookProcessor{settlement: settlement}
}

func (p *WebhookProcessor) Process(ctx context.Context, payload map[string]any) error {
	event, okEvent := payload["event"].(string)
	data, okData := payload["data"].(map[string]any)
	if !okEvent || !okData {
		slog.WarnContext(ctx, "Paystack webhook job received an invalid payload.")
		return nil
	}

	switch event {
	case "charge.success":
		return p.processSuccessfulCharge(ctx, data)
	case "charge.failed":
		return p.processFailedCharge(ctx, data)
	case "subscription.create":
		return p.processSubscriptionCreated(ctx, data)
	case "subscription.not_renew":
		return p.processSubscriptionNotRenewing(ctx, data)
	case "invoice.payment_failed":
		return p.processSubscriptionPaymentFailure(ctx, data)
	default:
		return nil
	}
}

func (p *WebhookProcessor) processSuccessfulCharge(ctx context.Context, data map[string]any) error {
	reference, _ := data["reference"].(string)
	if reference == "" {
		return nil
	}

	tx, err := model.Query[models.PaystackTransaction]().WhereEq("reference", reference).First(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		slog.InfoContext(ctx, "Paystack webhook ignored an unknown transaction reference.", "reference", reference)
		return nil
	}
	if err != nil {
		return err
	}
	if tx.Type == enums.TransactionTypeSubscription {
		return SettleSubscription(ctx, &tx, data)
	}

	_, err = p.settlement.Settle(ctx, reference, data)
	return err
}

func (p *WebhookProcessor) processFailedCharge(ctx context.Context, data map[string]any) error {
	reference, _ := data["reference"].(string)
	if reference == "" {
		return nil
	}

	tx, err := model.Query[models.PaystackTransaction]().WhereEq("reference", reference).First(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if tx.Type == enums.TransactionTypeSubscription {
		now := date.Now(ctx).UTC()
		_, err := model.Query[models.PaystackTransaction]().
			WhereEq("id", tx.ID).
			WhereEq("status", enums.TransactionStatusPending).
			Update(ctx, db.Values{
				"status":     enums.TransactionStatusFailed,
				"failed_at":  now,
				"updated_at": now,
			})
		return err
	}

	_, err = p.settlement.RecordProviderFailure(ctx, reference)
	return err
}

func (p *WebhookProcessor) processSubscriptionCreated(ctx context.Context, data map[string]any) error {
	subscriptionCode, okSub := data["subscription_code"].(string)
	customer, okCust := data["customer"].(map[string]any)
	if !okSub || !okCust {
		return nil
	}
	customerCode, okCode := customer["customer_code"].(string)
	if !okCode || customerCode == "" {
		return nil
	}

	updates := db.Values{
		"paystack_subscription_code": subscriptionCode,
		"subscription_status":        "active",
		"updated_at":                 date.Now(ctx).UTC(),
	}
	if token, ok := data["email_token"].(string); ok {
		updates["paystack_subscription_email_token"] = token
	}
	if nextDate, ok := data["next_payment_date"].(string); ok && nextDate != "" {
		updates["current_period_end"] = nextDate
	}

	_, err := db.Table("families").WhereEq("paystack_customer_code", customerCode).Update(ctx, updates)
	return err
}

func (p *WebhookProcessor) processSubscriptionNotRenewing(ctx context.Context, data map[string]any) error {
	subscriptionCode, ok := data["subscription_code"].(string)
	if !ok || subscriptionCode == "" {
		return nil
	}

	_, err := db.Table("families").
		WhereEq("paystack_subscription_code", subscriptionCode).
		Update(ctx, db.Values{
			"subscription_status": "cancelled",
			"updated_at":          date.Now(ctx).UTC(),
		})
	return err
}

func (p *WebhookProcessor) processSubscriptionPaymentFailure(ctx context.Context, data map[string]any) error {
	subscription, ok := data["subscription"].(map[string]any)
	if !ok {
		return nil
	}
	subscriptionCode, ok := subscription["subscription_code"].(string)
	if !ok || subscriptionCode == "" {
		return nil
	}

	_, err := db.Table("families").
		WhereEq("paystack_subscription_code", subscriptionCode).
		Update(ctx, db.Values{
			"subscription_status": "past_due",
			"updated_at":          date.Now(ctx).UTC(),
		})
	return err
}
