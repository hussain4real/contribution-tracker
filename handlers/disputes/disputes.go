package disputes

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"go.laravel.com/auth"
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
	"app/policies"
)

type StoreInput struct {
	DisputableType string `json:"disputable_type"`
	DisputableID   int64  `json:"disputable_id"`
	Subject        string `json:"subject"`
	Description    string `json:"description"`
}

func (f *StoreInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.DisputableType, rule.Required, rule.In("contribution", "payment_batch", "campaign_obligation")),
		rule.Field(&f.DisputableID, rule.Required, rule.Min(1)),
		rule.Field(&f.Subject, rule.Required, rule.Min(3), rule.Max(160)),
		rule.Field(&f.Description, rule.Required, rule.Min(5), rule.Max(2000)),
	)
}

type ReplyInput struct {
	Body string `json:"body"`
}

func (f *ReplyInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Body, rule.Required, rule.Min(2), rule.Max(2000)),
	)
}

type ResolveInput struct {
	ResolutionNote string `json:"resolution_note"`
}

func (f *ResolveInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ResolutionNote, rule.Required, rule.Min(3), rule.Max(1000)),
	)
}

func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	membership := familymw.CurrentMembership(r)
	if user == nil || family == nil {
		return web.Abort(http.StatusForbidden)
	}
	if err := auth.Authorize(r, policies.ViewAnyPaymentDispute()); err != nil {
		return web.Fail(err)
	}

	canManage := user.HasFamilyPermission(enums.FamilyPermissionPaymentsRecord, family) ||
		user.HasFamilyPermission(enums.FamilyPermissionExpensesRecord, family)

	q := model.Query[models.PaymentDispute]().
		WhereEq("family_id", family.ID).
		With("opener", "resolver").
		OrderByDesc("id").
		Limit(100)
	if !canManage {
		q = q.WhereEq("opened_by", user.ID)
	}
	rows, err := q.Get(r)
	if err != nil {
		return web.Fail(err)
	}

	msgCounts := map[int64]int{}
	if len(rows) > 0 {
		ids := make([]any, len(rows))
		ph := make([]byte, 0, len(rows)*2-1)
		for i, d := range rows {
			if i > 0 {
				ph = append(ph, ',')
			}
			ph = append(ph, '?')
			ids[i] = d.ID
		}
		type countRow struct {
			PaymentDisputeID int64 `db:"payment_dispute_id"`
			Cnt              int   `db:"cnt"`
		}
		if cRows, err := db.Select[countRow](r,
			"SELECT payment_dispute_id, COUNT(*) AS cnt FROM payment_dispute_messages WHERE payment_dispute_id IN ("+string(ph)+") GROUP BY payment_dispute_id",
			ids...,
		); err == nil {
			for _, cr := range cRows {
				msgCounts[cr.PaymentDisputeID] = cr.Cnt
			}
		}
	}

	disputes := make([]map[string]any, 0, len(rows))
	for _, d := range rows {
		openerName := "Member"
		if d.Opener != nil {
			openerName = d.Opener.Name
		}
		disputes = append(disputes, map[string]any{
			"id":              d.ID,
			"subject":         d.Subject,
			"disputable_type": d.DisputableType,
			"disputable_id":   d.DisputableID,
			"status":          string(d.Status),
			"status_label":    d.Status.Label(),
			"opened_by_name":  openerName,
			"messages_count":  msgCounts[d.ID],
			"created_at":      d.CreatedAt.UTC().Format("2006-01-02"),
		})
	}

	contribs, _ := model.Query[models.Contribution]().
		WhereEq("family_id", family.ID).
		WhereEq("user_id", user.ID).
		OrderByDesc("year").
		OrderByDesc("month").
		Limit(24).
		Get(r)
	contribOpts := make([]map[string]any, 0, len(contribs))
	for _, c := range contribs {
		contribOpts = append(contribOpts, map[string]any{
			"id":    c.ID,
			"label": fmt.Sprintf("%s (Expected %d)", c.PeriodLabel(), c.ExpectedAmount),
		})
	}

	paymentOpts := []map[string]any{}
	campaignOpts := []map[string]any{}
	if membership != nil {
		batches, _ := model.Query[models.PaymentBatch]().
			WhereEq("family_id", family.ID).
			WhereEq("family_membership_id", membership.ID).
			OrderByDesc("paid_at").
			Limit(24).
			Get(r)
		for _, b := range batches {
			paymentOpts = append(paymentOpts, map[string]any{
				"id":    b.ID,
				"label": fmt.Sprintf("Receipt #%d — %d (%s)", b.ReceiptNumber, b.TotalAmount, b.PaidAt.String()),
			})
		}

		var householdID *int64
		if hm, err := model.Query[models.HouseholdMembership]().WhereEq("family_membership_id", membership.ID).First(r); err == nil {
			householdID = &hm.HouseholdID
		}
		oq := model.Query[models.CampaignObligation]().
			WhereEq("family_id", family.ID).
			With("campaign").
			OrderByDesc("id").
			Limit(24)
		if householdID != nil {
			oq = oq.WhereRaw("(family_membership_id = ? OR household_id = ?)", membership.ID, *householdID)
		} else {
			oq = oq.WhereEq("family_membership_id", membership.ID)
		}
		obs, _ := oq.Get(r)
		for _, ob := range obs {
			name := "Campaign"
			if ob.Campaign != nil {
				name = ob.Campaign.Name
			}
			campaignOpts = append(campaignOpts, map[string]any{
				"id":    ob.ID,
				"label": fmt.Sprintf("%s (#%d — %d)", name, ob.InstallmentNumber, ob.ExpectedAmount),
			})
		}
	}

	return inertia.Render("Disputes/Index", inertia.Props{
		"disputes":   disputes,
		"can_manage": canManage,
		"disputable_options": map[string]any{
			"contribution":        contribOpts,
			"payment_batch":       paymentOpts,
			"campaign_obligation": campaignOpts,
		},
	})
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	membership := familymw.CurrentMembership(r)
	if user == nil || family == nil || membership == nil {
		return web.Abort(http.StatusForbidden)
	}
	if err := auth.Authorize(r, policies.CreatePaymentDispute()); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[StoreInput]()
	if err != nil {
		return web.Fail(err)
	}

	if ok, err := memberOwnsDisputable(r, user, family, membership, form.DisputableType, form.DisputableID); err != nil {
		return web.Fail(err)
	} else if !ok {
		return web.Abort(http.StatusForbidden)
	}

	var dispute models.PaymentDispute
	err = db.Transaction(r, func(ctx context.Context) error {
		dispute = models.PaymentDispute{
			FamilyID:           family.ID,
			FamilyMembershipID: membership.ID,
			OpenedBy:           user.ID,
			DisputableType:     form.DisputableType,
			DisputableID:       form.DisputableID,
			Subject:            strings.TrimSpace(form.Subject),
			Description:        strings.TrimSpace(form.Description),
			Status:             enums.DisputeStatusOpen,
		}
		if err := model.Create(ctx, &dispute); err != nil {
			return err
		}
		fid := family.ID
		_, err := audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &user.ID,
			Action:        "payment_dispute.opened",
			AuditableType: models.PaymentDisputeMorphType,
			AuditableID:   dispute.ID,
			After: map[string]any{
				"disputable_type": form.DisputableType,
				"disputable_id":   form.DisputableID,
			},
		})
		return err
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect(fmt.Sprintf("/f/%s/disputes/%d", family.Slug, dispute.ID)).With("success", "Dispute opened.")
}

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusForbidden)
	}

	dispute, err := model.FromRoute[models.PaymentDispute](r, "payment_dispute")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.ViewPaymentDispute(&dispute)); err != nil {
		return web.Fail(err)
	}
	if err := model.Load(r, &dispute, "opener", "resolver"); err != nil {
		return web.Fail(err)
	}

	msgs, err := model.Query[models.PaymentDisputeMessage]().
		WhereEq("payment_dispute_id", dispute.ID).
		With("author").
		OrderBy("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	messagesPayload := make([]map[string]any, 0, len(msgs))
	for _, msg := range msgs {
		authorName := "User"
		isOfficer := false
		if msg.Author != nil {
			authorName = msg.Author.Name
			if m, err := model.Query[models.FamilyMembership]().
				WhereEq("family_id", dispute.FamilyID).
				WhereEq("user_id", msg.Author.ID).
				WhereNull("archived_at").
				First(r); err == nil {
				isOfficer = m.Role.CanRecordPayments()
			}
		}
		messagesPayload = append(messagesPayload, map[string]any{
			"id":          msg.ID,
			"author_name": authorName,
			"is_officer":  isOfficer,
			"body":        msg.Body,
			"created_at":  msg.CreatedAt.UTC().Format("2006-01-02 15:04:05"),
		})
	}

	openerName := "Member"
	if dispute.Opener != nil {
		openerName = dispute.Opener.Name
	}
	var resolverName *string
	if dispute.Resolver != nil {
		n := dispute.Resolver.Name
		resolverName = &n
	}
	var resolvedAt *string
	if dispute.ResolvedAt != nil {
		s := dispute.ResolvedAt.UTC().Format("2006-01-02")
		resolvedAt = &s
	}

	return inertia.Render("Disputes/Show", inertia.Props{
		"dispute": map[string]any{
			"id":               dispute.ID,
			"subject":          dispute.Subject,
			"description":      dispute.Description,
			"disputable_type":  dispute.DisputableType,
			"disputable_id":    dispute.DisputableID,
			"status":           string(dispute.Status),
			"status_label":     dispute.Status.Label(),
			"is_closed":        dispute.Status.IsClosed(),
			"opened_by_name":   openerName,
			"resolution_note":  dispute.ResolutionNote,
			"resolved_by_name": resolverName,
			"resolved_at":      resolvedAt,
			"created_at":       dispute.CreatedAt.UTC().Format("2006-01-02"),
		},
		"messages": messagesPayload,
		"can": map[string]bool{
			"reply":   policies.ReplyPaymentDispute(&dispute)(r, user) == nil,
			"resolve": policies.ResolvePaymentDispute(&dispute)(r, user) == nil,
		},
	})
}

