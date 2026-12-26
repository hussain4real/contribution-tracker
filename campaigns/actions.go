package campaigns

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/audit"
	"app/enums"
	"app/models"
)

type subject struct {
	SubjectType        string
	SubjectID          int64
	FamilyMembershipID *int64
	HouseholdID        *int64
	SubjectName        string
}

// ActivateCampaign materializes obligations for a campaign and transitions Draft campaigns to Active.
func ActivateCampaign(ctx context.Context, campaign *models.Campaign, actor *models.User) (*models.Campaign, error) {
	var result *models.Campaign
	err := db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := model.Query[models.Campaign]().WhereEq("id", campaign.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if locked.Status == enums.CampaignStatusClosed || locked.Status == enums.CampaignStatusCancelled {
			return errors.New("closed or cancelled campaigns cannot be activated")
		}

		family, err := model.Query[models.Family]().WhereEq("id", locked.FamilyID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		wasDraft := locked.Status == enums.CampaignStatusDraft

		subjects, err := resolveSubjects(ctx, &locked, &family)
		if err != nil {
			return err
		}
		if len(subjects) == 0 {
			return errors.New("at least one active member or household must match this campaign before activation")
		}

		installmentCount := 1
		if locked.ScheduleType == enums.CampaignScheduleTypeInstallment && locked.InstallmentCount > 1 {
			installmentCount = locked.InstallmentCount
		}

		for inst := 1; inst <= installmentCount; inst++ {
			dueDate := dueDateForInstallment(&locked, inst, installmentCount)
			for _, sub := range subjects {
				key := fmt.Sprintf("%s:%d:inst:%d", sub.SubjectType, sub.SubjectID, inst)
				exists, err := model.Query[models.CampaignObligation]().
					WhereEq("campaign_id", locked.ID).
					WhereEq("materialization_key", key).
					Exists(ctx)
				if err != nil {
					return err
				}
				if exists {
					continue
				}
				ob := models.CampaignObligation{
					FamilyID:           family.ID,
					CampaignID:         locked.ID,
					InstallmentNumber:  inst,
					FamilyMembershipID: sub.FamilyMembershipID,
					HouseholdID:        sub.HouseholdID,
					SubjectType:        sub.SubjectType,
					SubjectName:        sub.SubjectName,
					ExpectedAmount:     locked.AmountPerObligation,
					DueDate:            dueDate,
					MaterializationKey: key,
				}
				if err := model.Create(ctx, &ob); err != nil {
					return err
				}
			}
		}

		if wasDraft {
			now := date.Now(ctx).UTC()
			if err := model.Update(ctx, &locked, db.Values{
				"status":       enums.CampaignStatusActive,
				"activated_at": now,
				"updated_at":   now,
			}); err != nil {
				return err
			}
			obCount, err := model.Query[models.CampaignObligation]().WhereEq("campaign_id", locked.ID).Count(ctx)
			if err != nil {
				return err
			}
			fid := family.ID
			actorID := actor.ID
			if _, err := audit.Record(ctx, audit.Entry{
				FamilyID:      &fid,
				ActorID:       &actorID,
				Action:        "campaign.activated",
				AuditableType: "campaign",
				AuditableID:   locked.ID,
				After: map[string]any{
					"status":            string(enums.CampaignStatusActive),
					"obligations_count": obCount,
				},
			}); err != nil {
				return err
			}
		}

		result = &locked
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// CloseCampaign marks an active campaign closed.
func CloseCampaign(ctx context.Context, campaign *models.Campaign, actor *models.User) (*models.Campaign, error) {
	var result *models.Campaign
	err := db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := model.Query[models.Campaign]().WhereEq("id", campaign.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if locked.Status != enums.CampaignStatusActive {
			return errors.New("only active campaigns can be closed")
		}
		now := date.Now(ctx).UTC()
		if err := model.Update(ctx, &locked, db.Values{
			"status":     enums.CampaignStatusClosed,
			"closed_at":  now,
			"updated_at": now,
		}); err != nil {
			return err
		}
		fid := locked.FamilyID
		actorID := actor.ID
		if _, err := audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &actorID,
			Action:        "campaign.closed",
			AuditableType: "campaign",
			AuditableID:   locked.ID,
			Before:        map[string]any{"status": string(enums.CampaignStatusActive)},
			After:         map[string]any{"status": string(enums.CampaignStatusClosed)},
		}); err != nil {
			return err
		}
		result = &locked
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// CancelCampaign cancels a mutable campaign with a required reason (idempotent if already cancelled).
func CancelCampaign(ctx context.Context, campaign *models.Campaign, actor *models.User, reason string) (*models.Campaign, error) {
	trimmed := strings.TrimSpace(reason)
	if trimmed == "" {
		return nil, errors.New("a cancellation reason is required")
	}

	var result *models.Campaign
	err := db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := model.Query[models.Campaign]().WhereEq("id", campaign.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if locked.Status == enums.CampaignStatusCancelled {
			result = &locked
			return nil
		}
		if !locked.Status.IsMutable() {
			return errors.New("closed campaigns cannot be cancelled")
		}

		prev := string(locked.Status)
		now := date.Now(ctx).UTC()
		if err := model.Update(ctx, &locked, db.Values{
			"status":              enums.CampaignStatusCancelled,
			"cancelled_at":        now,
			"cancellation_reason": trimmed,
			"updated_at":          now,
		}); err != nil {
			return err
		}

		fid := locked.FamilyID
		actorID := actor.ID
		if _, err := audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &actorID,
			Action:        "campaign.cancelled",
			AuditableType: "campaign",
			AuditableID:   locked.ID,
			Before:        map[string]any{"status": prev},
			After:         map[string]any{"status": string(enums.CampaignStatusCancelled), "reason": trimmed},
		}); err != nil {
			return err
		}
		result = &locked
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// ScheduleUpdateInput holds editable fields for a draft or active campaign.
type ScheduleUpdateInput struct {
	Name                string
	Description         *string
	TargetAmount        *int64
	AmountPerObligation int64
	DueDate             date.Date
}

// UpdateActiveCampaignSchedule updates mutable campaign terms and propagates changes to future untouched obligations.
func UpdateActiveCampaignSchedule(ctx context.Context, campaign *models.Campaign, actor *models.User, input ScheduleUpdateInput) (*models.Campaign, error) {
	var result *models.Campaign
	err := db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := model.Query[models.Campaign]().WhereEq("id", campaign.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if !locked.Status.IsMutable() {
			return errors.New("closed or cancelled campaigns cannot be edited")
		}

		before := map[string]any{
			"name":                  locked.Name,
			"target_amount":         locked.TargetAmount,
			"amount_per_obligation": locked.AmountPerObligation,
			"due_date":              locked.DueDate.String(),
		}

		now := date.Now(ctx).UTC()
		if err := model.Update(ctx, &locked, db.Values{
			"name":                  input.Name,
			"description":           input.Description,
			"target_amount":         input.TargetAmount,
			"amount_per_obligation": input.AmountPerObligation,
			"due_date":              input.DueDate,
			"updated_at":            now,
		}); err != nil {
			return err
		}

		if locked.Status == enums.CampaignStatusActive {
			today := date.Now(ctx).UTC().Format("2006-01-02")
			updates := db.Values{
				"expected_amount": input.AmountPerObligation,
				"updated_at":      now,
			}
			if locked.ScheduleType == enums.CampaignScheduleTypeOneTime {
				updates["due_date"] = input.DueDate
			}
			if _, err := model.Query[models.CampaignObligation]().
				WhereEq("campaign_id", locked.ID).
				Where("due_date", ">", today).
				WhereRaw("NOT EXISTS (SELECT 1 FROM campaign_payment_allocations WHERE campaign_obligation_id = campaign_obligations.id)").
				WhereRaw("NOT EXISTS (SELECT 1 FROM campaign_obligation_waivers WHERE campaign_obligation_id = campaign_obligations.id)").
				Update(ctx, updates); err != nil {
				return err
			}
		}

		fid := locked.FamilyID
		actorID := actor.ID
		if _, err := audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &actorID,
			Action:        "campaign.schedule_updated",
			AuditableType: "campaign",
			AuditableID:   locked.ID,
			Before:        before,
			After: map[string]any{
				"name":                  input.Name,
				"target_amount":         input.TargetAmount,
				"amount_per_obligation": input.AmountPerObligation,
				"due_date":              input.DueDate.String(),
			},
		}); err != nil {
			return err
		}
		result = &locked
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// WaiveCampaignObligation records an append-only waiver against an active campaign obligation.
func WaiveCampaignObligation(ctx context.Context, obligation *models.CampaignObligation, actor *models.User, amount int64, reason string) (*models.CampaignObligationWaiver, error) {
	trimmed := strings.TrimSpace(reason)
	if trimmed == "" {
		return nil, errors.New("a waiver reason is required")
	}
	if amount < 1 {
		return nil, errors.New("waiver amount must be at least 1")
	}

	var result *models.CampaignObligationWaiver
	err := db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := model.Query[models.CampaignObligation]().WhereEq("id", obligation.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		campaign, err := model.Query[models.Campaign]().WhereEq("id", locked.CampaignID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if campaign.Status != enums.CampaignStatusActive {
			return errors.New("waivers can only be recorded for active campaigns")
		}

		remaining, err := ObligationRemainingAmount(ctx, &locked)
		if err != nil {
			return err
		}
		if amount > remaining {
			return fmt.Errorf("waiver amount cannot exceed the remaining balance (%d)", remaining)
		}

		actorID := actor.ID
		waiver := models.CampaignObligationWaiver{
			FamilyID:             locked.FamilyID,
			CampaignObligationID: locked.ID,
			Amount:               amount,
			Reason:               trimmed,
			WaivedBy:             &actorID,
			RequestID:            audit.RequestID(ctx),
		}
		if err := model.Create(ctx, &waiver); err != nil {
			return err
		}

		fid := locked.FamilyID
		if _, err := audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &actorID,
			Action:        "campaign_obligation.waived",
			AuditableType: "campaign_obligation_waiver",
			AuditableID:   waiver.ID,
			After: map[string]any{
				"campaign_id":            campaign.ID,
				"campaign_obligation_id": locked.ID,
				"amount":                 amount,
				"reason":                 trimmed,
			},
		}); err != nil {
			return err
		}
		result = &waiver
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func resolveSubjects(ctx context.Context, campaign *models.Campaign, family *models.Family) ([]subject, error) {
	var config map[string]any
	if campaign.AssignmentConfig != nil {
		config = campaign.AssignmentConfig.V
	}

	if campaign.AssignmentScope == enums.CampaignAssignmentScopeHouseholds {
		q := model.Query[models.Household]().WhereEq("family_id", family.ID).WhereNull("archived_at").OrderBy("name")
		if ids := positiveIDs(config["household_ids"]); len(ids) > 0 {
			q = q.WhereIn("id", ids)
		}
		households, err := q.Get(ctx)
		if err != nil {
			return nil, err
		}
		subjects := make([]subject, 0, len(households))
		for _, h := range households {
			hid := h.ID
			subjects = append(subjects, subject{
				SubjectType: "household",
				SubjectID:   h.ID,
				HouseholdID: &hid,
				SubjectName: h.Name,
			})
		}
		return subjects, nil
	}

	q := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereNull("archived_at").
		With("user").
		OrderBy("id")
	if campaign.AssignmentScope == enums.CampaignAssignmentScopeSelectedCategories {
		ids := positiveIDs(config["category_ids"])
		if len(ids) == 0 {
			ids = []int64{-1}
		}
		q = q.WhereIn("family_category_id", ids)
	} else if campaign.AssignmentScope == enums.CampaignAssignmentScopeSelectedMembers {
		ids := positiveIDs(config["membership_ids"])
		if len(ids) == 0 {
			ids = []int64{-1}
		}
		q = q.WhereIn("id", ids)
	}

	memberships, err := q.Get(ctx)
	if err != nil {
		return nil, err
	}
	subjects := make([]subject, 0, len(memberships))
	for _, m := range memberships {
		mid := m.ID
		subjects = append(subjects, subject{
			SubjectType:        "member",
			SubjectID:          m.ID,
			FamilyMembershipID: &mid,
			SubjectName:        m.DisplayName(),
		})
	}
	return subjects, nil
}

func positiveIDs(raw any) []int64 {
	items, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]int64, 0, len(items))
	for _, item := range items {
		var id int64
		switch v := item.(type) {
		case int:
			id = int64(v)
		case int64:
			id = v
		case float64:
			id = int64(v)
		case string:
			if parsed, err := strconv.ParseInt(v, 10, 64); err == nil {
				id = parsed
			}
		}
		if id > 0 {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func dueDateForInstallment(campaign *models.Campaign, installment, installmentCount int) date.Date {
	if campaign.ScheduleType == enums.CampaignScheduleTypeOneTime || installmentCount == 1 {
		return campaign.DueDate
	}
	step := 1
	if campaign.InstallmentInterval != nil && *campaign.InstallmentInterval == "quarterly" {
		step = 3
	}
	start := campaign.StartsOn.In(time.UTC)
	months := step * (installment - 1)
	year, month, day := start.Date()
	total := int(month) - 1 + months
	ty := year + total/12
	tm := time.Month(total%12 + 1)
	lastDay := time.Date(ty, tm+1, 0, 0, 0, 0, 0, time.UTC).Day()
	if day > lastDay {
		day = lastDay
	}
	return date.Date{Year: ty, Month: tm, Day: day}
}
