package jobs

import (
	"app/notifications"
	"app/whatsapp/assistant"
)

var All = []any{
	GenerateScheduledReport{},
	ProcessAutopayCharge{},
	ProcessPaystackWebhook{},
	ProcessWhatsAppWebhook{},
	PurgeArchivedFamily{},
	SendPaymentReceipt{},
	SyncPaystackSubaccount{},
	notifications.SendContributionReminder{},
	assistant.SendReminder{},
}
