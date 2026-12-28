package verification

import (
	"database/sql"
	"errors"
	"strings"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/enums"
	"app/handlers/subscription"
	"app/models"
	"app/paystack"
	"app/services"
)

type CallbackQuery struct {
	Reference string `json:"reference"`
}

func Show(r *web.Request) *web.Response {
	family := subscription.CurrentFamily(r)
	if family == nil {
		return subscription.RedirectIndex(r, "").With("error", "Payment reference not found.")
	}
	back := subscription.RedirectIndex(r, family.Slug)
	query, err := r.Query[CallbackQuery]()
	if err != nil {
		return web.Fail(err)
	}
	reference := strings.TrimSpace(query.Reference)
	if reference == "" {
		return back.With("error", "No payment reference received.")
	}
	tx, err := model.Query[models.PaystackTransaction]().
		WhereEq("reference", reference).
		WhereEq("family_id", family.ID).
		WhereEq("type", enums.TransactionTypeSubscription).
		First(r)
	if errors.Is(err, sql.ErrNoRows) {
		return back.With("error", "Payment reference not found.")
	}
	if err != nil {
		return web.Fail(err)
	}
	if tx.IsSuccessful() {
		return back.With("success", "Subscription is already active.")
	}
	verification, err := services.From(r).Paystack.VerifyTransaction(r, reference)
	if err != nil {
		r.Report(err)
		return back.With("error", "Could not verify payment. Please contact support if you were charged.")
	}
	data, _ := verification["data"].(map[string]any)
	if data["status"] != "success" {
		return back.With("error", "Payment was not successful. Please try again.")
	}
	if err := paystack.SettleSubscription(r, &tx, data); err != nil {
		r.Report(err)
		return back.With("error", "Could not verify payment. Please contact support if you were charged.")
	}
	return back.With("success", "Subscription activated successfully!")
}
