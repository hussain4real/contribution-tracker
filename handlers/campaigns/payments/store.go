package payments

import (
	"strings"
	"uuid"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/campaigns"
	"app/enums"
	"app/models"
	"app/policies"
)

type StoreInput struct {
	Amount         int64   `json:"amount"`
	PaidAt         string  `json:"paid_at"`
	Method         string  `json:"method"`
	Reference      *string `json:"reference"`
	Notes          *string `json:"notes"`
	IdempotencyKey *string `json:"idempotency_key"`
}

func (f *StoreInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Amount, rule.Required, rule.Min(1), rule.Max(999_999_999)),
		rule.Field(&f.PaidAt, rule.Required, rule.Date),
		rule.Field(&f.Method, rule.Required),
		rule.Field(&f.Reference, rule.Max(255)),
		rule.Field(&f.Notes, rule.Max(1000)),
	)
}

func Store(r *web.Request) *web.Response {
	ob, err := model.FromRoute[models.CampaignObligation](r, "campaign_obligation")
	if err != nil {
		return web.Fail(err)
	}
	campaign, err := model.Query[models.Campaign]().WhereEq("id", ob.CampaignID).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.RecordCampaignPayment(&campaign)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[StoreInput]()
	if err != nil {
		return web.Fail(err)
	}
	method := enums.PaymentMethod(form.Method)
	if !method.Valid() {
		return web.Invalid("method", "Select a valid payment method.")
	}
	paidAt, err := date.Parse(form.PaidAt)
	if err != nil {
		return web.Invalid("paid_at", "Enter a valid payment date.")
	}

	var idemKey *uuid.UUID
	if form.IdempotencyKey != nil && strings.TrimSpace(*form.IdempotencyKey) != "" {
		parsed, err := uuid.Parse(strings.TrimSpace(*form.IdempotencyKey))
		if err != nil {
			return web.Invalid("idempotency_key", "Enter a valid idempotency key.")
		}
		idemKey = &parsed
	}

	if _, err := campaigns.RecordPayment(r, campaigns.RecordPaymentInput{
		Obligation:     &ob,
		Amount:         form.Amount,
		PaidAt:         paidAt,
		RecordedBy:     models.CurrentUser(r),
		Method:         method,
		Source:         enums.PaymentSourceManual,
		Reference:      form.Reference,
		Notes:          form.Notes,
		IdempotencyKey: idemKey,
	}); err != nil {
		return web.Invalid("amount", err.Error())
	}

	return web.Back().With("success", "Campaign payment recorded and receipt issued.")
}
