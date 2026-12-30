package feature_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/enums"
	"app/jobs"
	"app/mails"
	"app/models"
	"app/plans"
	"app/tests"
)

func trialClient(t *testing.T, options ...laraveltest.Option) *laraveltest.Client {
	t.Helper()
	c := tests.New(t, append([]laraveltest.Option{laraveltest.Env(map[string]string{
		"APP_URL":            "https://trial-preview.example.test",
		"TRIAL_WELCOME_FROM": "2026-08-30T00:00:00Z",
		"MAIL_FROM_ADDRESS":  "noreply@example.test",
	})}, options...)...)
	c.TravelTo(time.Date(2026, 8, 31, 11, 0, 0, 0, time.UTC))
	return c
}

func trialFixture(t *testing.T, c *laraveltest.Client) (models.Family, models.User, *models.FamilyMembership) {
	t.Helper()
	f := createFamily(t, c, familyOpts{status: "free", name: "A & B <b>Family</b>", slug: "a-b-family"})
	u, m := createUser(t, c, userOpts{family: &f, role: enums.RoleAdmin, email: "officer@capture.familyfunds.app", verified: boolPtr(false)})
	return f, u, m
}

func startTrial(t *testing.T, c *laraveltest.Client, f *models.Family) {
	t.Helper()
	trial := plans.NewTrial(c.Context())
	if err := model.Update(c.Context(), f, db.Values{"trial_started_at": trial.TrialStartedAt, "trial_ends_at": trial.TrialEndsAt}); err != nil {
		t.Fatal(err)
	}
}

