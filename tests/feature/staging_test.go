package feature_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"

	backup "github.com/spatie/laravel-backup-go"
	"go.laravel.com/laraveltest"

	"app/bootstrap"
	"app/models"
	"app/reports"
	"app/tests"
)

func TestStagingProxyPreservesVisitorAndHTTPS(t *testing.T) {
	const login = "http://staging.familyfunds.app/login"
	client := tests.New(t, laraveltest.Env(map[string]string{
		"APP_ENV":         "staging",
		"APP_URL":         "https://staging.familyfunds.app",
		"TRUSTED_PROXIES": "127.0.0.1, ::1",
		"SESSION_COOKIE":  "familyfund_staging_session",
	})).WithHeader("X-Forwarded-Proto", "https").
		WithHeader("X-Forwarded-For", "203.0.113.15").
		WithHeader("X-Forwarded-Host", "other.example")

	res := client.WithIP("127.0.0.1").Get(login).AssertOK()
	if res.Request.IP() != "203.0.113.15" || res.Request.FullURL() != "https://staging.familyfunds.app/login" {
		t.Fatalf("proxied login saw %s from %s", res.Request.FullURL(), res.Request.IP())
	}
	if cookie := res.Cookie("familyfund_staging_session"); cookie == nil || !cookie.Secure {
		t.Fatal("proxied HTTPS login must issue a secure session cookie")
	}

	direct := client.WithIP("192.0.2.1").Get(login).AssertOK()
	if direct.Request.IP() != "192.0.2.1" || direct.Request.IsSecure() {
		t.Fatal("a direct connection must not override the visitor IP or scheme")
	}
}

func TestStagingPrivateStorageAndBackupsUseR2(t *testing.T) {
	var uploaded atomic.Bool
	r2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/familyfunds-go-staging/reports/check.csv" {
			t.Errorf("unexpected storage request: %s %s", r.Method, r.URL.Path)
		}
		uploaded.Store(true)
		w.WriteHeader(http.StatusOK)
	}))
	defer r2.Close()

	client := tests.New(t, laraveltest.Env(map[string]string{
		"APP_ENV":                     "staging",
		"FILESYSTEM_DISK":             "s3",
		"AWS_BUCKET":                  "familyfunds-go-staging",
		"AWS_ENDPOINT":                r2.URL,
		"AWS_USE_PATH_STYLE_ENDPOINT": "true",
		"AWS_DEFAULT_REGION":          "auto",
		"AWS_ACCESS_KEY_ID":           "test-only",
		"AWS_SECRET_ACCESS_KEY":       "test-only",
		"BACKUP_NAME":                 "familyfund-staging",
		"BACKUP_ARCHIVE_PASSWORD":     "test-only",
	}), laraveltest.FakeDisk("s3"))
	ctx := client.Context()
	if err := client.Disk("local").Put(ctx, "reports/check.csv", []byte("test")); err != nil {
		t.Fatal(err)
	}
	if !uploaded.Load() {
		t.Fatal("private upload did not reach R2")
	}
	statuses, err := backup.From(ctx).Statuses(ctx, "")
	if err != nil || len(statuses) != 1 || statuses[0].Disk != "s3" || !statuses[0].Reachable {
		t.Fatalf("expected only the staging S3 backup destination, got %+v, %v", statuses, err)
	}
}

func TestStagingChromiumReport(t *testing.T) {
	chrome := os.Getenv("STAGING_TEST_CHROMIUM")
	if chrome == "" && os.Getenv("GITHUB_ACTIONS") == "true" {
		var err error
		chrome, err = exec.LookPath("google-chrome")
		if err != nil {
			t.Fatal("the CI runner must have Chrome for PDF reports:", err)
		}
	}
	if chrome == "" {
		t.Skip("set STAGING_TEST_CHROMIUM to exercise the installed browser")
	}
	client := laraveltest.New(t, bootstrap.Options(), laraveltest.Env(map[string]string{
		"DATABASE_URL":                  "sqlite::memory:",
		"LARAVEL_PDF_DRIVER":            "chrome",
		"LARAVEL_PDF_CHROME_BINARY":     chrome,
		"LARAVEL_PDF_CHROME_NO_SANDBOX": "false",
	}))
	body, err := reports.NewReportArtifactService().RenderPDF(client.Context(),
		&models.Family{Name: "Staging", Currency: "NGN"},
		reports.ReportData{Title: "Staging PDF check"})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(body, []byte("%PDF-")) {
		t.Fatal("expected a PDF report")
	}
}

func TestStagingRejectsUnencryptedBackups(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"APP_ENV":                 "staging",
		"AWS_BUCKET":              "familyfunds-go-staging",
		"BACKUP_ARCHIVE_PASSWORD": "",
	}), laraveltest.FakeDisk("s3"))
	ctx := client.Context()
	if _, err := backup.From(ctx).Disk(ctx, "", "s3"); err == nil || !strings.Contains(err.Error(), "BACKUP_ARCHIVE_PASSWORD") {
		t.Fatalf("expected missing backup password error, got %v", err)
	}
}
