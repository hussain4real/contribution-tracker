package autopay

import (
	"context"
	"net/http"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/audit"
	"app/enums"
	"app/familymw"
	"app/models"
	"app/paystack"
	"app/policies"
)

type EnrollInput struct {
	PaystackAuthorizationID int64  `json:"paystack_authorization_id"`
	AmountPolicy            string `json:"amount_policy"`
	FixedAmount             *int64 `json:"fixed_amount"`
	MaxChargeAmount         int64  `json:"max_charge_amount"`
	ChargeDayOfMonth        int    `json:"charge_day_of_month"`
	ConsentAccepted         bool   `json:"consent_accepted"`
}

func (f *EnrollInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.PaystackAuthorizationID, rule.Required, rule.Min(1)),
		rule.Field(&f.AmountPolicy, rule.Required, rule.In(
			string(enums.AutopayAmountPolicyMonthlyDue),
			string(enums.AutopayAmountPolicyFixedAmount),
			string(enums.AutopayAmountPolicyOutstandingUpToMax),
		)),
		rule.Field(&f.FixedAmount, rule.Min(100)),
		rule.Field(&f.MaxChargeAmount, rule.Required, rule.Min(100)),
		rule.Field(&f.ChargeDayOfMonth, rule.Required, rule.Min(1), rule.Max(28)),
		rule.Field(&f.ConsentAccepted, rule.Accepted),
	)
}

