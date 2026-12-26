package settings

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"math/big"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

const whatsAppOTPTTL = 10 * time.Minute

// WhatsAppCodeSender delivers a 6-digit OTP to the normalized E.164 phone number.
// Wire this hook from bootstrap/app.go once the Wave 2 WhatsApp service package is merged.
var WhatsAppCodeSender func(ctx context.Context, phone, code string) error

type SendWhatsAppCodeForm struct {
	WhatsappPhone string `json:"whatsapp_phone"`
}

func (f *SendWhatsAppCodeForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.WhatsappPhone,
			rule.Required,
			rule.Message(
				rule.Regex(`^\+[1-9]\d{6,14}$`),
				"Enter a valid WhatsApp number in international format (e.g. +2348012345678).",
			),
		),
	)
}

type VerifyWhatsAppCodeForm struct {
	Code string `json:"code"`
}

func (f *VerifyWhatsAppCodeForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Code, rule.Required, rule.Digits(6)),
	)
}

type cachedWhatsAppOTP struct {
	Code  string `json:"code"`
	Phone string `json:"phone"`
}

func WhatsAppSendCode(r *web.Request) *web.Response {
	form, err := r.Validate[SendWhatsAppCodeForm]()
	if err != nil {
		return web.Fail(err)
	}

	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return web.Fail(err)
	}
	code := fmt.Sprintf("%06d", 100000+n.Int64())

	user := r.User[models.User]()
	key := whatsAppOTPCacheKey(user.ID)
	if err := cache.Put(r, key, cachedWhatsAppOTP{
		Code:  code,
		Phone: form.WhatsappPhone,
	}, whatsAppOTPTTL); err != nil {
		return web.Fail(err)
	}

	if WhatsAppCodeSender != nil {
		if err := WhatsAppCodeSender(r, form.WhatsappPhone, code); err != nil {
			_ = cache.Forget(r, key)
			return web.Invalid("whatsapp_phone", "Could not send verification code. Please check the number and try again.")
		}
	}

	inertia.Flash(r, "status", "whatsapp-code-sent")
	r.Session().Flash("status", "whatsapp-code-sent")

	return web.Back()
}

func WhatsAppVerify(r *web.Request) *web.Response {
	form, err := r.Validate[VerifyWhatsAppCodeForm]()
	if err != nil {
		return web.Fail(err)
	}

	user := r.User[models.User]()
	key := whatsAppOTPCacheKey(user.ID)
	cached, ok, err := cache.Get[cachedWhatsAppOTP](r, key)
	if err != nil {
		return web.Fail(err)
	}
	if !ok || cached.Code == "" || subtle.ConstantTimeCompare([]byte(cached.Code), []byte(strings.TrimSpace(form.Code))) != 1 {
		return web.Invalid("code", "The verification code is invalid or has expired.")
	}

	now := time.Now().UTC()
	if err := model.Update(r, user, db.Values{
		"whatsapp_phone":       cached.Phone,
		"whatsapp_verified_at": now,
	}); err != nil {
		return web.Fail(err)
	}

	_ = cache.Forget(r, key)

	inertia.Flash(r, "status", "whatsapp-verified")
	r.Session().Flash("status", "whatsapp-verified")

	return web.Back()
}

func WhatsAppDestroy(r *web.Request) *web.Response {
	user := r.User[models.User]()
	if err := model.Update(r, user, db.Values{
		"whatsapp_phone":       nil,
		"whatsapp_verified_at": nil,
	}); err != nil {
		return web.Fail(err)
	}

	_ = cache.Forget(r, whatsAppOTPCacheKey(user.ID))

	inertia.Flash(r, "status", "whatsapp-removed")
	r.Session().Flash("status", "whatsapp-removed")

	return web.Back()
}

func whatsAppOTPCacheKey(userID int64) string {
	return fmt.Sprintf("whatsapp_otp:%d", userID)
}
