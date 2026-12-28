package receipts

import (
	"io"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"app/finance"
	"app/models"
	"app/policies"
	"app/reports"
)

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusForbidden)
	}

	batch, err := model.FromRoute[models.PaymentBatch](r, "payment_batch")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Load(r, &batch, "family", "membership"); err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.ViewPaymentBatch(&batch)); err != nil {
		return web.Fail(err)
	}
	if batch.Family == nil {
		return web.Abort(http.StatusNotFound)
	}

	if batch.Membership == nil || batch.Membership.UserID != user.ID {
		if err := finance.EnsureBranchAccessible(r, user, batch.Family, batch.BranchID, false); err != nil {
			return web.Abort(http.StatusForbidden)
		}
	}

	artifact, err := reports.NewReportArtifactService().Receipt(r, batch.Family, &batch, user)
	if err != nil {
		return web.Fail(err)
	}

	return web.StreamDownload(artifact.Filename, func(w io.Writer) error {
		stream, err := storage.Use(artifact.Disk).ReadStream(r, artifact.Path)
		if err != nil {
			return err
		}
		defer stream.Close()
		_, err = io.Copy(w, stream)
		return err
	}).WithHeader("Content-Type", artifact.MimeType)
}
