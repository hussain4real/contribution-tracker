package jobs

import (
	"context"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/queue"

	"app/whatsapp"
	"app/whatsapp/assistant"
)

type ProcessWhatsAppWebhook struct {
	EncryptedPayload string
	Payload          map[string]any // Jobs queued before encrypted webhooks were deployed.
}

func (ProcessWhatsAppWebhook) JobOptions() queue.Options {
	return queue.Options{Tries: 3, Backoff: []time.Duration{10 * time.Second, time.Minute}, Timeout: 85 * time.Second}
}

func (j ProcessWhatsAppWebhook) Handle(ctx context.Context) error {
	payload := j.Payload
	if j.EncryptedPayload != "" {
		var err error
		payload, err = crypt.Decrypt[map[string]any](ctx, j.EncryptedPayload)
		if err != nil {
			return err
		}
	}
	return whatsapp.ProcessWebhookPayload(ctx, payload, assistant.Handle)
}
