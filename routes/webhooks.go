package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/handlers/webhooks"
	paystackwebhooks "app/handlers/webhooks/paystack"
)

// Webhooks registers CSRF-exempt external webhook endpoints.
func Webhooks(route *routing.Router, cfg *config.Config) {
	route.Post("/webhooks/paystack", paystackwebhooks.Store).Name("webhooks.paystack")
	route.Get("/webhooks/whatsapp", webhooks.WhatsAppVerify).Name("webhooks.whatsapp.verify")
	route.Post("/webhooks/whatsapp", webhooks.WhatsAppHandle).Name("webhooks.whatsapp")
}
