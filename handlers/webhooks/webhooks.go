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

type whatsAppVerifyQuery struct {
	DotMode      string `json:"hub.mode"`
	DotToken     string `json:"hub.verify_token"`
	DotChallenge string `json:"hub.challenge"`
	Mode         string `json:"hub_mode"`
	Token        string `json:"hub_verify_token"`
	Challenge    string `json:"hub_challenge"`
}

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
	q, _ := r.Query[whatsAppVerifyQuery]()
	mode := q.DotMode
	if mode == "" {
		mode = q.Mode
	}
	token := q.DotToken
	if token == "" {
		token = q.Token
	}
	challenge := q.DotChallenge
	if challenge == "" {
		challenge = q.Challenge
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
