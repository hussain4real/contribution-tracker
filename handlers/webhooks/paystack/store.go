package paystack

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/jobs"
	"app/services"
)

func Store(r *web.Request) *web.Response {
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		return web.Fail(err)
	}

	signature := r.Header.Get("Paystack-Signature")
	if !services.From(r).Paystack.VerifyWebhookSignature(rawBody, signature, date.Now(r)) {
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

	return web.JSON(map[string]string{"message": "Accepted"})
}
