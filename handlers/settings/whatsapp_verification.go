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
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/whatsapp"
	"app/whatsapp/assistant"
)

const whatsAppOTPTTL = 10 * time.Minute

// WhatsAppCodeSender delivers a 6-digit OTP to the normalized E.164 phone number.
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

	client := services.From(r).WhatsApp
	if WhatsAppCodeSender == nil && (client == nil || client.Config().AccessToken == "" || client.Config().PhoneNumberID == "") {
		return web.Invalid("whatsapp_phone", "WhatsApp verification is currently unavailable.")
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
	} else {
		body := fmt.Sprintf("Your FamilyFund verification code is %s. It expires in 10 minutes.", code)
		res := client.SendPrivateText(r, whatsapp.NormalisePhone(form.WhatsappPhone), body, user.CurrentFamilyID)
		if !res.Success {
			_ = cache.Forget(r, key)
			return web.Invalid("whatsapp_phone", "Could not send verification code. Message FamilyFund on WhatsApp first, then try again.")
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

	now := date.Now(r).UTC()
	if err := updateWhatsAppPhone(r, user, &cached.Phone, &now); err != nil {
		return web.Fail(err)
	}

	_ = cache.Forget(r, key)

	inertia.Flash(r, "status", "whatsapp-verified")
	r.Session().Flash("status", "whatsapp-verified")

	return web.Back()
}

func WhatsAppDestroy(r *web.Request) *web.Response {
	user := r.User[models.User]()
	if err := updateWhatsAppPhone(r, user, nil, nil); err != nil {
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

func updateWhatsAppPhone(ctx context.Context, user *models.User, phone *string, verifiedAt *time.Time) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		current, err := model.Query[models.User]().WhereEq("id", user.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if phone != nil && verifiedAt != nil && current.HasVerifiedWhatsApp() &&
			whatsapp.NormalisePhone(*current.WhatsappPhone) == whatsapp.NormalisePhone(*phone) {
			// Only refresh a link that matched the previous verified owner.
			if _, err := db.Table("whatsapp_assistant_links").WhereEq("user_id", current.ID).
				WhereEq("phone", whatsapp.NormalisePhone(*phone)).WhereEq("verified_at", *current.WhatsappVerifiedAt).
				Update(ctx, db.Values{"verified_at": *verifiedAt}); err != nil {
				return err
			}
		} else if err := assistant.Disconnect(ctx, current.ID); err != nil {
			return err
		}
		return model.Update(ctx, &current, db.Values{
			"whatsapp_phone":       phone,
			"whatsapp_verified_at": verifiedAt,
		})
	})
}
