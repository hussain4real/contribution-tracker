package campaigns

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/audit"
	"app/campaigns"
	"app/enums"
	"app/familymw"
	"app/finance"
	"app/models"
	"app/policies"
)

type IndexQuery struct {
	BranchID *int64 `json:"branch_id"`
}

type StoreCampaignForm struct {
	Name                string  `json:"name"`
	Description         *string `json:"description"`
	ScheduleType        string  `json:"schedule_type"`
	AssignmentScope     string  `json:"assignment_scope"`
	TargetAmount        *int64  `json:"target_amount"`
	AmountPerObligation int64   `json:"amount_per_obligation"`
	InstallmentCount    *int    `json:"installment_count"`
	InstallmentInterval *string `json:"installment_interval"`
	StartsOn            string  `json:"starts_on"`
	DueDate             string  `json:"due_date"`
	CategoryIDs         []int64 `json:"category_ids"`
	MembershipIDs       []int64 `json:"membership_ids"`
	HouseholdIDs        []int64 `json:"household_ids"`
	IdempotencyKey      string  `json:"idempotency_key"`
	BranchID            *int64  `json:"branch_id"`
}

func (f *StoreCampaignForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Description, rule.Max(2000)),
		rule.Field(&f.ScheduleType, rule.Required),
		rule.Field(&f.AssignmentScope, rule.Required),
		rule.Field(&f.AmountPerObligation, rule.Required, rule.Min(1), rule.Max(999_999_999)),
		rule.Field(&f.StartsOn, rule.Required, rule.Date),
		rule.Field(&f.DueDate, rule.Required, rule.Date),
	)
}

type UpdateCampaignForm struct {
	Name                string  `json:"name"`
	Description         *string `json:"description"`
	TargetAmount        *int64  `json:"target_amount"`
	AmountPerObligation int64   `json:"amount_per_obligation"`
	DueDate             string  `json:"due_date"`
}

func (f *UpdateCampaignForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Description, rule.Max(2000)),
		rule.Field(&f.AmountPerObligation, rule.Required, rule.Min(1), rule.Max(999_999_999)),
		rule.Field(&f.DueDate, rule.Required, rule.Date),
	)
}

type CancelCampaignForm struct {
	Reason string `json:"reason"`
}

func (f *CancelCampaignForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Reason, rule.Required, rule.Max(500)),
	)
}

type RecordPaymentForm struct {
	Amount         int64   `json:"amount"`
	PaidAt         string  `json:"paid_at"`
	Method         string  `json:"method"`
	Reference      *string `json:"reference"`
	Notes          *string `json:"notes"`
	IdempotencyKey *string `json:"idempotency_key"`
}

func (f *RecordPaymentForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Amount, rule.Required, rule.Min(1), rule.Max(999_999_999)),
		rule.Field(&f.PaidAt, rule.Required, rule.Date),
		rule.Field(&f.Method, rule.Required),
		rule.Field(&f.Reference, rule.Max(255)),
		rule.Field(&f.Notes, rule.Max(1000)),
	)
}

type WaiverForm struct {
	Amount int64  `json:"amount"`
	Reason string `json:"reason"`
}

func (f *WaiverForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Amount, rule.Required, rule.Min(1), rule.Max(999_999_999)),
		rule.Field(&f.Reason, rule.Required, rule.Max(500)),
	)
}

