package platform

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/feature"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/features"
	"app/models"
)

type FeatureFlagUserOption struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type FeatureFlagItem struct {
	Key            string                  `json:"key"`
	Name           string                  `json:"name"`
	Description    string                  `json:"description"`
	Active         bool                    `json:"active"`
	Status         string                  `json:"status"`
	Scope          string                  `json:"scope"`
	ActivatedCount int                     `json:"activated_count"`
	ActivatedUsers []FeatureFlagUserOption `json:"activated_users"`
}

type FeatureFlagInput struct {
	Flag    string `json:"flag"`
	Key     string `json:"key"`
	Feature string `json:"feature"`
}

type FeatureFlagUserInput struct {
	UserID int64 `json:"user_id"`
}

func (f *FeatureFlagUserInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.UserID, rule.Required, rule.Min(1)),
	)
}

type FeatureFlagsIndexQuery struct {
	Search string `json:"search"`
}

func FeatureFlagsIndex(r *web.Request) *web.Response {
	query, _ := r.Query[FeatureFlagsIndexQuery]()

	items := make([]FeatureFlagItem, 0, len(features.Registry))
	for _, info := range features.Registry {
		summary, err := features.Summary(r, info.Flag)
		if err != nil {
			return web.Fail(err)
		}
		activatedUsers, err := loadActivatedUsersForFlag(r, info.Flag.Name())
		if err != nil {
			return web.Fail(err)
		}
		status := "inactive"
		if summary.GlobalActive {
			status = "active"
		}
		items = append(items, FeatureFlagItem{
			Key:            info.Key,
			Name:           info.Name,
			Description:    info.Description,
			Active:         summary.GlobalActive,
			Status:         status,
			Scope:          "global_and_user",
			ActivatedCount: len(activatedUsers),
			ActivatedUsers: activatedUsers,
		})
	}

	usersQ := model.Query[models.User]().
		WhereNull("archived_at").
		OrderByDesc("id").
		Limit(50)
	if search := strings.TrimSpace(query.Search); search != "" {
		pattern := containsPattern(search)
		usersQ = usersQ.WhereGroup(func(b *model.Builder[models.User]) *model.Builder[models.User] {
			return b.
				WhereRaw("LOWER(users.name) LIKE ?", pattern).
				OrWhereRaw("LOWER(users.email) LIKE ?", pattern)
		})
	}
	userRows, err := usersQ.Get(r)
	if err != nil {
		return web.Fail(err)
	}
	users := make([]FeatureFlagUserOption, 0, len(userRows))
	for _, u := range userRows {
		users = append(users, FeatureFlagUserOption{
			ID:    u.ID,
			Name:  u.Name,
			Email: u.Email,
		})
	}

	return inertia.Render("Platform/FeatureFlags", inertia.Props{
		"flags":     items,
		"users":     users,
		"scopeMode": "global_and_user",
		"scopeNote": "Feature flags support global defaults and per-user overrides. Global changes apply to everyone; per-user overrides target individual accounts.",
	})
}

func FeatureFlagsToggle(r *web.Request) *web.Response {
	info, ok := resolveFeatureFlag(r)
	if !ok {
		return web.Abort(http.StatusNotFound)
	}

	active, err := features.IsGloballyActive(r, info.Flag)
	if err != nil {
		return web.Fail(err)
	}

	if active {
		err = features.DeactivateForEveryone(r, info.Flag)
	} else {
		err = features.ActivateForEveryone(r, info.Flag)
	}
	if err != nil {
		return web.Fail(err)
	}

	state := "deactivated"
	if !active {
		state = "activated"
	}
	flashSuccess(r, `"`+info.Name+`" has been `+state+` globally.`)
	return web.Back()
}

func FeatureFlagsActivate(r *web.Request) *web.Response {
	info, ok := resolveFeatureFlag(r)
	if !ok {
		return web.Abort(http.StatusNotFound)
	}

	if err := features.ActivateForEveryone(r, info.Flag); err != nil {
		return web.Fail(err)
	}

	flashSuccess(r, `"`+info.Name+`" has been activated globally.`)
	return web.Back()
}

func FeatureFlagsDeactivate(r *web.Request) *web.Response {
	info, ok := resolveFeatureFlag(r)
	if !ok {
		return web.Abort(http.StatusNotFound)
	}

	if err := features.DeactivateForEveryone(r, info.Flag); err != nil {
		return web.Fail(err)
	}

	flashSuccess(r, `"`+info.Name+`" has been deactivated globally.`)
	return web.Back()
}

