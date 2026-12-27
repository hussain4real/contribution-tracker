package feature_test

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	backup "github.com/spatie/laravel-backup-go"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"

	"app/mails"
	"app/tests"
)

func TestProductionPrivateStorageAndBackupsUseSeparateBuckets(t *testing.T) {
	var uploaded atomic.Bool
	r2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/familyfunds-go-production/reports/check.csv" {
			t.Errorf("unexpected storage request: %s %s", r.Method, r.URL.Path)
		}
		uploaded.Store(true)
		w.WriteHeader(http.StatusOK)
	}))
	defer r2.Close()

	client := tests.New(t, laraveltest.Env(map[string]string{
		"APP_ENV":                     "production",
		"APP_DEBUG":                   "false",
		"FILESYSTEM_DISK":             "s3",
		"AWS_BUCKET":                  "familyfunds-go-production",
		"AWS_BACKUP_BUCKET":           "familyfunds-go-production-backups",
		"AWS_ENDPOINT":                r2.URL,
		"AWS_USE_PATH_STYLE_ENDPOINT": "true",
		"AWS_DEFAULT_REGION":          "auto",
		"AWS_ACCESS_KEY_ID":           "test-only",
		"AWS_SECRET_ACCESS_KEY":       "test-only",
		"BACKUP_ARCHIVE_PASSWORD":     "test-only",
	}), laraveltest.FakeDisk("backups"))
	ctx := client.Context()
	if err := client.Disk("local").Put(ctx, "reports/check.csv", []byte("test")); err != nil {
		t.Fatal(err)
	}
	if !uploaded.Load() {
		t.Fatal("private upload did not reach the production bucket")
	}
	statuses, err := backup.From(ctx).Statuses(ctx, "")
	if err != nil || len(statuses) != 1 || statuses[0].Disk != "backups" || !statuses[0].Reachable {
		t.Fatalf("unexpected production backup destinations: %+v, %v", statuses, err)
	}
}

func TestCloudflareMailPreservesBlindCopiesAndRejectsFailedDelivery(t *testing.T) {
	client := tests.New(t)
	api := httpclienttest.New(client).
		Respond("accounts/accepted/*", httpclienttest.JSON(map[string]any{
			"success": true, "result": map[string]any{"queued": []string{"a@example.org", "b@example.org"}},
		})).
		Respond("accounts/bounced/*", httpclienttest.JSON(map[string]any{
			"success": true, "result": map[string]any{"permanent_bounces": []string{"a@example.org"}},
		})).
		Respond("accounts/unavailable/*", httpclienttest.Status(503))
	email := &mail.Email{
		From:    mail.Address{Email: "noreply@example.org", Name: "FamilyFund"},
		To:      []mail.Address{{Email: "a@example.org"}},
		BCC:     []mail.Address{{Email: "b@example.org"}},
		Subject: "Receipt",
		Text:    "Example",
	}
	transport := mails.Cloudflare{AccountID: "accepted", Token: "test-only"}
	if err := transport.Send(client.Context(), email); err != nil {
		t.Fatal(err)
	}
	api.AssertSent(func(req *httpclienttest.Request) bool {
		body := req.Data()
		raw, _ := body["mime_message"].(string)
		return req.Method == http.MethodPost &&
			req.URL == "https://api.cloudflare.com/client/v4/accounts/accepted/email/sending/send_raw" &&
			req.HasHeader("Authorization", "Bearer test-only") &&
			body["from"] == "noreply@example.org" &&
			reflect.DeepEqual(body["recipients"], []any{"a@example.org", "b@example.org"}) &&
			strings.Contains(raw, "Subject: Receipt") && !strings.Contains(raw, "b@example.org")
	})
	for _, account := range []string{"bounced", "unavailable"} {
		transport.AccountID = account
		if err := transport.Send(client.Context(), email); err == nil {
			t.Errorf("expected delivery error for %s", account)
		}
	}
}
