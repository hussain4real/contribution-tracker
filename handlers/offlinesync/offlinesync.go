package offlinesync

import (
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/enums"
	"app/familymw"
	"app/finance"
	"app/models"
)

type SyncRequest struct {
	ClientRequestID string         `json:"client_request_id"`
	Type            string         `json:"type"`
	Payload         map[string]any `json:"payload"`
}

func (f *SyncRequest) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ClientRequestID, rule.Required, rule.Max(128)),
		rule.Field(&f.Type, rule.Required, rule.In(
			string(enums.OfflineMutationTypeManualPayment),
			string(enums.OfflineMutationTypeExpense),
			string(enums.OfflineMutationTypeFundAdjustment),
		)),
	)
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil {
		return web.Abort(http.StatusForbidden)
	}

	form, err := r.Validate[SyncRequest]()
	if err != nil {
		return web.Fail(err)
	}

	payload := form.Payload
	if payload == nil {
		payload = map[string]any{}
	}

	result := finance.SyncOfflineMutation(
		r,
		user,
		family,
		form.ClientRequestID,
		enums.OfflineMutationType(form.Type),
		payload,
	)

	return web.JSON(result.Body).WithStatus(result.HTTPStatus)
}