func FeatureFlagsActivateUser(r *web.Request) *web.Response {
	info, ok := resolveFeatureFlag(r)
	if !ok {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[FeatureFlagUserInput]()
	if err != nil {
		return web.Fail(err)
	}

	user, err := model.Query[models.User]().WhereEq("id", form.UserID).First(r)
	if db.IsNotFound(err) {
		return web.Invalid("user_id", "The selected user does not exist.")
	}
	if err != nil {
		return web.Fail(err)
	}

	if err := features.ActivateForUser(r, &user, info.Flag); err != nil {
		return web.Fail(err)
	}

	flashSuccess(r, `"`+info.Name+`" has been activated for `+user.Name+`.`)
	return web.Back()
}

func FeatureFlagsDeactivateUser(r *web.Request) *web.Response {
	info, ok := resolveFeatureFlag(r)
	if !ok {
		return web.Abort(http.StatusNotFound)
	}

	userID, ok := parseID(routeParam(r, "user", "id"))
	if !ok {
		return web.Abort(http.StatusNotFound)
	}

	user, err := model.Query[models.User]().WhereEq("id", userID).First(r)
	if db.IsNotFound(err) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}

	if err := features.DeactivateForUser(r, &user, info.Flag); err != nil {
		return web.Fail(err)
	}

	flashSuccess(r, `"`+info.Name+`" has been deactivated for `+user.Name+`.`)
	return web.Back()
}

func loadActivatedUsersForFlag(ctx context.Context, flagName string) ([]FeatureFlagUserOption, error) {
	cfg := config.From(ctx)
	table := cfg.Features.Table
	if table == "" {
		table = "features"
	}
	qctx := ctx
	if cfg.Features.Connection != "" {
		qctx = db.Connection(ctx, cfg.Features.Connection)
	}

	type row struct {
		Scope string `db:"scope"`
		Value string `db:"value"`
	}
	rows, err := db.Table(table).On(db.From(qctx)).
		Select("scope", "value").
		WhereEq("name", flagName).
		Where("scope", "!=", "").
		Where("scope", "!=", "__laravel_null").
		Where("scope", "!=", "__laravel_global").
		Get[row](qctx)
	if err != nil {
		return nil, err
	}

	userIDs := make([]int64, 0, len(rows))
	seen := make(map[int64]struct{}, len(rows))
	for _, row := range rows {
		trimmed := strings.TrimSpace(strings.ToLower(row.Value))
		if trimmed == "" || trimmed == "false" || trimmed == "0" || trimmed == "null" {
			continue
		}
		if id, ok := parseFeatureUserID(row.Scope); ok {
			if _, dup := seen[id]; !dup {
				seen[id] = struct{}{}
				userIDs = append(userIDs, id)
			}
		}
	}
	if len(userIDs) == 0 {
		return []FeatureFlagUserOption{}, nil
	}

	userRows, err := model.Query[models.User]().
		WhereIn("id", userIDs).
		OrderBy("name").
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]FeatureFlagUserOption, 0, len(userRows))
	for _, u := range userRows {
		out = append(out, FeatureFlagUserOption{
			ID:    u.ID,
			Name:  u.Name,
			Email: u.Email,
		})
	}
	return out, nil
}

func parseFeatureUserID(scope string) (int64, bool) {
	sample := feature.KeyOf("User", int64(0))
	if prefix, ok := strings.CutSuffix(sample, "0"); ok {
		if after, ok := strings.CutPrefix(scope, prefix); ok {
			id, err := strconv.ParseInt(after, 10, 64)
			if err == nil && id > 0 {
				return id, true
			}
		}
	}
	return 0, false
}

func resolveFeatureFlag(r *web.Request) (features.Info, bool) {
	key := routeParam(r, "flag", "key", "feature")
	if key == "" {
		input, err := r.Bind[FeatureFlagInput]()
		if err == nil {
			for _, candidate := range []string{input.Flag, input.Key, input.Feature} {
				if trimmed := strings.TrimSpace(candidate); trimmed != "" {
					key = trimmed
					break
				}
			}
		}
	}
	if key == "" {
		return features.Info{}, false
	}

	for _, info := range features.Registry {
		if info.Key == key {
			return info, true
		}
	}
	return features.Info{}, false
}
