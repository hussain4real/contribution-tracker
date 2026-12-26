package family

import (
	"net/http"
	"regexp"
	"strings"

	"go.laravel.com/web"

	"app/familymw"
	"app/models"
)

var nonSlugChars = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	return strings.Trim(nonSlugChars.ReplaceAllString(strings.ToLower(strings.TrimSpace(s)), "-"), "-")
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

func adminFamily(r *web.Request) (*models.User, *models.Family, *web.Response) {
	user := models.CurrentUser(r)
	if user == nil || !user.IsAdmin() {
		return nil, nil, web.Abort(http.StatusForbidden)
	}
	family := currentFamily(r, user)
	if family == nil {
		return nil, nil, web.Abort(http.StatusForbidden)
	}
	return user, family, nil
}

func headline(s string) string {
	parts := strings.Split(strings.ReplaceAll(s, ".", " "), " ")
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}
