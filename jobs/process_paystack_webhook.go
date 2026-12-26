package jobs

import (
	"context"

	"app/paystack"
)

type ProcessPaystackWebhook struct {
	Payload map[string]any
}

func (j ProcessPaystackWebhook) Handle(ctx context.Context) error {
	processor := paystack.NewWebhookProcessor(paystack.NewContributionSettlementService(nil))
	return processor.Process(ctx, j.Payload)
}
