package webhooks

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/jobs"
	"app/services"
	"app/whatsapp"
)

func Paystack(r *web.Request) *web.Response {
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		return web.Fail(err)
	}

	signature := r.Header.Get("X-Paystack-Signature")
	timestampedSignature := r.Header.Get("Paystack-Signature")
	authenticatedRelay, _ := r.Value("d1_authenticated_webhook_relay").(bool)

	if !services.From(r).Paystack.VerifyWebhookSignature(rawBody, signature, timestampedSignature, authenticatedRelay, date.Now(r)) {
		slog.WarnContext(r, "Paystack webhook rejected an invalid signature.")
		return web.JSON(map[string]string{"message": "Invalid signature"}).WithStatus(http.StatusForbidden)
	}

	var payload map[string]any
	if len(rawBody) > 0 {
		if err := json.Unmarshal(rawBody, &payload); err != nil {
			return web.JSON(map[string]string{"message": "Invalid JSON payload"}).WithStatus(http.StatusBadRequest)
		}
	}
	if payload == nil {
		payload = map[string]any{}
	}

	if _, err := queue.Dispatch(r, jobs.ProcessPaystackWebhook{Payload: payload}); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]string{"message": "Accepted"}).WithStatus(http.StatusAccepted)
}

func WhatsAppVerify(r *web.Request) *web.Response {
	// Meta sends dotted query parameter names (hub.mode, hub.verify_token, hub.challenge),
	// which go.laravel.com/validation rejects in struct json tags as dot-path syntax.
	query := r.URL.Query()
	mode := query.Get("hub.mode")
	if mode == "" {
		mode = query.Get("hub_mode")
	}
	token := query.Get("hub.verify_token")
	if token == "" {
		token = query.Get("hub_verify_token")
	}
	challenge := query.Get("hub.challenge")
	if challenge == "" {
		challenge = query.Get("hub_challenge")
	}

	expectedToken := services.From(r).WhatsApp.Config().WebhookVerifyToken
	if mode == "subscribe" && expectedToken != "" && token != "" &&
		subtle.ConstantTimeCompare([]byte(expectedToken), []byte(token)) == 1 {
		return web.Text(challenge).WithStatus(http.StatusOK)
	}

	slog.WarnContext(r, "WhatsApp webhook verification failed", "mode", mode, "token_present", token != "")
	return web.Text("Forbidden").WithStatus(http.StatusForbidden)
}

func WhatsAppHandle(r *web.Request) *web.Response {
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		return web.Fail(err)
	}

	appSecret := services.From(r).WhatsApp.Config().AppSecret
	signatureHeader := r.Header.Get("X-Hub-Signature-256")
	if appSecret == "" {
		appEnv := config.From(r).App.Env
		if appEnv != config.Local && appEnv != config.Testing {
			slog.ErrorContext(r, "WhatsApp app_secret is not configured — rejecting webhook in non-local environment.")
			return web.JSON(map[string]string{"message": "Webhook verification not configured"}).WithStatus(http.StatusForbidden)
		}
	} else if !whatsapp.VerifyWebhookSignature(rawBody, signatureHeader, appSecret) {
		slog.WarnContext(r, "WhatsApp webhook: invalid signature")
		return web.JSON(map[string]string{"message": "Invalid signature"}).WithStatus(http.StatusForbidden)
	}

	var payload map[string]any
	if len(rawBody) > 0 {
		if err := json.Unmarshal(rawBody, &payload); err != nil {
			return web.JSON(map[string]string{"message": "Invalid JSON payload"}).WithStatus(http.StatusBadRequest)
		}
	}
	if payload == nil {
		payload = map[string]any{}
	}

	if obj, _ := payload["object"].(string); obj != "whatsapp_business_account" {
		return web.JSON(map[string]string{"message": "Ignored"})
	}

	if _, err := queue.Dispatch(r, jobs.ProcessWhatsAppWebhook{Payload: payload}); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]string{"message": "Received"})
}
