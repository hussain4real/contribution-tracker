package family

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/audit"
	"app/enums"
	"app/finance"
	"app/models"
)

type GoalQuery struct {
	Archived bool `json:"archived"`
}

type GoalForm struct {
	Name           string `json:"name"`
	Measure        string `json:"measure"`
	TargetAmount   int64  `json:"target_amount"`
	StartsOn       string `json:"starts_on"`
	Deadline       string `json:"deadline"`
	IdempotencyKey string `json:"idempotency_key"`
}

func (f *GoalForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Measure, rule.Required),
		rule.Field(&f.TargetAmount, rule.Required, rule.Min(1), rule.Max(999_999_999)),
		rule.Field(&f.StartsOn, rule.Required, rule.Date),
		rule.Field(&f.Deadline, rule.Required, rule.Date),
	)
}

type ArchiveGoalForm struct {
	Archived bool `json:"archived"`
}

// GoalIndex lists visual family financial goals and live progress.
func GoalIndex(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}
	canTotals, err := finance.CanViewTotals(r, user, family)
	if err != nil {
		return web.Fail(err)
	}
	if !canTotals {
		return web.Abort(http.StatusForbidden)
	}

	query, err := r.Query[GoalQuery]()
	if err != nil {
		return web.Fail(err)
	}

	progress, err := finance.ListGoalProgress(r, family)
	if err != nil {
		return web.Fail(err)
	}
	if query.Archived {
		archivedGoals, err := model.Query[models.FamilyGoal]().
			WhereEq("family_id", family.ID).
			WhereNotNull("archived_at").
			OrderByDesc("id").
			Get(r)
		if err != nil {
			return web.Fail(err)
		}
		archivedProgress, err := finance.BuildGoalProgress(r, family, archivedGoals)
		if err != nil {
			return web.Fail(err)
		}
		progress = append(progress, archivedProgress...)
	}

	measures := make([]map[string]string, 0)
	for _, m := range enums.AllGoalMeasures() {
		measures = append(measures, map[string]string{"value": string(m), "label": m.Label()})
	}

	now := date.Now(r).UTC()
	endOfYear := time.Date(now.Year(), 12, 31, 0, 0, 0, 0, time.UTC).Format("2006-01-02")

	return inertia.Render("Family/Goals", inertia.Props{
		"goals":           map[string]any{"data": progress},
		"can_manage":      user.IsAdmin(),
		"show_archived":   query.Archived,
		"measures":        measures,
		"idempotencyKey":  uuid.New().String(),
		"today":           now.Format("2006-01-02"),
		"defaultDeadline": endOfYear,
	})
}

// GoalStore creates a visual family goal idempotently.
func GoalStore(r *web.Request) *web.Response {
	user, family, resp := adminFamily(r)
	if resp != nil {
		return resp
	}

	form, err := r.Validate[GoalForm]()
	if err != nil {
		return web.Fail(err)
	}
	measure := enums.GoalMeasure(form.Measure)
	if !measure.Valid() {
		return web.Invalid("measure", "Select a valid goal measure.")
	}
	startsOn, err := date.Parse(form.StartsOn)
	if err != nil {
		return web.Invalid("starts_on", "Enter a valid start date.")
	}
	deadline, err := date.Parse(form.Deadline)
	if err != nil {
		return web.Invalid("deadline", "Enter a valid deadline date.")
	}
	keyUUID := uuid.New()
	if strings.TrimSpace(form.IdempotencyKey) != "" {
		parsed, err := uuid.Parse(strings.TrimSpace(form.IdempotencyKey))
		if err != nil {
			return web.Invalid("idempotency_key", "Enter a valid idempotency key.")
		}
		keyUUID = parsed
	}
	name := strings.TrimSpace(form.Name)

	err = db.Transaction(r, func(ctx context.Context) error {
		if _, err := model.Query[models.Family]().WhereEq("id", family.ID).LockForUpdate().First(ctx); err != nil {
			return err
		}
		existing, err := model.Query[models.FamilyGoal]().
			WhereEq("family_id", family.ID).
			WhereEq("idempotency_key", keyUUID.String()).
			First(ctx)
		if err == nil {
			createdMatch := existing.CreatedBy != nil && *existing.CreatedBy == user.ID
			if !createdMatch || existing.Name != name || existing.Measure != measure ||
				existing.TargetAmount != form.TargetAmount ||
				existing.StartsOn.String() != startsOn.String() ||
				existing.Deadline.String() != deadline.String() {
				return errIdempotencyConflict
			}
			return nil
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		uid := user.ID
		goal := models.FamilyGoal{
			FamilyID:       family.ID,
			CreatedBy:      &uid,
			Name:           name,
			Measure:        measure,
			TargetAmount:   form.TargetAmount,
			StartsOn:       startsOn,
			Deadline:       deadline,
			IdempotencyKey: keyUUID,
		}
		if err := model.Create(ctx, &goal); err != nil {
			return err
		}
		fid := family.ID
		_, err = audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &uid,
			Action:        "family.goal_created",
			AuditableType: "family_goal",
			AuditableID:   goal.ID,
			After: map[string]any{
				"name":          name,
				"measure":       string(measure),
				"target_amount": form.TargetAmount,
				"starts_on":     startsOn.String(),
				"deadline":      deadline.String(),
			},
		})
		return err
	})
	if errors.Is(err, errIdempotencyConflict) {
		return web.Invalid("idempotency_key", "This goal request was already used. Check your goals before starting a new one.")
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", "Visual goal created. Progress follows the existing family ledger.")
}