func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	membership := familymw.CurrentMembership(r)
	if user == nil || family == nil || membership == nil {
		return web.Abort(http.StatusForbidden)
	}
	if err := policies.ViewAnyAutopayMandate()(r, user); err != nil {
		return web.Fail(err)
	}

	auths, err := model.Query[models.PaystackAuthorization]().
		WhereEq("family_id", family.ID).
		WhereEq("family_membership_id", membership.ID).
		WhereEq("reusable", true).
		WhereNull("revoked_at").
		OrderByDesc("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	authPayload := make([]map[string]any, 0, len(auths))
	for _, a := range auths {
		var lastUsed *string
		if a.LastUsedAt != nil {
			s := a.LastUsedAt.UTC().Format("2006-01-02")
			lastUsed = &s
		}
		authPayload = append(authPayload, map[string]any{
			"id":                  a.ID,
			"card_type":           a.CardType,
			"last4":               a.Last4,
			"exp_month":           a.ExpMonth,
			"exp_year":            a.ExpYear,
			"bank":                a.Bank,
			"authorization_email": a.AuthorizationEmail,
			"last_used_at":        lastUsed,
		})
	}

	var mandatePayload any
	mandate, mErr := model.Query[models.AutopayMandate]().
		WhereEq("family_id", family.ID).
		WhereEq("family_membership_id", membership.ID).
		WhereIn("status", []string{string(enums.AutopayStatusActive), string(enums.AutopayStatusPaused)}).
		OrderByDesc("id").
		First(r)
	if mErr == nil {
		var nextAt *string
		if mandate.NextAttemptAt != nil {
			s := mandate.NextAttemptAt.UTC().Format("2006-01-02")
			nextAt = &s
		}
		mandatePayload = map[string]any{
			"id":                        mandate.ID,
			"paystack_authorization_id": mandate.PaystackAuthorizationID,
			"status":                    string(mandate.Status),
			"status_label":              mandate.Status.Label(),
			"amount_policy":             string(mandate.AmountPolicy),
			"amount_policy_label":       mandate.AmountPolicy.Label(),
			"fixed_amount":              mandate.FixedAmount,
			"max_charge_amount":         mandate.MaxChargeAmount,
			"charge_day_of_month":       mandate.ChargeDayOfMonth,
			"next_attempt_at":           nextAt,
			"consecutive_failures":      mandate.ConsecutiveFailures,
			"consented_at":              mandate.ConsentedAt.UTC().Format("2006-01-02 15:04:05"),
		}
	}

	attempts, _ := model.Query[models.AutopayAttempt]().
		WhereEq("family_id", family.ID).
		WhereRaw("autopay_mandate_id IN (SELECT id FROM autopay_mandates WHERE family_membership_id = ?)", membership.ID).
		OrderByDesc("id").
		Limit(20).
		Get(r)
	attemptPayload := make([]map[string]any, 0, len(attempts))
	for _, att := range attempts {
		var attAt *string
		if att.AttemptedAt != nil {
			s := att.AttemptedAt.UTC().Format("2006-01-02 15:04:05")
			attAt = &s
		}
		attemptPayload = append(attemptPayload, map[string]any{
			"id":             att.ID,
			"billing_period": att.BillingPeriod,
			"attempt_number": att.AttemptNumber,
			"reference":      att.Reference,
			"amount":         att.Amount,
			"status":         string(att.Status),
			"status_label":   att.Status.Label(),
			"challenge_url":  att.ChallengeURL,
			"failure_reason": att.FailureReason,
			"attempted_at":   attAt,
		})
	}

	events, _ := model.Query[models.AutopayConsentEvent]().
		WhereEq("family_id", family.ID).
		WhereRaw("autopay_mandate_id IN (SELECT id FROM autopay_mandates WHERE family_membership_id = ?)", membership.ID).
		OrderByDesc("id").
		Limit(20).
		Get(r)
	eventPayload := make([]map[string]any, 0, len(events))
	for _, ev := range events {
		eventPayload = append(eventPayload, map[string]any{
			"id":         ev.ID,
			"event_type": ev.EventType,
			"metadata":   ev.Metadata,
			"created_at": ev.CreatedAt.UTC().Format("2006-01-02 15:04:05"),
		})
	}

	if err := model.LoadMissing(r, membership, "family_category"); err != nil {
		return web.Fail(err)
	}
	monthlyAmount := int64(0)
	if a := membership.MonthlyAmount(); a != nil {
		monthlyAmount = *a
	}

	return inertia.Render("Pay/Autopay", inertia.Props{
		"authorizations": authPayload,
		"mandate":        mandatePayload,
		"attempts":       attemptPayload,
		"consent_events": eventPayload,
		"policies": []map[string]string{
			{"value": string(enums.AutopayAmountPolicyMonthlyDue), "label": enums.AutopayAmountPolicyMonthlyDue.Label()},
			{"value": string(enums.AutopayAmountPolicyFixedAmount), "label": enums.AutopayAmountPolicyFixedAmount.Label()},
			{"value": string(enums.AutopayAmountPolicyOutstandingUpToMax), "label": enums.AutopayAmountPolicyOutstandingUpToMax.Label()},
		},
		"monthly_amount": monthlyAmount,
	})
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	membership := familymw.CurrentMembership(r)
	if user == nil || family == nil || membership == nil {
		return web.Abort(http.StatusForbidden)
	}
	if err := policies.ViewAnyAutopayMandate()(r, user); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[EnrollInput]()
	if err != nil {
		return web.Fail(err)
	}
	policy := enums.AutopayAmountPolicy(form.AmountPolicy)
	if policy == enums.AutopayAmountPolicyFixedAmount && (form.FixedAmount == nil || *form.FixedAmount < 100) {
		return web.Invalid("fixed_amount", "A fixed amount of at least 100 is required.")
	}

	authRow, err := model.Query[models.PaystackAuthorization]().
		WhereEq("family_id", family.ID).
		WhereEq("family_membership_id", membership.ID).
		WhereEq("reusable", true).
		WhereNull("revoked_at").
		WhereEq("id", form.PaystackAuthorizationID).
		First(r)
	if err != nil {
		return web.Abort(http.StatusUnprocessableEntity)
	}

	now := date.Now(r).UTC()
	calc := paystack.NewAutopayChargeCalculator()
	daysInMonth := time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	targetDay := min(form.ChargeDayOfMonth, daysInMonth)
	var nextAttempt time.Time
	if targetDay >= now.Day() {
		nextAttempt = time.Date(now.Year(), now.Month(), targetDay, 8, 0, 0, 0, time.UTC)
	} else {
		nextAttempt = calc.NextMonthlyAttemptAt(form.ChargeDayOfMonth, now)
	}

	ip := r.IP()
	ua := truncate(r.UserAgent(), 500)
	err = db.Transaction(r, func(ctx context.Context) error {
		if _, err := db.Table("autopay_mandates").
			WhereEq("family_id", family.ID).
			WhereEq("family_membership_id", membership.ID).
			WhereIn("status", []string{string(enums.AutopayStatusActive), string(enums.AutopayStatusPaused)}).
			Update(ctx, db.Values{
				"status":       string(enums.AutopayStatusCancelled),
				"cancelled_at": now,
				"updated_at":   now,
			}); err != nil {
			return err
		}

		var fixedAmt *int64
		if policy == enums.AutopayAmountPolicyFixedAmount {
			fixedAmt = form.FixedAmount
		}
		mandate := models.AutopayMandate{
			FamilyID:                family.ID,
			FamilyMembershipID:      membership.ID,
			UserID:                  user.ID,
			PaystackAuthorizationID: authRow.ID,
			Status:                  enums.AutopayStatusActive,
			AmountPolicy:            policy,
			FixedAmount:             fixedAmt,
			MaxChargeAmount:         form.MaxChargeAmount,
			ChargeDayOfMonth:        form.ChargeDayOfMonth,
			NextAttemptAt:           &nextAttempt,
			ConsecutiveFailures:     0,
			ConsentVersion:          "v1",
			ConsentedAt:             now,
			ConsentIP:               &ip,
			ConsentUserAgent:        &ua,
		}
		if err := model.Create(ctx, &mandate); err != nil {
			return err
		}

		ev := models.AutopayConsentEvent{
			AutopayMandateID: mandate.ID,
			FamilyID:         family.ID,
			ActorID:          &user.ID,
			EventType:        "opted_in",
			Metadata: &db.JSON[map[string]any]{V: map[string]any{
				"amount_policy":       string(policy),
				"max_charge_amount":   mandate.MaxChargeAmount,
				"charge_day_of_month": form.ChargeDayOfMonth,
				"consent_version":     "v1",
			}},
			IPAddress: &ip,
			UserAgent: &ua,
		}
		if err := model.Create(ctx, &ev); err != nil {
			return err
		}

		fid := family.ID
		_, err := audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &user.ID,
			Action:        "autopay_mandate.opted_in",
			AuditableType: models.AutopayMandateMorphType,
			AuditableID:   mandate.ID,
		})
		return err
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", "Paystack Autopay enabled.")
}

