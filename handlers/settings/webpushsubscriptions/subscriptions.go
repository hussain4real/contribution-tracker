package webpushsubscriptions

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/services"
)

func publicKey(r *web.Request) string {
	cfg := services.From(r).Config
	if cfg.VAPIDSubject == "" || cfg.VAPIDPrivateKey == "" {
		return ""
	}
	return cfg.VAPIDPublicKey
}

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	key := publicKey(r)
	ids := []string{}
	if key != "" {
		endpoints, err := models.RegisteredPushDevices(user.ID).Pluck[string](r, "endpoint")
		if err != nil {
			return web.Fail(err)
		}

		// A browser can match its own endpoint without learning other devices’ push URLs.
		for _, endpoint := range endpoints {
			digest := sha256.Sum256([]byte(endpoint))
			ids = append(ids, hex.EncodeToString(digest[:]))
		}
	}

	return web.JSON(map[string]any{
		"userId":      user.ID,
		"publicKey":   key,
		"endpointIds": ids,
	}).WithHeader("Cache-Control", "private, no-store")
}

type Keys struct {
	P256dh string `json:"p256dh"`
	Auth   string `json:"auth"`
}

type StoreForm struct {
	UserID          *int64  `json:"userId"`
	Endpoint        string  `json:"endpoint"`
	Keys            Keys    `json:"keys"`
	ContentEncoding *string `json:"contentEncoding"`
}

func (f *StoreForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Endpoint, rule.Required, rule.URL, rule.Max(500)),
		rule.Field(&f.Keys.P256dh, rule.Required),
		rule.Field(&f.Keys.Auth, rule.Required),
		rule.Field(&f.ContentEncoding, rule.Max(255)),
	)
}

type DestroyForm struct {
	UserID   *int64 `json:"userId"`
	Endpoint string `json:"endpoint"`
}

func (f *DestroyForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Endpoint, rule.Required, rule.URL, rule.Max(500)),
	)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[StoreForm]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	if form.UserID != nil && *form.UserID != user.ID {
		return web.Abort(http.StatusConflict)
	}
	if publicKey(r) == "" {
		return web.Abort(http.StatusServiceUnavailable)
	}
	morph := model.MorphName[models.User]()

	if _, _, err := model.UpdateOrCreate[models.PushSubscription](
		r,
		db.Values{"endpoint": form.Endpoint},
		db.Values{
			"subscribable_type": morph,
			"subscribable_id":   user.ID,
			"public_key":        form.Keys.P256dh,
			"auth_token":        form.Keys.Auth,
			"content_encoding":  form.ContentEncoding,
		},
	); err != nil {
		return web.Fail(err)
	}

	if r.ExpectsJSON() {
		return web.NoContent()
	}

	inertia.Flash(r, "success", "Browser notifications enabled.")
	r.Session().Flash("success", "Browser notifications enabled.")

	return web.Back()
}

func Destroy(r *web.Request) *web.Response {
	form, err := r.Validate[DestroyForm]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	if form.UserID != nil && *form.UserID != user.ID {
		return web.Abort(http.StatusConflict)
	}
	deleted, err := model.Query[models.PushSubscription]().
		WhereEq("subscribable_type", model.MorphName[models.User]()).
		WhereEq("subscribable_id", user.ID).
		WhereEq("endpoint", form.Endpoint).
		Delete(r)
	if err != nil {
		return web.Fail(err)
	}

	if r.ExpectsJSON() {
		if deleted == 0 {
			return web.Abort(http.StatusConflict)
		}
		return web.NoContent()
	}

	inertia.Flash(r, "success", "Browser notifications disabled.")
	r.Session().Flash("success", "Browser notifications disabled.")

	return web.Back()
}