// GoalUpdate modifies an existing family goal.
func GoalUpdate(r *web.Request) *web.Response {
	user, family, resp := adminFamily(r)
	if resp != nil {
		return resp
	}

	goal, err := model.FromRoute[models.FamilyGoal](r, "family_goal")
	if err != nil {
		return web.Fail(err)
	}
	if goal.FamilyID != family.ID {
		return web.Abort(http.StatusForbidden)
	}

	form, err := r.Validate[GoalForm]()
	if err != nil {
		return web.Fail(err)
	}
	measure := enums.GoalMeasure(form.Measure)
	if !measure.Valid() {
		return web.Invalid("measure", "Select a valid goal measure.")
	}
	startsOn, err := date.Parse(form.StartsOn)
	if err != nil {
		return web.Invalid("starts_on", "Enter a valid start date.")
	}
	deadline, err := date.Parse(form.Deadline)
	if err != nil {
		return web.Invalid("deadline", "Enter a valid deadline date.")
	}
	name := strings.TrimSpace(form.Name)

	err = db.Transaction(r, func(ctx context.Context) error {
		locked, err := model.Query[models.FamilyGoal]().WhereEq("id", goal.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		before := map[string]any{
			"name":          locked.Name,
			"measure":       string(locked.Measure),
			"target_amount": locked.TargetAmount,
			"starts_on":     locked.StartsOn.String(),
			"deadline":      locked.Deadline.String(),
		}
		if err := model.Update(ctx, &locked, db.Values{
			"name":          name,
			"measure":       measure,
			"target_amount": form.TargetAmount,
			"starts_on":     startsOn,
			"deadline":      deadline,
			"updated_at":    date.Now(ctx),
		}); err != nil {
			return err
		}
		fid, uid := family.ID, user.ID
		_, err = audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &uid,
			Action:        "family.goal_updated",
			AuditableType: "family_goal",
			AuditableID:   locked.ID,
			Before:        before,
			After: map[string]any{
				"name":          name,
				"measure":       string(measure),
				"target_amount": form.TargetAmount,
				"starts_on":     startsOn.String(),
				"deadline":      deadline.String(),
			},
		})
		return err
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", "Visual goal updated.")
}

// GoalArchive toggles archive visibility on a family goal.
func GoalArchive(r *web.Request) *web.Response {
	user, family, resp := adminFamily(r)
	if resp != nil {
		return resp
	}

	goal, err := model.FromRoute[models.FamilyGoal](r, "family_goal")
	if err != nil {
		return web.Fail(err)
	}
	if goal.FamilyID != family.ID {
		return web.Abort(http.StatusForbidden)
	}

	form, err := r.Validate[ArchiveGoalForm]()
	if err != nil {
		return web.Fail(err)
	}

	err = db.Transaction(r, func(ctx context.Context) error {
		locked, err := model.Query[models.FamilyGoal]().WhereEq("id", goal.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if (locked.ArchivedAt != nil) == form.Archived {
			return nil
		}
		var archivedAt any
		action := "family.goal_restored"
		if form.Archived {
			archivedAt = date.Now(ctx)
			action = "family.goal_archived"
		}
		if err := model.Update(ctx, &locked, db.Values{
			"archived_at": archivedAt,
			"updated_at":  date.Now(ctx),
		}); err != nil {
			return err
		}
		fid, uid := family.ID, user.ID
		_, err = audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &uid,
			Action:        action,
			AuditableType: "family_goal",
			AuditableID:   locked.ID,
		})
		return err
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", "Goal visibility updated.")
}

var errIdempotencyConflict = errors.New("idempotency conflict")
