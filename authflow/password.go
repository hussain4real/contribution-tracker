package authflow

import (
	"os"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/web"
)

const (
	SessionPasswordConfirmedAt  = "auth.password_confirmed_at"
	DefaultPasswordConfirmLimit = 3 * time.Hour
)

// PasswordConfirmed reports whether the current session confirmed the user's password within maxAge.
func PasswordConfirmed(r *web.Request, maxAge time.Duration) bool {
	if !r.HasSession() {
		return false
	}
	if maxAge <= 0 {
		maxAge = DefaultPasswordConfirmLimit
	}

	ts, ok := r.Session().Value[int64](SessionPasswordConfirmedAt)
	if !ok || ts <= 0 {
		return false
	}

	return date.Now(r).Sub(time.Unix(ts, 0)) <= maxAge
}

// MarkPasswordConfirmed records the current timestamp as the session's password confirmation time.
func MarkPasswordConfirmed(r *web.Request) {
	if !r.HasSession() {
		return
	}

	r.Session().Put(SessionPasswordConfirmedAt, date.Now(r).Unix())
}

// AllowRegistration reports whether public registration is enabled via ALLOW_REGISTRATION (defaults to true).
func AllowRegistration() bool {
	raw, ok := os.LookupEnv("ALLOW_REGISTRATION")
	if !ok || strings.TrimSpace(raw) == "" {
		return true
	}

	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "false", "0", "no", "off":
		return false
	default:
		return true
	}
}
