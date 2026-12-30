package pay

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/audit"
	"app/campaigns"
	"app/enums"
	"app/familymw"
	"app/features"
	"app/models"
	"app/paystack"
	"app/plans"
	"app/services"
)

type InitiateInput struct {
	ContributionIDs                []int64 `json:"contribution_ids"`
	CampaignObligationID           *int64  `json:"campaign_obligation_id"`
	CustomAmount                   *int64  `json:"custom_amount"`
	ExpectedContributionAmountKobo int64   `json:"expected_contribution_amount_kobo"`
	ExpectedGrossAmountKobo        int64   `json:"expected_gross_amount_kobo"`
	SaveAuthorization              bool    `json:"save_authorization"`
}

func (f *InitiateInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ExpectedContributionAmountKobo, rule.Required, rule.Min(1)),
		rule.Field(&f.ExpectedGrossAmountKobo, rule.Required, rule.Min(1)),
		rule.Field(&f.CustomAmount, rule.Min(1)),
	)
}

type CallbackQuery struct {
	Reference string `json:"reference"`
}

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil {
		return web.Abort(http.StatusForbidden)
	}

	now := date.Now(r).UTC()

	contribs, err := model.Query[models.Contribution]().
		WhereEq("family_id", family.ID).
		WhereEq("user_id", user.ID).
		With("payments").
		OrderBy("year").
		OrderBy("month").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	pendingContribs := make([]map[string]any, 0)
	for _, c := range contribs {
		bal := c.RemainingAmount()
		if bal <= 0 {
			continue
		}
		pendingContribs = append(pendingContribs, map[string]any{
			"id":              c.ID,
			"year":            c.Year,
			"month":           c.Month,
			"expected_amount": c.ExpectedAmount,
			"total_paid":      c.TotalPaid(),
			"balance":         bal,
			"status":          string(c.Status(now)),
			"period_label":    c.PeriodLabel(),
			"can_pay_online":  c.WithinOnlinePaymentWindow(now),
		})
	}

	ps := services.From(r).Paystack
	bankStatus := bankSetupStatus(family, ps.IsConfigured())
	ent, err := plans.ForFamily(r, family)
	if err != nil {
		return web.Fail(err)
	}

	pendingCampaigns := []campaigns.Installment{}
	if plans.AllowsFrom(ent, plans.Campaigns) {
		payer, err := campaigns.PayerFor(r, familymw.CurrentMembership(r))
		if err != nil {
			return web.Fail(err)
		}
		pendingCampaigns, err = payer.OpenInstallments(r)
		if err != nil {
			return web.Fail(err)
		}
	}

	autopayFlag, _ := features.IsActiveForUser(r, user, features.PaystackAutopay)
	canSaveCard := plans.AllowsFrom(ent, plans.Autopay) && autopayFlag

	monthlyAmount := int64(0)
	if m := familymw.CurrentMembership(r); m != nil {
		if err := model.LoadMissing(r, m, "family_category"); err != nil {
			return web.Fail(err)
		}
		if a := m.MonthlyAmount(); a != nil {
			monthlyAmount = *a
		}
	}

	feeCalc := paystack.NewFeeCalculator()
	return inertia.Render("Pay/Index", inertia.Props{
		"pending_contributions":        pendingContribs,
		"pending_campaign_obligations": pendingCampaigns,
		"formatted_amount":             fmt.Sprintf("%s %d.00", family.Currency, monthlyAmount),
		"has_paystack":                 bankStatus == "ready",
		"bank_setup_status":            bankStatus,
		"paystack_fee":                 feeCalc.PublicConfig(),
		"can_save_card":                canSaveCard,
	})
}

