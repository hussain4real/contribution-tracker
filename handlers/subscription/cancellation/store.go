package cancellation

import (
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/handlers/subscription"
	"app/models"
	"app/services"
)

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil || !user.IsAdmin() {
		return web.Abort(http.StatusForbidden)
	}

	family := subscription.CurrentFamily(r)
	if family == nil || family.PaystackSubscriptionCode == nil || *family.PaystackSubscriptionCode == "" ||
		family.PaystackSubscriptionEmailToken == nil || *family.PaystackSubscriptionEmailToken == "" {
		slug := ""
		if family != nil {
			slug = family.Slug
		}
		return subscription.RedirectIndex(r, slug).With("error", "No active subscription to cancel.")
	}

	if _, err := services.From(r).Paystack.DisableSubscription(r, map[string]any{
		"code":  *family.PaystackSubscriptionCode,
		"token": *family.PaystackSubscriptionEmailToken,
	}); err != nil {
		r.Report(err)
		return subscription.RedirectIndex(r, family.Slug).With("error", "Failed to cancel subscription. Please try again.")
	}

	if err := model.Update(r, family, db.Values{
		"subscription_status": "cancelled",
		"updated_at":          date.Now(r),
	}); err != nil {
		return web.Fail(err)
	}

	return subscription.RedirectIndex(r, family.Slug).With("success", "Subscription cancelled. You will retain access until the end of the current billing period.")
}
