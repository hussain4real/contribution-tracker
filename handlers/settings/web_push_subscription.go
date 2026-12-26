package settings

import (
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type PushSubscriptionKeys struct {
	P256dh string `json:"p256dh"`
	Auth   string `json:"auth"`
}

type StoreWebPushForm struct {
	Endpoint        string               `json:"endpoint"`
	Keys            PushSubscriptionKeys `json:"keys"`
	ContentEncoding *string              `json:"contentEncoding"`
}

func (f *StoreWebPushForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Endpoint, rule.Required, rule.URL, rule.Max(500)),
		rule.Field(&f.Keys.P256dh, rule.Required),
		rule.Field(&f.Keys.Auth, rule.Required),
		rule.Field(&f.ContentEncoding, rule.Max(255)),
	)
}

type DestroyWebPushForm struct {
	Endpoint string `json:"endpoint"`
}

func (f *DestroyWebPushForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Endpoint, rule.Required, rule.URL, rule.Max(500)),
	)
}

func WebPushStore(r *web.Request) *web.Response {
	form, err := r.Validate[StoreWebPushForm]()
	if err != nil {
		return web.Fail(err)
	}

	user := r.User[models.User]()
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

	inertia.Flash(r, "success", "Browser notifications enabled.")
	r.Session().Flash("success", "Browser notifications enabled.")

	return web.Back()
}

func WebPushDestroy(r *web.Request) *web.Response {
	form, err := r.Validate[DestroyWebPushForm]()
	if err != nil {
		return web.Fail(err)
	}

	user := r.User[models.User]()
	if _, err := model.Query[models.PushSubscription]().
		WhereEq("subscribable_type", model.MorphName[models.User]()).
		WhereEq("subscribable_id", user.ID).
		WhereEq("endpoint", form.Endpoint).
		Delete(r); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "success", "Browser notifications disabled.")
	r.Session().Flash("success", "Browser notifications disabled.")

	return web.Back()
}
