package reviews

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/familymw"
	"app/finance"
	"app/handlers/payments"
	"app/models"
	"app/policies"
)

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil {
		return web.Abort(http.StatusForbidden)
	}
	if err := auth.Authorize(r, policies.CreatePayment()); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[payments.PaymentInput]()
	if err != nil {
		return web.Fail(err)
	}
	if form.IdempotencyKey == nil || strings.TrimSpace(*form.IdempotencyKey) == "" {
		return web.Invalid("idempotency_key", "A payment request key is required.")
	}

	member, membership, err := form.PayingMember(r, family)
	if err != nil {
		return web.Invalid("member_id", err.Error())
	}
	if err := finance.EnsureBranchAccessible(r, user, family, membership.PrimaryBranchID, false); err != nil {
		return web.Abort(http.StatusForbidden)
	}

	if err := checkAdvanceCap(date.Now(r).UTC(), form.TargetYear, form.TargetMonth); err != nil {
		return web.Invalid("target_month", err.Error())
	}

	preview, err := finance.PreviewPaymentAllocation(r, &member, family, membership, form.Amount, form.TargetYear, form.TargetMonth)
	if err != nil {
		return web.Invalid("amount", err.Error())
	}

	duplicate := false
	if form.Reference != nil && strings.TrimSpace(*form.Reference) != "" {
		duplicate, _ = model.Query[models.PaymentBatch]().
			WhereEq("family_id", family.ID).
			WhereEq("reference", strings.TrimSpace(*form.Reference)).
			Exists(r)
	}

	token, err := form.IssueReviewToken(r, family.ID, user.ID, preview.Allocations)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{
		"allocations":        preview.Allocations,
		"outstanding":        preview.Outstanding,
		"advance":            preview.Advance,
		"possible_duplicate": duplicate,
		"token":              token,
	})
}

func checkAdvanceCap(now time.Time, targetYear, targetMonth *int64) error {
	if targetYear == nil || targetMonth == nil {
		return nil
	}
	maxDate := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 6, 0)
	if (*targetYear)*100+*targetMonth > int64(maxDate.Year()*100+int(maxDate.Month())) {
		return fmt.Errorf("Advance payments are limited to 6 months ahead.")
	}
	return nil
}
