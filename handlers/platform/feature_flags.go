package platform

import (
	"net/http"
	"strings"

	"go.laravel.com/feature"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/features"
)

type FeatureFlagItem struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Active      bool   `json:"active"`
	Status      string `json:"status"`
	Scope       string `json:"scope"`
}

type FeatureFlagInput struct {
	Flag    string `json:"flag"`
	Key     string `json:"key"`
	Feature string `json:"feature"`
}

func FeatureFlagsIndex(r *web.Request) *web.Response {
	items := make([]FeatureFlagItem, 0, len(features.Registry))
	for _, info := range features.Registry {
		val, err := feature.For(feature.Global{}).ValueOf(r, info.Flag)
		if err != nil {
			return web.Fail(err)
		}
		active := isFeatureActive(val)
		status := "inactive"
		if active {
			status = "active"
		}
		items = append(items, FeatureFlagItem{
			Key:         info.Key,
			Name:        info.Name,
			Description: info.Description,
			Active:      active,
			Status:      status,
			Scope:       "global",
		})
	}

	return inertia.Render("Platform/FeatureFlags", inertia.Props{
		"flags":     items,
		"scopeMode": "global",
		"scopeNote": "Feature flags in this deployment are scoped globally (feature.Global). Changes take effect immediately for all workspaces.",
	})
}

func FeatureFlagsToggle(r *web.Request) *web.Response {
	info, ok := resolveFeatureFlag(r)
	if !ok {
		return web.Abort(http.StatusNotFound)
	}

	val, err := feature.For(feature.Global{}).ValueOf(r, info.Flag)
	if err != nil {
		return web.Fail(err)
	}

	next := !isFeatureActive(val)
	if err := feature.For(feature.Global{}).Set(r, info.Flag, next); err != nil {
		return web.Fail(err)
	}

	state := "deactivated"
	if next {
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

	if err := feature.For(feature.Global{}).Set(r, info.Flag, true); err != nil {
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

	if err := feature.For(feature.Global{}).Set(r, info.Flag, false); err != nil {
		return web.Fail(err)
	}

	flashSuccess(r, `"`+info.Name+`" has been deactivated globally.`)
	return web.Back()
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

func isFeatureActive(val any) bool {
	active, ok := val.(bool)
	return ok && active
}