// Index lists campaigns with totals and management options.
func Index(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ViewAnyCampaign()); err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}

	query, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}
	branchIDs, err := finance.ResolveReadBranchIDs(r, user, family, query.BranchID, false)
	if err != nil {
		return web.Fail(err)
	}

	cq := model.Query[models.Campaign]().WhereEq("family_id", family.ID).OrderByDesc("id")
	if branchIDs != nil {
		if len(branchIDs) == 0 {
			cq = cq.WhereRaw("1 = 0")
		} else {
			cq = cq.WhereIn("branch_id", branchIDs)
		}
	}
	list, err := cq.Get(r)
	if err != nil {
		return web.Fail(err)
	}

	items := make([]map[string]any, 0, len(list))
	for _, c := range list {
		obCount, _ := model.Query[models.CampaignObligation]().WhereEq("campaign_id", c.ID).Count(r)
		expected, _ := db.Table("campaign_obligations").WhereEq("campaign_id", c.ID).Sum[int64](r, "expected_amount")
		collected, _ := db.Table("campaign_payment_allocations").
			WhereEq("campaign_id", c.ID).
			WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = campaign_payment_allocations.payment_batch_id)", audit.MorphPaymentBatch).
			Sum[int64](r, "amount")
		rate := 0.0
		if expected > 0 {
			rate = math.Round((float64(collected)/float64(expected))*1000) / 10
		}
		items = append(items, map[string]any{
			"id":                    c.ID,
			"name":                  c.Name,
			"description":           c.Description,
			"status":                string(c.Status),
			"status_label":          c.Status.Label(),
			"schedule_type":         string(c.ScheduleType),
			"schedule_label":        c.ScheduleType.Label(),
			"assignment_scope":      string(c.AssignmentScope),
			"assignment_label":      c.AssignmentScope.Label(),
			"target_amount":         c.TargetAmount,
			"amount_per_obligation": c.AmountPerObligation,
			"installment_count":     c.InstallmentCount,
			"starts_on":             c.StartsOn.String(),
			"due_date":              c.DueDate.String(),
			"obligations_count":     obCount,
			"expected_total":        expected,
			"collected_total":       collected,
			"completion_rate":       rate,
		})
	}

	canManage := can(r, user, policies.CreateCampaign())
	categories := make([]map[string]any, 0)
	memberships := make([]map[string]any, 0)
	households := make([]map[string]any, 0)
	if canManage {
		cats, _ := model.Query[models.FamilyCategory]().WhereEq("family_id", family.ID).OrderBy("sort_order").OrderBy("name").Get(r)
		for _, cat := range cats {
			categories = append(categories, map[string]any{"id": cat.ID, "name": cat.Name})
		}
		mems, _ := model.Query[models.FamilyMembership]().WhereEq("family_id", family.ID).WhereNull("archived_at").With("user").Get(r)
		for _, m := range mems {
			memberships = append(memberships, map[string]any{"id": m.ID, "name": m.DisplayName()})
		}
		hs, _ := model.Query[models.Household]().WhereEq("family_id", family.ID).WhereNull("archived_at").OrderBy("name").Get(r)
		for _, h := range hs {
			households = append(households, map[string]any{"id": h.ID, "name": h.Name})
		}
	}

	scopes := make([]map[string]string, 0)
	for _, s := range enums.AllCampaignAssignmentScopes() {
		scopes = append(scopes, map[string]string{"value": string(s), "label": s.Label()})
	}
	scheduleTypes := make([]map[string]string, 0)
	for _, t := range enums.AllCampaignScheduleTypes() {
		scheduleTypes = append(scheduleTypes, map[string]string{"value": string(t), "label": t.Label()})
	}

	return inertia.Render("Campaigns/Index", inertia.Props{
		"campaigns":      items,
		"can_manage":     canManage,
		"categories":     categories,
		"memberships":    memberships,
		"households":     households,
		"scopes":         scopes,
		"schedule_types": scheduleTypes,
		"idempotencyKey": uuid.New().String(),
	})
}