func Reply(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil {
		return web.Abort(http.StatusForbidden)
	}

	dispute, err := model.FromRoute[models.PaymentDispute](r, "payment_dispute")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.ReplyPaymentDispute(&dispute)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[ReplyInput]()
	if err != nil {
		return web.Fail(err)
	}

	canRecord := user.HasFamilyPermission(enums.FamilyPermissionPaymentsRecord, family) ||
		user.HasFamilyPermission(enums.FamilyPermissionExpensesRecord, family)
	err = db.Transaction(r, func(ctx context.Context) error {
		locked, err := model.Query[models.PaymentDispute]().WhereEq("id", dispute.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if locked.Status.IsClosed() {
			return httpError(http.StatusUnprocessableEntity)
		}

		msg := models.PaymentDisputeMessage{
			PaymentDisputeID: locked.ID,
			FamilyID:         locked.FamilyID,
			AuthorID:         user.ID,
			Body:             strings.TrimSpace(form.Body),
		}
		if err := model.Create(ctx, &msg); err != nil {
			return err
		}
		if canRecord && locked.Status == enums.DisputeStatusOpen {
			if err := model.Update(ctx, &locked, db.Values{
				"status":     string(enums.DisputeStatusResponded),
				"updated_at": date.Now(ctx).UTC(),
			}); err != nil {
				return err
			}
		}
		fid := locked.FamilyID
		_, err = audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &user.ID,
			Action:        "payment_dispute.replied",
			AuditableType: models.PaymentDisputeMorphType,
			AuditableID:   locked.ID,
		})
		return err
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", "Reply added to dispute.")
}

func Resolve(r *web.Request) *web.Response {
	return closeDispute(r, enums.DisputeStatusResolved, "payment_dispute.resolved", "Dispute resolved.")
}

func Reject(r *web.Request) *web.Response {
	return closeDispute(r, enums.DisputeStatusRejected, "payment_dispute.rejected", "Dispute rejected.")
}

func closeDispute(r *web.Request, targetStatus enums.DisputeStatus, auditAction, message string) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusForbidden)
	}

	dispute, err := model.FromRoute[models.PaymentDispute](r, "payment_dispute")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.ResolvePaymentDispute(&dispute)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[ResolveInput]()
	if err != nil {
		return web.Fail(err)
	}
	note := strings.TrimSpace(form.ResolutionNote)
	now := date.Now(r).UTC()

	err = db.Transaction(r, func(ctx context.Context) error {
		locked, err := model.Query[models.PaymentDispute]().WhereEq("id", dispute.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if locked.Status.IsClosed() {
			return httpError(http.StatusUnprocessableEntity)
		}
		beforeStatus := string(locked.Status)
		if err := model.Update(ctx, &locked, db.Values{
			"status":          string(targetStatus),
			"resolution_note": note,
			"resolved_by":     user.ID,
			"resolved_at":     now,
			"updated_at":      now,
		}); err != nil {
			return err
		}
		fid := locked.FamilyID
		_, err = audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &user.ID,
			Action:        auditAction,
			AuditableType: models.PaymentDisputeMorphType,
			AuditableID:   locked.ID,
			Before:        map[string]any{"status": beforeStatus},
			After:         map[string]any{"status": string(targetStatus), "resolution_note": note},
		})
		return err
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", message)
}

