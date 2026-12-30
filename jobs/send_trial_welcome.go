package jobs

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	stdmail "net/mail"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/mail"
	"go.laravel.com/queue"

	"app/enums"
	"app/mails"
	"app/plans"
	"app/services"
)

// Never queue addresses or family details. The worker resolves the current verified address.
type SendTrialWelcome struct {
	FamilyID int64
	UserID   int64
}

func (j SendTrialWelcome) UniqueID() string {
	return fmt.Sprintf("%d:%d", j.FamilyID, j.UserID)
}

func (SendTrialWelcome) JobOptions() queue.Options {
	return queue.Options{UniqueFor: 15 * time.Minute, Tries: 3, Backoff: []time.Duration{time.Minute, 5 * time.Minute}}
}

type trialAdmin struct {
	FamilyID, UserID                   int64
	FamilyName, Slug, AdminName, Email string
	TrialStartedAt, TrialEndsAt        time.Time
}

var testIdentity = regexp.MustCompile("(?i)(?:^|[^a-z0-9])(?:test(?:ing)?[0-9]*|sample|demo|sandbox|qa)(?:[^a-z0-9]|$)")

func (a trialAdmin) eligible() bool {
	if !plans.NewTrialAt(a.TrialStartedAt).TrialEndsAt.Equal(a.TrialEndsAt) {
		return false
	}
	address, err := stdmail.ParseAddress(a.Email)
	if err != nil || address.Address != a.Email || address.Name != "" {
		return false
	}
	local, domain, ok := strings.Cut(strings.ToLower(a.Email), "@")
	if !ok || !strings.Contains(domain, ".") {
		return false
	}
	for _, reserved := range []string{"example", "example.com", "example.org", "example.net", "invalid", "localhost", "local", "test"} {
		if domain == reserved || strings.HasSuffix(domain, "."+reserved) {
			return false
		}
	}
	return !testIdentity.MatchString(a.FamilyName) && !testIdentity.MatchString(a.Slug) && !testIdentity.MatchString(a.AdminName) && !testIdentity.MatchString(local)
}

// Whichever prerequisite becomes true last makes the admin eligible. Starting the
// scheduler on an existing installation must not mail its historical trial cohort.
func trialAdmins(ctx context.Context) (*db.Query, error) {
	start := services.From(ctx).Config.TrialWelcomeFrom
	if start == "" {
		return nil, nil
	}
	from, err := time.Parse(time.RFC3339, start)
	if err != nil {
		return nil, errors.New("TRIAL_WELCOME_FROM must be an RFC3339 timestamp")
	}
	now := date.Now(ctx).UTC()
	if now.Before(from) {
		return nil, nil
	}
	return db.Table("family_members as m").
		Join("families as f", "f.id", "=", "m.family_id").
		Join("users as u", "u.id", "=", "m.user_id").
		Select("m.family_id", "m.user_id", "f.name as family_name", "f.slug", "u.name as admin_name", "u.email", "f.trial_started_at", "f.trial_ends_at").
		WhereEq("m.role", enums.RoleAdmin).WhereNull("m.archived_at").
		WhereNull("f.archived_at").WhereNull("f.suspended_at").WhereNull("f.platform_plan_override_id").
		WhereEq("f.subscription_status", "free").WhereLe("f.trial_started_at", now).Where("f.trial_ends_at", ">", now).
		WhereNull("u.archived_at").WhereLe("u.email_verified_at", now).
		WhereRaw("f.trial_started_at >= ? OR u.email_verified_at >= ? OR m.created_at >= ?", from.UTC(), from.UTC(), from.UTC()), nil
}

func TrialWelcomeCandidates(ctx context.Context) ([]SendTrialWelcome, error) {
	admins, err := trialAdmins(ctx)
	if err != nil || admins == nil {
		return nil, err
	}
	history := db.Table("family_trial_welcomes").WhereColumn("family_id", "=", "m.family_id").WhereColumn("user_id", "=", "m.user_id")
	rows, err := admins.WhereNotExists(history).OrderBy("m.id").Get[trialAdmin](ctx)
	if err != nil {
		return nil, err
	}
	var jobs []SendTrialWelcome
	for _, a := range rows {
		if a.eligible() {
			jobs = append(jobs, SendTrialWelcome{FamilyID: a.FamilyID, UserID: a.UserID})
		}
	}
	return jobs, nil
}

func (j SendTrialWelcome) delivery() *db.Query {
	return db.Table("family_trial_welcomes").WhereEq("family_id", j.FamilyID).WhereEq("user_id", j.UserID)
}

func (j SendTrialWelcome) Handle(ctx context.Context) error {
	var to string
	var welcome mails.TrialWelcome
	err := db.Transaction(ctx, func(ctx context.Context) error {
		admins, err := trialAdmins(ctx)
		if err != nil || admins == nil {
			return err
		}
		a, err := admins.WhereEq("m.family_id", j.FamilyID).WhereEq("m.user_id", j.UserID).LockForUpdate().First[trialAdmin](ctx)
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil || !a.eligible() {
			return err
		}
		welcome, err = mails.NewTrialWelcome(ctx, a.FamilyName, a.Slug, a.TrialEndsAt)
		if err != nil {
			return err
		}
		now := date.Now(ctx).UTC()
		n, err := db.Table("family_trial_welcomes").InsertOrIgnore(ctx, db.Values{
			"family_id": j.FamilyID, "user_id": j.UserID, "trial_started_at": a.TrialStartedAt, "status": "sending", "created_at": now, "updated_at": now,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			n, err = j.delivery().WhereEq("status", "rate_limited").Update(ctx, db.Values{"status": "sending", "updated_at": now})
			if err != nil || n == 0 {
				return err
			}
		}
		to = a.Email
		return nil
	})
	if err != nil || to == "" {
		return err
	}

	// Commit the claim before contacting the provider. A timeout or a crash after
	// acceptance must leave a hold for reconciliation, never an automatic resend.
	sendErr := mail.To(mail.Addr(to)).Send(ctx, welcome)
	now := date.Now(ctx).UTC()
	values := db.Values{"updated_at": now}
	switch {
	case sendErr == nil:
		values["status"], values["accepted_at"] = "accepted", now
	case rateLimited(sendErr):
		values["status"] = "rate_limited"
	default:
		values["status"] = "uncertain"
	}
	if _, err := j.delivery().WhereEq("status", "sending").Update(ctx, values); err != nil {
		return err
	}
	if sendErr != nil {
		return errors.New("trial welcome was not confirmed by the mailer; check the delivery record")
	}
	return nil
}

func rateLimited(err error) bool {
	status, ok := errors.AsType[*httpclient.StatusError](err)
	return ok && status.Response != nil && status.Response.Status == http.StatusTooManyRequests
}