// Store creates a draft campaign idempotently.
func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.CreateCampaign()); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[StoreCampaignForm]()
	if err != nil {
		return web.Fail(err)
	}

	schedType := enums.CampaignScheduleType(form.ScheduleType)
	if !schedType.Valid() {
		return web.Invalid("schedule_type", "Select a valid schedule type.")
	}
	assignScope := enums.CampaignAssignmentScope(form.AssignmentScope)
	if !assignScope.Valid() {
		return web.Invalid("assignment_scope", "Select a valid assignment scope.")
	}
	startsOn, err := date.Parse(form.StartsOn)
	if err != nil {
		return web.Invalid("starts_on", "Enter a valid start date.")
	}
	dueDate, err := date.Parse(form.DueDate)
	if err != nil {
		return web.Invalid("due_date", "Enter a valid due date.")
	}

	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}
	branchID, err := finance.ResolveWriteBranchID(r, user, family, form.BranchID, nil)
	if err != nil {
		return web.Fail(err)
	}

	idemKey := strings.TrimSpace(form.IdempotencyKey)
	if idemKey == "" {
		idemKey = uuid.New().String()
	}

	configMap := map[string]any{}
	switch assignScope {
	case enums.CampaignAssignmentScopeSelectedCategories:
		if ids := uniquePositive(form.CategoryIDs); len(ids) > 0 {
			configMap["category_ids"] = ids
		}
	case enums.CampaignAssignmentScopeSelectedMembers:
		if ids := uniquePositive(form.MembershipIDs); len(ids) > 0 {
			configMap["membership_ids"] = ids
		}
	case enums.CampaignAssignmentScopeHouseholds:
		if ids := uniquePositive(form.HouseholdIDs); len(ids) > 0 {
			configMap["household_ids"] = ids
		}
	}
	var configPtr *db.JSON[map[string]any]
	if len(configMap) > 0 {
		configPtr = &db.JSON[map[string]any]{V: configMap}
	}

	installmentCount := 1
	var installmentInterval *string
	if schedType == enums.CampaignScheduleTypeInstallment {
		if form.InstallmentCount != nil && *form.InstallmentCount > 1 {
			installmentCount = *form.InstallmentCount
		}
		iv := "monthly"
		if form.InstallmentInterval != nil && strings.TrimSpace(*form.InstallmentInterval) != "" {
			iv = strings.TrimSpace(*form.InstallmentInterval)
		}
		installmentInterval = &iv
	}

	var campaign models.Campaign
	err = db.Transaction(r, func(ctx context.Context) error {
		if _, err := model.Query[models.Family]().WhereEq("id", family.ID).LockForUpdate().First(ctx); err != nil {
			return err
		}
		existing, err := model.Query[models.Campaign]().
			WhereEq("family_id", family.ID).
			WhereEq("idempotency_key", idemKey).
			First(ctx)
		if err == nil {
			campaign = existing
			return nil
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		uid := user.ID
		campaign = models.Campaign{
			FamilyID:            family.ID,
			BranchID:            branchID,
			CreatedBy:           &uid,
			Name:                strings.TrimSpace(form.Name),
			Description:         form.Description,
			Status:              enums.CampaignStatusDraft,
			ScheduleType:        schedType,
			TargetAmount:        form.TargetAmount,
			AmountPerObligation: form.AmountPerObligation,
			InstallmentCount:    installmentCount,
			InstallmentInterval: installmentInterval,
			StartsOn:            startsOn,
			DueDate:             dueDate,
			AssignmentScope:     assignScope,
			AssignmentConfig:    configPtr,
			IdempotencyKey:      idemKey,
		}
		if err := model.Create(ctx, &campaign); err != nil {
			return err
		}
		fid := family.ID
		_, err = audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &uid,
			Action:        "campaign.created",
			AuditableType: "campaign",
			AuditableID:   campaign.ID,
			After: map[string]any{
				"name":                  campaign.Name,
				"assignment_scope":      string(campaign.AssignmentScope),
				"amount_per_obligation": campaign.AmountPerObligation,
			},
		})
		return err
	})
	if err != nil {
		return web.Fail(err)
	}

	if urls.Has(r, "campaigns.show") {
		return web.RedirectRoute("campaigns.show", "current_family", family.Slug, "campaign", campaign.ID).
			With("success", "Campaign draft created. Review details and activate when ready.")
	}
	return web.Redirect("/"+family.Slug+"/campaigns").With("success", "Campaign draft created. Review details and activate when ready.")
}

