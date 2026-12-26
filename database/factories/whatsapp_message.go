package factories

import (
	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/models"
)

var WhatsAppMessage = factory.New(func(fake *factory.Faker) models.WhatsAppMessage {
	waID := "wamid." + fake.Unique().Alphanumeric(16)
	from := "1038448572690931"
	to := fake.PhoneNumber()
	template := "contribution_reminder"
	payload := db.NewJSON(map[string]any{"messaging_product": "whatsapp"})
	now := fake.Now()

	return models.WhatsAppMessage{
		WAMessageID:  &waID,
		Direction:    models.WhatsAppDirectionOutbound,
		From:         &from,
		To:           &to,
		Type:         "template",
		TemplateName: &template,
		Payload:      &payload,
		Status:       "sent",
		WATimestamp:  &now,
	}
})

func InboundWhatsAppMessage(fake *factory.Faker, m *models.WhatsAppMessage) {
	from := fake.PhoneNumber()
	to := "1038448572690931"
	body := fake.Sentence()

	m.Direction = models.WhatsAppDirectionInbound
	m.From = &from
	m.To = &to
	m.Type = "text"
	m.Body = &body
	m.TemplateName = nil
	m.Status = "received"
}