func Initiate(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil {
		return web.Abort(http.StatusForbidden)
	}

	form, err := r.Validate[InitiateInput]()
	if err != nil {
		return web.Fail(err)
	}

	if !family.HasBankDetails() {
		return web.JSON(map[string]string{
			"message": "Online payments are not set up for your family. Ask your admin to configure bank details.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}
	if !services.From(r).Paystack.IsConfigured() {
		return web.JSON(map[string]string{
			"message": "Online payments are currently unavailable.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	ent, err := plans.ForFamily(r, family)
	if err != nil {
		return web.Fail(err)
	}
	autopayFlag, _ := features.IsActiveForUser(r, user, features.PaystackAutopay)
	saveAuth := form.SaveAuthorization && plans.AllowsFrom(ent, plans.Autopay) && autopayFlag

	if form.CampaignObligationID != nil && *form.CampaignObligationID > 0 {
		if len(form.ContributionIDs) > 0 {
			return web.JSON(map[string]string{"message": "Choose either contributions or a campaign obligation."}).WithStatus(http.StatusUnprocessableEntity)
		}
		return initiateCampaign(r, user, family, ent, *form.CampaignObligationID, form, saveAuth)
	}

	if len(form.ContributionIDs) == 0 {
		return web.JSON(map[string]string{"message": "No unpaid contributions selected."}).WithStatus(http.StatusUnprocessableEntity)
	}

	ids := uniqueInt64(form.ContributionIDs)
	contribs, err := model.Query[models.Contribution]().
		WhereEq("family_id", family.ID).
		WhereEq("user_id", user.ID).
		WhereIn("id", ids).
		With("payments").
		OrderBy("year").
		OrderBy("month").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	unpaid := make([]models.Contribution, 0, len(contribs))
	for _, c := range contribs {
		if c.RemainingAmount() > 0 {
			unpaid = append(unpaid, c)
		}
	}
	if len(unpaid) == 0 {
		return web.JSON(map[string]string{"message": "No unpaid contributions selected."}).WithStatus(http.StatusUnprocessableEntity)
	}
	if len(unpaid) != len(ids) {
		return web.JSON(map[string]string{"message": "Some selected contributions are no longer available. Refresh and try again."}).WithStatus(http.StatusUnprocessableEntity)
	}

	var totalBalance int64
	now := date.Now(r).UTC()
	for _, c := range unpaid {
		if !c.WithinOnlinePaymentWindow(now) {
			return web.JSON(map[string]string{"message": "Advance payments are limited to 6 months ahead."}).WithStatus(http.StatusUnprocessableEntity)
		}
		totalBalance += c.RemainingAmount()
	}

	minPartial := min(int64(100), totalBalance)
	chargeAmount := totalBalance
	if form.CustomAmount != nil {
		if *form.CustomAmount < minPartial || *form.CustomAmount > totalBalance {
			return web.JSON(map[string]string{
				"message": fmt.Sprintf("Partial payment amount must be between %d and %d.", minPartial, totalBalance),
			}).WithStatus(http.StatusUnprocessableEntity)
		}
		chargeAmount = *form.CustomAmount
	}

	feeEstimate := paystack.NewFeeCalculator().EstimateForContributionAmount(chargeAmount)
	if form.ExpectedContributionAmountKobo != feeEstimate.ContributionAmountKobo ||
		form.ExpectedGrossAmountKobo != feeEstimate.GrossAmountKobo {
		return web.JSON(map[string]string{
			"message": "Your payment amount has changed. Refresh and review it before trying again.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	oldest := unpaid[0]
	selectedIDs := make([]int64, len(unpaid))
	for i, c := range unpaid {
		selectedIDs[i] = c.ID
	}

	return initializeCheckout(r, user, family, enums.TransactionTypeContribution, chargeAmount, feeEstimate, map[string]any{
		"contribution_ids":   selectedIDs,
		"target_year":        oldest.Year,
		"target_month":       oldest.Month,
		"is_partial":         chargeAmount < totalBalance,
		"save_authorization": saveAuth,
	}, map[string]any{
		"contribution_ids": selectedIDs,
	})
}

func initiateCampaign(r *web.Request, user *models.User, family *models.Family, ent plans.Entitlements, obligationID int64, form InitiateInput, saveAuth bool) *web.Response {
	if !plans.AllowsFrom(ent, plans.Campaigns) {
		return web.JSON(map[string]string{"message": "Campaigns are not enabled for your family plan."}).WithStatus(http.StatusForbidden)
	}
	membership := familymw.CurrentMembership(r)
	if membership == nil {
		return web.JSON(map[string]string{"message": "Active family membership is required."}).WithStatus(http.StatusForbidden)
	}

	payer, err := campaigns.PayerFor(r, membership)
	if err != nil {
		return web.Fail(err)
	}
	ob, err := payer.Installment(r, obligationID)
	if err != nil {
		return web.Fail(err)
	}
	if ob == nil {
		return web.JSON(map[string]string{"message": "You can only pay your own or your household’s active campaign installments."}).WithStatus(http.StatusForbidden)
	}

	remaining := ob.RemainingAmount
	if remaining <= 0 {
		return web.JSON(map[string]string{"message": "This campaign obligation is already settled."}).WithStatus(http.StatusUnprocessableEntity)
	}

	minPartial := min(int64(100), remaining)
	chargeAmount := remaining
	if form.CustomAmount != nil {
		if *form.CustomAmount < minPartial || *form.CustomAmount > remaining {
			return web.JSON(map[string]string{
				"message": fmt.Sprintf("Campaign payment amount must be between %d and %d.", minPartial, remaining),
			}).WithStatus(http.StatusUnprocessableEntity)
		}
		chargeAmount = *form.CustomAmount
	}

	feeEstimate := paystack.NewFeeCalculator().EstimateForContributionAmount(chargeAmount)
	if form.ExpectedContributionAmountKobo != feeEstimate.ContributionAmountKobo ||
		form.ExpectedGrossAmountKobo != feeEstimate.GrossAmountKobo {
		return web.JSON(map[string]string{
			"message": "Your payment amount has changed. Refresh and review it before trying again.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	return initializeCheckout(r, user, family, enums.TransactionTypeCampaign, chargeAmount, feeEstimate, map[string]any{
		"campaign_obligation_id": ob.ID,
		"campaign_id":            ob.CampaignID,
		"campaign_name":          ob.CampaignName,
		"save_authorization":     saveAuth,
	}, map[string]any{
		"campaign_obligation_id": ob.ID,
		"campaign_id":            ob.CampaignID,
	})
}

func initializeCheckout(
	r *web.Request,
	user *models.User,
	family *models.Family,
	txType enums.TransactionType,
	chargeAmount int64,
	feeEstimate paystack.FeeEstimate,
	txMeta map[string]any,
	providerMeta map[string]any,
) *web.Response {
	randBytes := make([]byte, 8)
	_, _ = rand.Read(randBytes)
	reference := "TXN_" + strings.ToUpper(hex.EncodeToString(randBytes))

	meta := map[string]any{
		"contribution_amount_kobo": feeEstimate.ContributionAmountKobo,
		"gross_amount_kobo":        feeEstimate.GrossAmountKobo,
		"estimated_fee_kobo":       feeEstimate.EstimatedFeeKobo,
		"fee_policy":               feeEstimate.FeePolicy,
	}
	for k, v := range txMeta {
		meta[k] = v
	}

	tx := models.PaystackTransaction{
		Reference:         reference,
		UserID:            user.ID,
		FamilyID:          family.ID,
		Type:              txType,
		Amount:            chargeAmount,
		GrossAmountKobo:   &feeEstimate.GrossAmountKobo,
		EstimatedFeeKobo:  &feeEstimate.EstimatedFeeKobo,
		SettledAmountKobo: &feeEstimate.SettledAmountKobo,
		FeePolicy:         feeEstimate.FeePolicy,
		Status:            enums.TransactionStatusInitiated,
		Metadata:          &db.JSON[map[string]any]{V: meta},
	}
	if err := model.Create(r, &tx); err != nil {
		return web.Fail(err)
	}
	_, _ = audit.RecordPaystackInitiated(r, &tx)

	pMeta := map[string]any{
		"member_id":                user.ID,
		"family_id":                family.ID,
		"contribution_amount_kobo": feeEstimate.ContributionAmountKobo,
		"gross_amount_kobo":        feeEstimate.GrossAmountKobo,
		"estimated_fee_kobo":       feeEstimate.EstimatedFeeKobo,
		"fee_policy":               feeEstimate.FeePolicy,
		"custom_fields": []map[string]string{
			{"display_name": "Member", "variable_name": "member_name", "value": user.Name},
			{"display_name": "Family", "variable_name": "family_name", "value": family.Name},
		},
	}
	for k, v := range providerMeta {
		pMeta[k] = v
	}

	callbackURL := r.Root() + fmt.Sprintf("/f/%s/pay/callback", family.Slug)
	payload := map[string]any{
		"email":        user.Email,
		"amount":       feeEstimate.GrossAmountKobo,
		"reference":    reference,
		"callback_url": callbackURL,
		"metadata":     pMeta,
	}
	if family.PaystackSubaccountCode != nil && *family.PaystackSubaccountCode != "" {
		payload["subaccount"] = *family.PaystackSubaccountCode
		payload["bearer"] = "subaccount"
	}

	resp, err := services.From(r).Paystack.InitializeTransaction(r, payload)
	if err != nil {
		now := date.Now(r).UTC()
		_ = model.Update(r, &tx, db.Values{
			"status":         enums.TransactionStatusFailed,
			"failed_at":      now,
			"failure_reason": "Paystack initialization failed.",
			"updated_at":     now,
		})
		return web.JSON(map[string]string{"message": "Failed to initialize payment. Please try again."}).WithStatus(http.StatusInternalServerError)
	}

	data, _ := resp["data"].(map[string]any)
	accessCode, _ := data["access_code"].(string)
	authURL, _ := data["authorization_url"].(string)
	if accessCode == "" || authURL == "" {
		return web.JSON(map[string]string{"message": "Failed to initialize payment. Please try again."}).WithStatus(http.StatusInternalServerError)
	}

	return web.JSON(map[string]any{
		"access_code":              accessCode,
		"authorization_url":        authURL,
		"reference":                reference,
		"contribution_amount_kobo": feeEstimate.ContributionAmountKobo,
		"gross_amount_kobo":        feeEstimate.GrossAmountKobo,
		"estimated_fee_kobo":       feeEstimate.EstimatedFeeKobo,
	})
}

func Callback(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil {
		return web.Abort(http.StatusForbidden)
	}

	q, _ := r.Query[CallbackQuery]()
	reference := strings.TrimSpace(q.Reference)
	if reference == "" {
		return paymentResult(r, family, "error", "Invalid payment reference.")
	}

	tx, err := model.Query[models.PaystackTransaction]().
		WhereEq("reference", reference).
		WhereEq("user_id", user.ID).
		WhereEq("family_id", family.ID).
		WhereIn("type", []string{string(enums.TransactionTypeContribution), string(enums.TransactionTypeCampaign)}).
		First(r)
	if err != nil {
		return paymentResult(r, family, "error", "Transaction not found.")
	}

	if tx.Status == enums.TransactionStatusReversed {
		return paymentResult(r, family, "error", "This payment was reversed and no longer counts toward your contributions. Contact your family admin if you need help.")
	}
	if tx.IsSuccessful() {
		if tx.PaymentBatchID != nil && tx.AllocatedAt != nil {
			return paymentResult(r, family, "success", "Payment already confirmed.")
		}
		return paymentResult(r, family, "error", "Payment may have been successful, but we could not confirm it was recorded. Check your payment history or contact your family admin before trying again.")
	}

	resp, err := services.From(r).Paystack.VerifyTransaction(r, reference)
	if err != nil {
		return paymentResult(r, family, "error", "Could not confirm your payment. Check your payment history or contact your family admin before trying again.")
	}
	data, _ := resp["data"].(map[string]any)
	status, _ := data["status"].(string)

	settlement := paystack.NewContributionSettlementService(nil)
	if status != "success" {
		if status == "failed" && data["reference"] == reference {
			cur, err := settlement.RecordProviderFailure(r, reference)
			if err == nil {
				if cur.Status == enums.TransactionStatusAllocated && cur.PaymentBatchID != nil && cur.AllocatedAt != nil {
					return paymentResult(r, family, "success", "Payment already confirmed.")
				}
				if cur.Status == enums.TransactionStatusReversed {
					return paymentResult(r, family, "error", "This payment was reversed and no longer counts toward your contributions. Contact your family admin if you need help.")
				}
				if cur.Status == enums.TransactionStatusFailed {
					return paymentResult(r, family, "error", "Payment was not successful. Please try again.")
				}
			}
		}
		return paymentResult(r, family, "error", "Could not confirm your payment. Check your payment history or contact your family admin before trying again.")
	}

	settled, err := settlement.Settle(r, reference, data)
	if err != nil {
		return paymentResult(r, family, "error", "Could not confirm your payment. Check your payment history or contact your family admin before trying again.")
	}
	if settled.IsSuccessful() && settled.PaymentBatchID != nil && settled.AllocatedAt != nil {
		return paymentResult(r, family, "success", "Payment successful! Your contributions have been updated.")
	}

	return paymentResult(r, family, "error", "Payment was verified but not recorded. Contact your family admin before trying again.")
}

func paymentResult(r *web.Request, family *models.Family, kind, message string) *web.Response {
	inertia.Flash(r, "payment_result", map[string]string{"kind": kind, "message": message})
	return web.Redirect(fmt.Sprintf("/f/%s/contributions/my", family.Slug))
}

func bankSetupStatus(family *models.Family, paystackConfigured bool) string {
	if !family.HasBankDetails() {
		if (family.BankName != nil && *family.BankName != "") ||
			(family.AccountName != nil && *family.AccountName != "") ||
			(family.AccountNumber != nil && *family.AccountNumber != "") {
			return "incomplete_bank_details"
		}
		return "missing_bank_details"
	}
	if !paystackConfigured {
		return "missing_paystack_key"
	}
	return "ready"
}

func uniqueInt64(items []int64) []int64 {
	out := make([]int64, 0, len(items))
	for _, id := range items {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}