// Show displays campaign obligations, allocations, and officer report summary.
func Show(r *web.Request) *web.Response {
	campaign, err := model.FromRoute[models.Campaign](r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.ViewCampaign(&campaign)); err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}
	if campaign.BranchID != nil {
		if err := finance.EnsureBranchAccessible(r, user, family, campaign.BranchID, false); err != nil {
			return web.Fail(err)
		}
	}

	isOfficer := can(r, user, policies.CreateCampaign())
	membership, _ := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereEq("user_id", user.ID).
		WhereNull("archived_at").
		With("household_membership").
		First(r)
	var householdID *int64
	if membership.HouseholdMembership != nil {
		hid := membership.HouseholdMembership.HouseholdID
		householdID = &hid
	}

	obQ := model.Query[models.CampaignObligation]().
		WhereEq("campaign_id", campaign.ID).
		OrderBy("installment_number").
		OrderBy("due_date").
		OrderBy("subject_name")
	if !isOfficer && membership.ID > 0 {
		if householdID != nil {
			obQ = obQ.WhereRaw("(family_membership_id = ? OR household_id = ?)", membership.ID, *householdID)
		} else {
			obQ = obQ.WhereEq("family_membership_id", membership.ID)
		}
	}
	obs, err := obQ.Get(r)
	if err != nil {
		return web.Fail(err)
	}

	today := date.Now(r).Format("2006-01-02")
	obItems := make([]map[string]any, 0, len(obs))
	obIDs := make([]int64, 0, len(obs))
	obByID := make(map[int64]models.CampaignObligation, len(obs))
	for _, ob := range obs {
		obIDs = append(obIDs, ob.ID)
		obByID[ob.ID] = ob
		paid, _ := db.Table("campaign_payment_allocations").
			WhereEq("campaign_obligation_id", ob.ID).
			WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = campaign_payment_allocations.payment_batch_id)", audit.MorphPaymentBatch).
			Sum[int64](r, "amount")
		waived, _ := db.Table("campaign_obligation_waivers").
			WhereEq("campaign_obligation_id", ob.ID).
			Sum[int64](r, "amount")
		rem := max(0, ob.ExpectedAmount-paid-waived)
		status := "pending"
		switch {
		case rem == 0 && waived > 0 && paid == 0:
			status = "waived"
		case rem == 0:
			status = "settled"
		case ob.DueDate.String() < today:
			status = "overdue"
		case paid > 0 || waived > 0:
			status = "partial"
		}
		obItems = append(obItems, map[string]any{
			"id":                 ob.ID,
			"installment_number": ob.InstallmentNumber,
			"subject_type":       ob.SubjectType,
			"subject_name":       ob.SubjectName,
			"expected_amount":    ob.ExpectedAmount,
			"paid_amount":        paid,
			"waived_amount":      waived,
			"remaining_amount":   rem,
			"due_date":           ob.DueDate.String(),
			"status":             status,
		})
	}

	allocItems := make([]map[string]any, 0)
	if isOfficer || len(obIDs) > 0 {
		aq := model.Query[models.CampaignPaymentAllocation]().
			WhereEq("campaign_id", campaign.ID).
			OrderByDesc("paid_at").
			OrderByDesc("id").
			Limit(50)
		if !isOfficer {
			aq = aq.WhereIn("campaign_obligation_id", obIDs)
		}
		allocs, err := aq.Get(r)
		if err != nil {
			return web.Fail(err)
		}
		for _, a := range allocs {
			batch, _ := model.Query[models.PaymentBatch]().WhereEq("id", a.PaymentBatchID).First(r)
			ob := obByID[a.CampaignObligationID]
			isRev, _ := model.Query[models.FinancialReversal]().
				WhereEq("reversible_type", audit.MorphPaymentBatch).
				WhereEq("reversible_id", a.PaymentBatchID).
				Exists(r)
			var recorderName *string
			if a.RecordedBy != nil {
				if u, err := model.Query[models.User]().WhereEq("id", *a.RecordedBy).First(r); err == nil {
					n := u.Name
					recorderName = &n
				}
			}
			allocItems = append(allocItems, map[string]any{
				"id":                 a.ID,
				"payment_batch_id":   a.PaymentBatchID,
				"receipt_number":     batch.ReceiptNumber,
				"subject_name":       ob.SubjectName,
				"installment_number": ob.InstallmentNumber,
				"amount":             a.Amount,
				"paid_at":            a.PaidAt.String(),
				"method_label":       batch.Method.Label(),
				"recorded_by":        recorderName,
				"is_reversed":        isRev,
			})
		}
	}

	var report any
	if isOfficer {
		if rep, err := campaigns.BuildReport(r, &campaign); err == nil {
			report = rep
		}
	}

	mutable := campaign.Status == enums.CampaignStatusDraft || campaign.Status == enums.CampaignStatusActive
	return inertia.Render("Campaigns/Show", inertia.Props{
		"campaign": map[string]any{
			"id":                    campaign.ID,
			"name":                  campaign.Name,
			"description":           campaign.Description,
			"status":                string(campaign.Status),
			"status_label":          campaign.Status.Label(),
			"schedule_type":         string(campaign.ScheduleType),
			"schedule_label":        campaign.ScheduleType.Label(),
			"assignment_scope":      string(campaign.AssignmentScope),
			"assignment_label":      campaign.AssignmentScope.Label(),
			"target_amount":         campaign.TargetAmount,
			"amount_per_obligation": campaign.AmountPerObligation,
			"installment_count":     campaign.InstallmentCount,
			"installment_interval":  campaign.InstallmentInterval,
			"starts_on":             campaign.StartsOn.String(),
			"due_date":              campaign.DueDate.String(),
			"activated_at":          formatOptDate(campaign.ActivatedAt),
			"closed_at":             formatOptDate(campaign.ClosedAt),
			"cancelled_at":          formatOptDate(campaign.CancelledAt),
			"cancellation_reason":   campaign.CancellationReason,
		},
		"obligations": obItems,
		"allocations": allocItems,
		"report":      report,
		"can": map[string]bool{
			"update":         can(r, user, policies.UpdateCampaign(&campaign)) && mutable,
			"activate":       can(r, user, policies.ActivateCampaign(&campaign)) && campaign.Status == enums.CampaignStatusDraft,
			"record_payment": can(r, user, policies.RecordCampaignPayment(&campaign)) && campaign.Status == enums.CampaignStatusActive,
			"waive":          can(r, user, policies.WaiveCampaign(&campaign)) && campaign.Status == enums.CampaignStatusActive,
			"close":          can(r, user, policies.CloseCampaign(&campaign)) && campaign.Status == enums.CampaignStatusActive,
			"cancel":         can(r, user, policies.CancelCampaign(&campaign)) && mutable,
		},
		"payment_methods": paymentMethodOptions(),
	})
}

