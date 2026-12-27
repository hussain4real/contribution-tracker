package whatsapp

import (
	"context"
	"errors"

	"go.laravel.com/notification"

	"app/models"
)

// NewChannel builds a notification.Channel that delivers whatsapp.Message payloads
// to users with verified WhatsApp numbers via the provided client resolver.
func NewChannel(clientFn func(context.Context) *Client) notification.Channel {
	return notification.NewChannel("whatsapp", func(user *models.User) string {
		if user == nil || !user.HasVerifiedWhatsApp() {
			return ""
		}
		return NormalisePhone(*user.WhatsappPhone)
	}, func(ctx context.Context, phone string, message Message) error {
		if phone == "" {
			return nil
		}
		if err := message.Validate(); err != nil {
			return err
		}
		var client *Client
		if clientFn != nil {
			client = clientFn(ctx)
		}
		if client == nil {
			client = NewClient()
		}
		res := client.Send(ctx, phone, message, message.FamilyID, message.UserID)
		if !res.Success {
			msg := res.Error
			if msg == "" {
				msg = "WhatsApp delivery failed"
			}
			return errors.New(msg)
		}
		return nil
	})
}
