package platform

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

const (
	impersonatingSessionKey = "impersonating_from"
	defaultPageSize         = 20
)

func routeParam(r *web.Request, names ...string) string {
	for _, name := range names {
		if value := strings.TrimSpace(r.PathValue(name)); value != "" {
			return value
		}
	}
	return ""
}

func parseID(raw string) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func parseOptionalInt64(raw string) (*int64, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, true
	}
	id, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil || id <= 0 {
		return nil, false
	}
	return &id, true
}

func pullSessionInt64(r *web.Request, key string) (int64, bool) {
	if !r.HasSession() || !r.Session().Has(key) {
		return 0, false
	}
	raw := r.Session().Get(key)
	r.Session().Forget(key)

	switch v := raw.(type) {
	case int64:
		if v > 0 {
			return v, true
		}
	case int:
		if v > 0 {
			return int64(v), true
		}
	case float64:
		if v > 0 && v == float64(int64(v)) {
			return int64(v), true
		}
	case string:
		return parseID(v)
	}
	return 0, false
}

func boolQueryFilter(raw string) *bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "active":
		v := true
		return &v
	case "0", "false", "no", "inactive", "archived":
		v := false
		return &v
	default:
		return nil
	}
}

func flashSuccess(r *web.Request, message string) {
	inertia.Flash(r, "success", message)
	if r.HasSession() {
		r.Session().Flash("success", message)
	}
}

func flashError(r *web.Request, message string) {
	inertia.Flash(r, "error", message)
	if r.HasSession() {
		r.Session().Flash("error", message)
	}
}

func formatNaira(amount int64) string {
	return "₦" + formatWithCommas(amount)
}

func formatCurrencyAmount(amount int64, currency string) string {
	c := strings.TrimSpace(currency)
	switch c {
	case "", "NGN", "₦":
		return "₦" + formatWithCommas(amount)
	default:
		return c + " " + formatWithCommas(amount)
	}
}

func formatWithCommas(n int64) string {
	negative := n < 0
	if negative {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		if negative {
			return "-" + s
		}
		return s
	}

	var b strings.Builder
	if negative {
		b.WriteByte('-')
	}
	lead := len(s) % 3
	if lead > 0 {
		b.WriteString(s[:lead])
		b.WriteByte(',')
	}
	for i := lead; i < len(s); i += 3 {
		if i > lead {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

func formatCostNanoUSD(nanoUSD *int64) string {
	if nanoUSD == nil {
		return "—"
	}
	if *nanoUSD == 0 {
		return "$0.00"
	}
	if *nanoUSD < 1000 {
		return "< $0.000001"
	}
	return fmt.Sprintf("$%.6f", float64(*nanoUSD)/1_000_000_000)
}

func maskPhone(phone *string) string {
	if phone == nil {
		return ""
	}
	s := *phone
	runes := []rune(s)
	if len(runes) <= 4 {
		return s
	}
	return "•••• " + string(runes[len(runes)-4:])
}

func headline(raw *string, fallback string) string {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return fallback
	}
	parts := strings.FieldsFunc(*raw, func(r rune) bool {
		return r == '_' || r == '-' || r == ' '
	})
	for i, part := range parts {
		if part == "" {
			continue
		}
		parts[i] = strings.ToUpper(part[:1]) + strings.ToLower(part[1:])
	}
	return strings.Join(parts, " ")
}

func containsPattern(raw string) string {
	return "%" + strings.ToLower(strings.TrimSpace(raw)) + "%"
}

func forbiddenError(message string) *web.Response {
	return web.Fail(&web.Error{
		Status:  http.StatusForbidden,
		Message: message,
	})
}
