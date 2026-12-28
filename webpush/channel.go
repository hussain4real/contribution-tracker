package webpush

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"
	"go.laravel.com/notification"

	"app/models"
	"app/services"
)

const DefaultTTLSeconds = 86400

// Notifiable returns a user ID (or identifier) whose push_subscriptions receive Web Push messages.
type Notifiable interface {
	WebPushUserID() int64
}

type Message struct {
	Title string         `json:"title"`
	Body  string         `json:"body"`
	Icon  string         `json:"icon,omitempty"`
	Badge string         `json:"badge,omitempty"`
	Tag   string         `json:"tag,omitempty"`
	Data  map[string]any `json:"data,omitempty"`
	TTL   int            `json:"ttl,omitempty"`
}

func (m Message) Validate() error {
	if strings.TrimSpace(m.Title) == "" && strings.TrimSpace(m.Body) == "" {
		return errors.New("webpush message requires a title or body")
	}

	return nil
}

func KeysFromEnv() VAPIDKeys {
	return VAPIDKeys{
		Subject:    strings.TrimSpace(os.Getenv("VAPID_SUBJECT")),
		PublicKey:  strings.TrimSpace(os.Getenv("VAPID_PUBLIC_KEY")),
		PrivateKey: strings.TrimSpace(os.Getenv("VAPID_PRIVATE_KEY")),
	}
}

type Subscription struct {
	Endpoint string `json:"endpoint"`
	P256DH   string `json:"p256dh"`
	Auth     string `json:"auth"`
}

// SendEncrypted sends a single RFC 8291 encrypted push message to a subscription endpoint.
func SendEncrypted(ctx context.Context, sub Subscription, message Message, keys VAPIDKeys) (int, error) {
	payload, err := json.Marshal(message)
	if err != nil {
		return 0, err
	}

	encrypted, err := EncryptPayload(payload, sub.P256DH, sub.Auth)
	if err != nil {
		return 0, err
	}

	authHeader, err := BuildVAPIDHeader(sub.Endpoint, keys, date.Now(ctx).UTC())
	if err != nil {
		return 0, err
	}

	ttl := message.TTL
	if ttl <= 0 {
		ttl = DefaultTTLSeconds
	}

	resp, err := httpclient.RedactURL().
		Header("Content-Encoding", "aes128gcm").
		Header("TTL", strconv.Itoa(ttl)).
		Header("Authorization", authHeader).
		Body(encrypted, "application/octet-stream").
		Timeout(15*time.Second).
		Post(ctx, sub.Endpoint)
	if err != nil {
		return 0, err
	}

	if resp.Status >= 400 {
		return resp.Status, fmt.Errorf("webpush: push service returned HTTP %d", resp.Status)
	}

	return resp.Status, nil
}

// Channel sends Web Push notifications to all stored push_subscriptions for a user.
var Channel = notification.NewChannel("webpush", func(user *models.User) int64 {
	if user == nil {
		return 0
	}
	return user.ID
}, SendToUser)

func SendToUser(ctx context.Context, userID int64, message Message) error {
	if userID == 0 {
		return nil
	}

	cfg := services.From(ctx).Config
	keys := VAPIDKeys{
		Subject:    cfg.VAPIDSubject,
		PublicKey:  cfg.VAPIDPublicKey,
		PrivateKey: cfg.VAPIDPrivateKey,
	}
	if keys.Subject == "" || keys.PublicKey == "" || keys.PrivateKey == "" {
		slog.WarnContext(ctx, "WebPush VAPID keys are not configured; skipping push delivery")
		return nil
	}

	subs, err := model.Query[models.PushSubscription]().
		WhereEq("subscribable_type", model.MorphName[models.User]()).
		WhereEq("subscribable_id", userID).
		Get(ctx)
	if err != nil {
		return err
	}

	var firstErr error
	for _, sub := range subs {
		p256dh := ""
		if sub.PublicKey != nil {
			p256dh = *sub.PublicKey
		}
		authToken := ""
		if sub.AuthToken != nil {
			authToken = *sub.AuthToken
		}
		if p256dh == "" || authToken == "" {
			continue
		}

		status, err := SendEncrypted(ctx, Subscription{
			Endpoint: sub.Endpoint,
			P256DH:   p256dh,
			Auth:     authToken,
		}, message, keys)
		if err != nil {
			if status == 404 || status == 410 {
				_ = model.Delete(ctx, &sub)
				continue
			}
			slog.WarnContext(ctx, "WebPush delivery failed", "subscription_id", sub.ID, "error", err)
			if firstErr == nil {
				firstErr = err
			}
		}
	}

	return firstErr
}