func verifyTrialAdmin(t *testing.T, c *laraveltest.Client, u *models.User) {
	t.Helper()
	if err := model.Update(c.Context(), u, db.Values{"email_verified_at": c.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
}

func TestTrialWelcomeWaitsForBothEventsAndSendsOnce(t *testing.T) {
	for _, order := range []string{"email first", "trial first"} {
		t.Run(order, func(t *testing.T) {
			c := trialClient(t)
			emails := mailtest.New(c)
			q := queuetest.New(c)
			f, u, _ := trialFixture(t, c)
			if order == "email first" {
				verifyTrialAdmin(t, c, &u)
			} else {
				startTrial(t, c, &f)
			}
			c.Command("trials:dispatch-welcomes").AssertSuccessful()
			q.AssertNotPushed[jobs.SendTrialWelcome]()
			c.Travel(time.Hour)
			if order == "email first" {
				startTrial(t, c, &f)
			} else {
				verifyTrialAdmin(t, c, &u)
			}
			c.Command("trials:dispatch-welcomes --dry-run").AssertSuccessful()
			q.AssertNotPushed[jobs.SendTrialWelcome]()
			c.Command("trials:dispatch-welcomes").AssertSuccessful()
			q.AssertPushedTimes[jobs.SendTrialWelcome](1)
			job := q.Pushed[jobs.SendTrialWelcome]()[0].Job
			if job.UserID != u.ID || job.FamilyID != f.ID {
				t.Fatal("wrong recipient")
			}
			emails.AssertNothingSent()
			for range 2 {
				if err := job.Handle(c.Context()); err != nil {
					t.Fatal(err)
				}
			}
			c.AssertDatabaseCount("family_trial_welcomes", 1).AssertDatabaseHas("family_trial_welcomes", db.Values{"family_id": f.ID, "user_id": u.ID, "status": "accepted"})
			emails.AssertSentTimes[mails.TrialWelcome](1)
			emails.AssertSent(func(m mails.TrialWelcome, e *mail.Email) bool {
				if len(e.To) != 1 || !e.HasTo(u.Email) || len(e.CC)+len(e.BCC) > 0 || e.Subject != "Your six-month Family plan upgrade is active" {
					return false
				}
				for _, body := range []string{e.HTML, e.Text} {
					for _, needle := range []string{"28 February 2027", "Six months on us.", "25 members", "100 AI requests", "100 WhatsApp messages", "unlink", "Send code", "Get a link code", "No automatic charge", "https://trial-preview.example.test/f/a-b-family/get-started", "https://trial-preview.example.test/f/a-b-family/family/settings", "https://trial-preview.example.test/f/a-b-family/family/invitations", "https://trial-preview.example.test/settings/profile"} {
						if !strings.Contains(body, needle) {
							t.Errorf("missing %q", needle)
						}
					}
					if strings.Contains(body, "30 days") || strings.Contains(body, "https://familyfunds.app/") || strings.Contains(body, "ZgotmplZ") {
						t.Fatal("stale or unsafe mail")
					}
				}
				return strings.Contains(e.HTML, "A &amp; B &lt;b&gt;Family&lt;/b&gt;") && !strings.Contains(e.HTML, "<b>Family</b>") && strings.Contains(e.Text, f.Name)
			})
			if err := model.Update(c.Context(), &u, db.Values{"email": "updated@capture.familyfunds.app", "email_verified_at": nil}); err != nil {
				t.Fatal(err)
			}
			verifyTrialAdmin(t, c, &u)
			c.Command("trials:dispatch-welcomes").AssertSuccessful()
			q.AssertPushedTimes[jobs.SendTrialWelcome](1)
			if err := job.Handle(c.Context()); err != nil {
				t.Fatal(err)
			}
			emails.AssertSentTimes[mails.TrialWelcome](1)
		})
	}
}

func TestTrialWelcomeEligibilityIsRecheckedByWorker(t *testing.T) {
	for _, change := range []string{"member", "suspended", "archived family", "archived membership", "archived user", "expired", "future", "short trial", "paid", "email changed", "demo", "sample address", "reserved domain", "override"} {
		t.Run(change, func(t *testing.T) {
			c := trialClient(t)
			emails := mailtest.New(c)
			q := queuetest.New(c)
			f, u, m := trialFixture(t, c)
			startTrial(t, c, &f)
			verifyTrialAdmin(t, c, &u)
			c.Command("trials:dispatch-welcomes").AssertSuccessful()
			q.AssertPushedTimes[jobs.SendTrialWelcome](1)
			now := c.Now().UTC()
			ctx := c.Context()
			var err error
			switch change {
			case "member":
				err = model.Update(ctx, m, db.Values{"role": enums.RoleMember})
			case "suspended":
				err = model.Update(ctx, &f, db.Values{"suspended_at": now})
			case "archived family":
				err = model.Update(ctx, &f, db.Values{"archived_at": now})
			case "archived membership":
				err = model.Update(ctx, m, db.Values{"archived_at": now})
			case "archived user":
				err = model.Update(ctx, &u, db.Values{"archived_at": now})
			case "expired":
				c.TravelTo(plans.NewTrialAt(now).TrialEndsAt)
			case "future":
				trial := plans.NewTrialAt(now.Add(time.Hour))
				err = model.Update(ctx, &f, db.Values{"trial_started_at": trial.TrialStartedAt, "trial_ends_at": trial.TrialEndsAt})
			case "short trial":
				err = model.Update(ctx, &f, db.Values{"trial_ends_at": now.Add(24 * time.Hour)})
			case "paid":
				err = model.Update(ctx, &f, db.Values{"subscription_status": "active"})
			case "email changed":
				err = model.Update(ctx, &u, db.Values{"email": "other@capture.familyfunds.app", "email_verified_at": nil})
			case "demo":
				err = model.Update(ctx, &f, db.Values{"name": "Demo Family"})
			case "sample address":
				err = model.Update(ctx, &u, db.Values{"email": "admin+test@capture.familyfunds.app"})
			case "reserved domain":
				err = model.Update(ctx, &u, db.Values{"email": "ordinary@example.org"})
			case "override":
				err = model.Update(ctx, &f, db.Values{"platform_plan_override_id": createFamilyPlan(t, c).ID})
			}
			if err != nil {
				t.Fatal(err)
			}
			job := q.Pushed[jobs.SendTrialWelcome]()[0].Job
			if err := job.Handle(ctx); err != nil {
				t.Fatal(err)
			}
			c.Command("trials:dispatch-welcomes").AssertSuccessful()
			q.AssertPushedTimes[jobs.SendTrialWelcome](1)
			c.AssertDatabaseCount("family_trial_welcomes", 0)
			emails.AssertNothingSent()
			if change == "email changed" {
				verifyTrialAdmin(t, c, &u)
				if err := job.Handle(ctx); err != nil {
					t.Fatal(err)
				}
				emails.AssertSent(func(m mails.TrialWelcome, e *mail.Email) bool { return e.HasTo("other@capture.familyfunds.app") })
			}
		})
	}
}

func TestTrialWelcomeUsesCurrentVerificationAndSignedLinkReplayDoesNotResend(t *testing.T) {
	c := trialClient(t)
	emails := mailtest.New(c)
	f, u, _ := trialFixture(t, c)
	startTrial(t, c, &f)
	c.ActingAs(&u).Post("/email/verification-notification", nil)
	sent := emails.Queued[auth.VerificationEmail]()
	if len(sent) != 1 {
		t.Fatal("expected a verification email")
	}
	parsed, err := url.Parse(sent[0].Mailable.URL)
	if err != nil || parsed.Host == "" {
		t.Fatal("missing verification link")
	}
	for range 2 {
		c.ActingAs(&u).WithoutRedirects().Get(parsed.RequestURI()).AssertStatus(302)
		c.Command("trials:dispatch-welcomes").AssertSuccessful()
	}
	emails.AssertSentTimes[mails.TrialWelcome](1)
}

func TestTrialWelcomeRecordedDeliveriesAndHistoricalTrialsAreNotRequeued(t *testing.T) {
	for _, state := range []string{"disabled", "old", "manual", "sending", "uncertain", "accepted", "rate_limited", "future rollout"} {
		t.Run(state, func(t *testing.T) {
			settings := map[string]string{}
			if state == "disabled" {
				settings["TRIAL_WELCOME_FROM"] = ""
			}
			if state == "future rollout" {
				settings["TRIAL_WELCOME_FROM"] = "2028-01-01T00:00:00Z"
			}
			c := trialClient(t, laraveltest.Env(settings))
			emails := mailtest.New(c)
			q := queuetest.New(c)
			if state == "old" {
				c.Travel(-48 * time.Hour)
			}
			f, u, _ := trialFixture(t, c)
			startTrial(t, c, &f)
			verifyTrialAdmin(t, c, &u)
			now := c.Now().UTC()
			switch state {
			case "old":
				c.Travel(48 * time.Hour)
			case "disabled", "future rollout":
			default:
				if err := db.Table("family_trial_welcomes").Insert(c.Context(), db.Values{
					"family_id": f.ID, "user_id": u.ID, "status": state, "trial_started_at": now, "created_at": now, "updated_at": now,
				}); err != nil {
					t.Fatal(err)
				}
			}
			c.Command("trials:dispatch-welcomes").AssertSuccessful()
			q.AssertNotPushed[jobs.SendTrialWelcome]()
			if state != "rate_limited" {
				job := jobs.SendTrialWelcome{FamilyID: f.ID, UserID: u.ID}
				if err := job.Handle(c.Context()); err != nil {
					t.Fatal(err)
				}
			}
			emails.AssertNothingSent()
		})
	}
}

func TestTrialWelcomeProviderRetriesStopAtAcceptanceOrUncertainOutcome(t *testing.T) {
	for _, tc := range []struct {
		name  string
		first httpclienttest.Answer
		state string
		calls int
	}{
		{"accepted", httpclienttest.JSON(map[string]any{"success": true, "result": map[string]any{"queued": []string{"officer@capture.familyfunds.app"}}}), "accepted", 1},
		{"throttled", httpclienttest.Status(429), "accepted", 2},
		{"ambiguous", httpclienttest.Status(503), "uncertain", 1},
		{"unreadable response", httpclienttest.Status(200).WithBody([]byte("unavailable")), "uncertain", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := trialClient(t, laraveltest.Env(map[string]string{"MAIL_MAILER": "cloudflare", "CLOUDFLARE_MAIL_ACCOUNT_ID": "capture", "CLOUDFLARE_MAIL_TOKEN": "fake"}))
			api := httpclienttest.New(c).Respond("api.cloudflare.com/client/v4/accounts/capture/email/sending/send_raw", httpclienttest.NewSequence(
				tc.first, httpclienttest.JSON(map[string]any{"success": true, "result": map[string]any{"delivered": []string{"officer@capture.familyfunds.app"}}}),
			)).PreventStrayRequests()
			f, u, _ := trialFixture(t, c)
			startTrial(t, c, &f)
			verifyTrialAdmin(t, c, &u)
			job := jobs.SendTrialWelcome{FamilyID: f.ID, UserID: u.ID}
			for attempt := range 3 {
				err := job.Handle(c.Context())
				if (err != nil) != (attempt == 0 && tc.name != "accepted") {
					t.Fatalf("unexpected provider result on attempt %d: %v", attempt, err)
				}
			}
			api.AssertSentCount(tc.calls)
			c.AssertDatabaseCount("family_trial_welcomes", 1).AssertDatabaseHas("family_trial_welcomes", db.Values{"family_id": f.ID, "user_id": u.ID, "status": tc.state})
		})
	}
}

func TestTrialWelcomeIsPerFamilyAndPerVerifiedAdmin(t *testing.T) {
	c := trialClient(t)
	emails := mailtest.New(c)
	f, u, _ := trialFixture(t, c)
	startTrial(t, c, &f)
	verifyTrialAdmin(t, c, &u)
	for i, role := range []enums.Role{enums.RoleAdmin, enums.RoleMember, enums.RoleFinancialSecretary} {
		user, _ := createUser(t, c, userOpts{family: &f, role: role, email: fmt.Sprintf("participant-%d@capture.familyfunds.app", i)})
		verifyTrialAdmin(t, c, &user)
	}
	second := createFamily(t, c, familyOpts{status: "free", name: "Oak Family", slug: "oak"})
	addMembership(t, c, &second, &u, enums.RoleAdmin, nil)
	startTrial(t, c, &second)
	for range 2 {
		c.Command("trials:dispatch-welcomes").AssertSuccessful()
	}
	emails.AssertSentTimes[mails.TrialWelcome](3)
	emails.AssertSent(func(m mails.TrialWelcome, e *mail.Email) bool { return m.FamilyName == second.Name && e.HasTo(u.Email) })
	emails.AssertSent(func(m mails.TrialWelcome, e *mail.Email) bool { return m.FamilyName == f.Name && e.HasTo(u.Email) })
	emails.AssertSent(func(m mails.TrialWelcome, e *mail.Email) bool {
		return m.FamilyName == f.Name && e.HasTo("participant-0@capture.familyfunds.app")
	})
}

func TestTrialWelcomeConcurrentWorkerDuringProviderCall(t *testing.T) {
	c := trialClient(t, laraveltest.Env(map[string]string{"MAIL_MAILER": "cloudflare", "CLOUDFLARE_MAIL_ACCOUNT_ID": "capture", "CLOUDFLARE_MAIL_TOKEN": "fake"}))
	inFlight := make(chan struct{}, 2)
	release := make(chan struct{})
	api := httpclienttest.New(c).Respond("api.cloudflare.com/client/v4/accounts/capture/email/sending/send_raw", httpclienttest.AnswerFunc(func(*httpclienttest.Request) httpclienttest.Answer {
		inFlight <- struct{}{}
		select {
		case <-release:
		case <-time.After(10 * time.Second):
			return httpclienttest.Status(503)
		}
		return httpclienttest.JSON(map[string]any{"success": true, "result": map[string]any{"queued": []string{"officer@capture.familyfunds.app"}}})
	})).PreventStrayRequests()
	f, u, _ := trialFixture(t, c)
	startTrial(t, c, &f)
	verifyTrialAdmin(t, c, &u)
	job := jobs.SendTrialWelcome{FamilyID: f.ID, UserID: u.ID}
	ctx := c.Context()
	done := make(chan error, 1)
	go func() { done <- job.Handle(ctx) }()
	select {
	case <-inFlight:
	case err := <-done:
		t.Fatal("missing provider call", err)
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("provider timeout")
	}
	err := job.Handle(ctx)
	close(release)
	if first := <-done; first != nil || err != nil {
		t.Fatal(first, err)
	}
	api.AssertSentCount(1)
	c.AssertDatabaseCount("family_trial_welcomes", 1).AssertDatabaseHas("family_trial_welcomes", db.Values{"status": "accepted"})
}
