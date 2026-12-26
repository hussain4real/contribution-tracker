package jobs

var All = []any{
	GenerateScheduledReport{},
	ProcessAutopayCharge{},
	ProcessPaystackWebhook{},
	ProcessWhatsAppWebhook{},
	PurgeArchivedFamily{},
	SendPaymentReceipt{},
	SyncPaystackSubaccount{},
}