// Update modifies a draft or active campaign's mutable schedule fields.
func Update(r *web.Request) *web.Response {
	campaign, err := model.FromRoute[models.Campaign](r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.UpdateCampaign(&campaign)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[UpdateCampaignForm]()
	if err != nil {
		return web.Fail(err)
	}
	dueDate, err := date.Parse(form.DueDate)
	if err != nil {
		return web.Invalid("due_date", "Enter a valid due date.")
	}

	_, err = campaigns.UpdateActiveCampaignSchedule(r, &campaign, models.CurrentUser(r), campaigns.ScheduleUpdateInput{
		Name:                strings.TrimSpace(form.Name),
		Description:         form.Description,
		TargetAmount:        form.TargetAmount,
		AmountPerObligation: form.AmountPerObligation,
		DueDate:             dueDate,
	})
	if err != nil {
		return web.Invalid("name", err.Error())
	}

	return web.Back().With("success", "Campaign updated. Past and settled obligations remain unchanged.")
}

// Activate transitions a draft campaign to active and materializes obligations.
func Activate(r *web.Request) *web.Response {
	campaign, err := model.FromRoute[models.Campaign](r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.ActivateCampaign(&campaign)); err != nil {
		return web.Fail(err)
	}
	if _, err := campaigns.ActivateCampaign(r, &campaign, models.CurrentUser(r)); err != nil {
		return web.Invalid("campaign", err.Error())
	}
	return web.Back().With("success", "Campaign activated and obligations materialized.")
}

// Close closes an active campaign.
func Close(r *web.Request) *web.Response {
	campaign, err := model.FromRoute[models.Campaign](r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.CloseCampaign(&campaign)); err != nil {
		return web.Fail(err)
	}
	if _, err := campaigns.CloseCampaign(r, &campaign, models.CurrentUser(r)); err != nil {
		return web.Invalid("campaign", err.Error())
	}
	return web.Back().With("success", "Campaign closed.")
}

// Cancel cancels a draft or active campaign while preserving existing records.
func Cancel(r *web.Request) *web.Response {
	campaign, err := model.FromRoute[models.Campaign](r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.CancelCampaign(&campaign)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[CancelCampaignForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := campaigns.CancelCampaign(r, &campaign, models.CurrentUser(r), form.Reason); err != nil {
		return web.Invalid("reason", err.Error())
	}
	return web.Back().With("success", "Campaign cancelled. Existing payments and obligations remain preserved.")
}

// StorePayment records a payment allocation against a campaign obligation.
func StorePayment(r *web.Request) *web.Response {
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

	form, err := r.Validate[RecordPaymentForm]()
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
		if parsed, err := uuid.Parse(strings.TrimSpace(*form.IdempotencyKey)); err == nil {
			idemKey = &parsed
		}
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

// StoreWaiver records a partial or full waiver on a campaign obligation.
func StoreWaiver(r *web.Request) *web.Response {
	ob, err := model.FromRoute[models.CampaignObligation](r, "campaign_obligation")
	if err != nil {
		return web.Fail(err)
	}
	campaign, err := model.Query[models.Campaign]().WhereEq("id", ob.CampaignID).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.WaiveCampaign(&campaign)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[WaiverForm]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := campaigns.WaiveCampaignObligation(r, &ob, models.CurrentUser(r), form.Amount, form.Reason); err != nil {
		return web.Invalid("amount", err.Error())
	}

	return web.Back().With("success", "Obligation waiver recorded.")
}

func currentFamily(r *web.Request, user *models.User) *models.Family {
	if f := familymw.CurrentFamily(r); f != nil {
		return f
	}
	if user == nil {
		return nil
	}
	if user.CurrentFamily != nil {
		return user.CurrentFamily
	}
	return user.Family
}

func can(r *web.Request, user *models.User, ability auth.Ability[models.User]) bool {
	ok, err := auth.Allows(r, user, ability)
	return err == nil && ok
}

func uniquePositive(raw []int64) []int64 {
	var out []int64
	for _, id := range raw {
		if id > 0 && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

func formatOptDate(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format("2006-01-02")
	return &s
}

func paymentMethodOptions() []map[string]string {
	out := make([]map[string]string, 0)
	for _, m := range enums.AllPaymentMethods() {
		out = append(out, map[string]string{"value": string(m), "label": m.Label()})
	}
	return out
}