func Pause(r *web.Request) *web.Response {
	return transitionMandate(r, "pause")
}

func Resume(r *web.Request) *web.Response {
	return transitionMandate(r, "resume")
}

func Revoke(r *web.Request) *web.Response {
	return transitionMandate(r, "revoke")
}

func transitionMandate(r *web.Request, action string) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusForbidden)
	}
	mandate, err := model.FromRoute[models.AutopayMandate](r, "autopay_mandate")
	if err != nil {
		return web.Fail(err)
	}
	if err := policies.ManageAutopayMandate(&mandate)(r, user); err != nil {
		return web.Fail(err)
	}

	now := date.Now(r).UTC()
	ip := r.IP()
	ua := truncate(r.UserAgent(), 500)
	err = db.Transaction(r, func(ctx context.Context) error {
		locked, err := model.Query[models.AutopayMandate]().WhereEq("id", mandate.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if locked.Status == enums.AutopayStatusCancelled {
			return nil
		}

		var updates db.Values
		var eventType, auditAction string
		switch action {
		case "pause":
			updates = db.Values{"status": string(enums.AutopayStatusPaused), "paused_at": now, "updated_at": now}
			eventType, auditAction = "paused", "autopay_mandate.paused"
		case "resume":
			next := paystack.NewAutopayChargeCalculator().NextMonthlyAttemptAt(locked.ChargeDayOfMonth, now)
			updates = db.Values{"status": string(enums.AutopayStatusActive), "paused_at": nil, "next_attempt_at": next, "updated_at": now}
			eventType, auditAction = "resumed", "autopay_mandate.resumed"
		default:
			updates = db.Values{"status": string(enums.AutopayStatusCancelled), "cancelled_at": now, "updated_at": now}
			eventType, auditAction = "revoked", "autopay_mandate.revoked"
		}

		if err := model.Update(ctx, &locked, updates); err != nil {
			return err
		}
		ev := models.AutopayConsentEvent{
			AutopayMandateID: locked.ID,
			FamilyID:         locked.FamilyID,
			ActorID:          &user.ID,
			EventType:        eventType,
			IPAddress:        &ip,
			UserAgent:        &ua,
		}
		if err := model.Create(ctx, &ev); err != nil {
			return err
		}
		fid := locked.FamilyID
		_, err = audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &user.ID,
			Action:        auditAction,
			AuditableType: models.AutopayMandateMorphType,
			AuditableID:   locked.ID,
		})
		return err
	})
	if err != nil {
		return web.Fail(err)
	}

	msg := "Autopay consent revoked immediately."
	if action == "pause" {
		msg = "Autopay paused."
	} else if action == "resume" {
		msg = "Autopay resumed."
	}
	return web.Back().With("success", msg)
}

func RevokeAuthorization(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusForbidden)
	}
	authRow, err := model.FromRoute[models.PaystackAuthorization](r, "paystack_authorization")
	if err != nil {
		return web.Fail(err)
	}
	if err := policies.DeletePaystackAuthorization(&authRow)(r, user); err != nil {
		return web.Fail(err)
	}

	now := date.Now(r).UTC()
	ip := r.IP()
	ua := truncate(r.UserAgent(), 500)
	err = db.Transaction(r, func(ctx context.Context) error {
		locked, err := model.Query[models.PaystackAuthorization]().WhereEq("id", authRow.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if err := model.Update(ctx, &locked, db.Values{
			"revoked_at": now,
			"reusable":   false,
			"updated_at": now,
		}); err != nil {
			return err
		}

		mandates, err := model.Query[models.AutopayMandate]().
			WhereEq("paystack_authorization_id", locked.ID).
			WhereIn("status", []string{string(enums.AutopayStatusActive), string(enums.AutopayStatusPaused)}).
			LockForUpdate().
			Get(ctx)
		if err != nil {
			return err
		}
		for i := range mandates {
			m := &mandates[i]
			if err := model.Update(ctx, m, db.Values{
				"status":       string(enums.AutopayStatusCancelled),
				"cancelled_at": now,
				"updated_at":   now,
			}); err != nil {
				return err
			}
			ev := models.AutopayConsentEvent{
				AutopayMandateID: m.ID,
				FamilyID:         m.FamilyID,
				ActorID:          &user.ID,
				EventType:        "authorization_revoked",
				IPAddress:        &ip,
				UserAgent:        &ua,
			}
			if err := model.Create(ctx, &ev); err != nil {
				return err
			}
			fid := m.FamilyID
			if _, err := audit.Record(ctx, audit.Entry{
				FamilyID:      &fid,
				ActorID:       &user.ID,
				Action:        "autopay_mandate.authorization_revoked",
				AuditableType: models.AutopayMandateMorphType,
				AuditableID:   m.ID,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", "Saved card removed and linked autopay cancelled.")
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}
