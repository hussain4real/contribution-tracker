package jobs

import (
	"context"

	"app/whatsapp"
)

type ProcessWhatsAppWebhook struct {
	Payload map[string]any
}

func (j ProcessWhatsAppWebhook) Handle(ctx context.Context) error {
	return whatsapp.ProcessWebhookPayload(ctx, j.Payload)
}
