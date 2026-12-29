package jobs

import (
	"context"

	"go.laravel.com/crypt"

	"app/whatsapp"
	"app/whatsapp/assistant"
)

type ProcessWhatsAppWebhook struct {
	EncryptedPayload string
	Payload          map[string]any // Jobs queued before encrypted webhooks were deployed.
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