func memberOwnsDisputable(ctx context.Context, user *models.User, family *models.Family, membership *models.FamilyMembership, typ string, id int64) (bool, error) {
	switch typ {
	case "contribution":
		return model.Query[models.Contribution]().
			WhereEq("family_id", family.ID).
			WhereEq("user_id", user.ID).
			WhereEq("id", id).
			Exists(ctx)
	case "payment_batch":
		return model.Query[models.PaymentBatch]().
			WhereEq("family_id", family.ID).
			WhereEq("family_membership_id", membership.ID).
			WhereEq("id", id).
			Exists(ctx)
	case "campaign_obligation":
		var householdID *int64
		if hm, err := model.Query[models.HouseholdMembership]().WhereEq("family_membership_id", membership.ID).First(ctx); err == nil {
			householdID = &hm.HouseholdID
		}
		q := model.Query[models.CampaignObligation]().
			WhereEq("family_id", family.ID).
			WhereEq("id", id)
		if householdID != nil {
			q = q.WhereRaw("(family_membership_id = ? OR household_id = ?)", membership.ID, *householdID)
		} else {
			q = q.WhereEq("family_membership_id", membership.ID)
		}
		return q.Exists(ctx)
	default:
		return false, nil
	}
}

type statusErr struct{ code int }

func (e statusErr) Error() string   { return http.StatusText(e.code) }
func (e statusErr) StatusCode() int { return e.code }
func httpError(code int) error      { return statusErr{code: code} }
