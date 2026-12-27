package jobs

import "app/notifications"

var All = []any{
	GenerateScheduledReport{},
	ProcessAutopayCharge{},
	ProcessPaystackWebhook{},
	ProcessWhatsAppWebhook{},
	PurgeArchivedFamily{},
	SendPaymentReceipt{},
	SyncPaystackSubaccount{},
	notifications.SendContributionReminder{},
}
