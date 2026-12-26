package proofs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"uuid"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/audit"
	"app/enums"
	"app/familymw"
	"app/finance"
	"app/models"
	"app/plans"
	"app/policies"
)

type StoreInput struct {
	TargetType           string      `json:"target_type"`
	CampaignObligationID *int64      `json:"campaign_obligation_id"`
	Amount               int64       `json:"amount"`
	PaidAt               string      `json:"paid_at"`
	Method               string      `json:"method"`
	Reference            *string     `json:"reference"`
	Notes                *string     `json:"notes"`
	Document             *web.Upload `json:"document"`
	IdempotencyKey       string      `json:"idempotency_key"`
}

func (f *StoreInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.TargetType, rule.Required, rule.In("contribution", "campaign_obligation")),
		rule.Field(&f.Amount, rule.Required, rule.Min(1)),
		rule.Field(&f.PaidAt, rule.Required, rule.Date),
		rule.Field(&f.Method, rule.Required, rule.In(
			string(enums.PaymentMethodBankTransfer),
			string(enums.PaymentMethodCash),
			string(enums.PaymentMethodOther),
		)),
		rule.Field(&f.Reference, rule.Max(120)),
		rule.Field(&f.Notes, rule.Max(1000)),
		rule.Field(&f.Document, rule.Required, rule.Max(10240)),
		rule.Field(&f.IdempotencyKey, rule.Required, rule.Max(64)),
	)
}

type RejectInput struct {
	Reason string `json:"reason"`
}

func (f *RejectInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Reason, rule.Required, rule.Min(3), rule.Max(1000)),
	)
}

func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	membership := familymw.CurrentMembership(r)
	if user == nil || family == nil {
		return web.Abort(http.StatusForbidden)
	}
	if err := auth.Authorize(r, policies.ViewAnyPaymentProof()); err != nil {
		return web.Fail(err)
	}

	canReview := user.HasFamilyPermission(enums.FamilyPermissionPaymentsRecord, family) ||
		user.HasFamilyPermission(enums.FamilyPermissionExpensesRecord, family)

	q := model.Query[models.PaymentProof]().
		WhereEq("family_id", family.ID).
		WhereEq("ready", true).
		With("submitter", "reviewer", "payment_batch").
		OrderByDesc("id").
		Limit(100)
	if !canReview {
		q = q.WhereEq("submitted_by", user.ID)
	}
	rows, err := q.Get(r)
	if err != nil {
		return web.Fail(err)
	}

	proofs := make([]map[string]any, 0, len(rows))
	for _, p := range rows {
		targetLabel := "Monthly contributions"
		if p.CampaignObligationID != nil {
			if ob, err := model.Query[models.CampaignObligation]().
				WhereEq("id", *p.CampaignObligationID).
				With("campaign").
				First(r); err == nil && ob.Campaign != nil {
				targetLabel = fmt.Sprintf("%s (#%d)", ob.Campaign.Name, ob.InstallmentNumber)
			}
		}

		submitterName := "Member"
		if p.Submitter != nil {
			submitterName = p.Submitter.Name
		}
		var reviewerName *string
		if p.Reviewer != nil {
			n := p.Reviewer.Name
			reviewerName = &n
		}
		var reviewedAt *string
		if p.ReviewedAt != nil {
			s := p.ReviewedAt.UTC().Format("2006-01-02")
			reviewedAt = &s
		}
		var receiptNumber *int64
		if p.PaymentBatch != nil {
			rn := p.PaymentBatch.ReceiptNumber
			receiptNumber = &rn
		}

		proofs = append(proofs, map[string]any{
			"id":                p.ID,
			"target_type":       p.TargetType,
			"target_label":      targetLabel,
			"submitted_by_name": submitterName,
			"amount":            p.Amount,
			"paid_at":           p.PaidAt.String(),
			"method_label":      p.Method.Label(),
			"reference":         p.Reference,
			"notes":             p.Notes,
			"filename":          p.Filename,
			"mime_type":         p.MimeType,
			"status":            string(p.Status),
			"status_label":      p.Status.Label(),
			"reviewed_by_name":  reviewerName,
			"reviewed_at":       reviewedAt,
			"rejection_reason":  p.RejectionReason,
			"payment_batch_id":  p.PaymentBatchID,
			"receipt_number":    receiptNumber,
			"created_at":        p.CreatedAt.UTC().Format("2006-01-02"),
		})
	}

	obligations := []map[string]any{}
	ent, _ := plans.ForFamily(r, family)
	if plans.AllowsFrom(ent, plans.Campaigns) && membership != nil {
		obligations = loadCampaignObligations(r, family, membership)
	}

	return inertia.Render("Payments/Proofs", inertia.Props{
		"proofs":     proofs,
		"can_review": canReview,
		"payment_methods": []map[string]string{
			{"value": string(enums.PaymentMethodBankTransfer), "label": enums.PaymentMethodBankTransfer.Label()},
			{"value": string(enums.PaymentMethodCash), "label": enums.PaymentMethodCash.Label()},
			{"value": string(enums.PaymentMethodOther), "label": enums.PaymentMethodOther.Label()},
		},
		"campaign_obligations": obligations,
		"idempotencyKey":       uuid.New().String(),
	})
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	membership := familymw.CurrentMembership(r)
	if user == nil || family == nil || membership == nil {
		return web.Abort(http.StatusForbidden)
	}
	if err := auth.Authorize(r, policies.CreatePaymentProof()); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[StoreInput]()
	if err != nil {
		return web.Fail(err)
	}
	paidAt, err := date.Parse(form.PaidAt)
	if err != nil {
		return web.Invalid("paid_at", "Please enter a valid date.")
	}
	if paidAt.After(date.Of(date.Now(r).UTC())) {
		return web.Invalid("paid_at", "The payment date cannot be in the future.")
	}

	var obligationID *int64
	if form.TargetType == "campaign_obligation" {
		ent, _ := plans.ForFamily(r, family)
		if !plans.AllowsFrom(ent, plans.Campaigns) {
			return web.Abort(http.StatusForbidden)
		}
		if form.CampaignObligationID == nil || *form.CampaignObligationID <= 0 {
			return web.Invalid("campaign_obligation_id", "Please select a campaign obligation.")
		}
		ob, err := model.Query[models.CampaignObligation]().
			WhereEq("family_id", family.ID).
			WhereEq("id", *form.CampaignObligationID).
			With("campaign").
			First(r)
		if err != nil {
			return web.Abort(http.StatusNotFound)
		}
		if ob.Campaign == nil || ob.Campaign.Status != enums.CampaignStatusActive {
			return web.Invalid("campaign_obligation_id", "Proofs can only be submitted for active campaigns.")
		}
		var householdID *int64
		if hm, err := model.Query[models.HouseholdMembership]().WhereEq("family_membership_id", membership.ID).First(r); err == nil {
			householdID = &hm.HouseholdID
		}
		owns := (ob.FamilyMembershipID != nil && *ob.FamilyMembershipID == membership.ID) ||
			(householdID != nil && ob.HouseholdID != nil && *ob.HouseholdID == *householdID)
		if !owns {
			return web.Abort(http.StatusForbidden)
		}
		id := ob.ID
		obligationID = &id
	}

	if form.Document == nil {
		return web.Invalid("document", "Please upload a proof document.")
	}
	src, err := form.Document.Open()
	if err != nil {
		return web.Fail(err)
	}
	defer src.Close()
	bytes, err := io.ReadAll(io.LimitReader(src, 10*1024*1024+1))
	if err != nil {
		return web.Fail(err)
	}
	if len(bytes) > 10*1024*1024 {
		return web.Invalid("document", "The proof file must not exceed 10 MB.")
	}

	mime := http.DetectContentType(bytes)
	var ext string
	var allowedExts []string
	switch mime {
	case "application/pdf":
		ext, allowedExts = "pdf", []string{".pdf"}
	case "image/png":
		ext, allowedExts = "png", []string{".png"}
	case "image/jpeg":
		ext, allowedExts = "jpg", []string{".jpg", ".jpeg"}
	default:
		return web.Invalid("document", "Choose a PDF, JPG or PNG file whose contents match its extension.")
	}

	origName := sanitizeFilename(form.Document.Name, "proof."+ext)
	origExt := strings.ToLower(filepath.Ext(origName))
	extOK := false
	for _, a := range allowedExts {
		if origExt == a {
			extOK = true
			break
		}
	}
	if !extOK {
		return web.Invalid("document", "The filename extension must match the uploaded file contents.")
	}
	if len(origName) > 200 {
		origName = origName[:200]
	}

	sum := sha256.Sum256(bytes)
	hash := hex.EncodeToString(sum[:])

	var proof models.PaymentProof
	var keyConflict bool
	err = db.Transaction(r, func(ctx context.Context) error {
		if _, err := model.Query[models.Family]().WhereEq("id", family.ID).LockForUpdate().First(ctx); err != nil {
			return err
		}
		existing, err := model.Query[models.PaymentProof]().
			WhereEq("family_id", family.ID).
			WhereEq("idempotency_key", form.IdempotencyKey).
			First(ctx)
		if err == nil {
			if existing.SHA256 != hash || existing.SubmittedBy != user.ID {
				keyConflict = true
				return nil
			}
			proof = existing
			return nil
		}

		proof = models.PaymentProof{
			FamilyID:             family.ID,
			FamilyMembershipID:   membership.ID,
			SubmittedBy:          user.ID,
			TargetType:           form.TargetType,
			CampaignObligationID: obligationID,
			Amount:               form.Amount,
			PaidAt:               paidAt,
			Method:               enums.PaymentMethod(form.Method),
			Reference:            form.Reference,
			Notes:                form.Notes,
			Disk:                 "local",
			Path:                 fmt.Sprintf("payment-proofs/%d/%s.%s", family.ID, uuid.New().String(), ext),
			Filename:             origName,
			MimeType:             mime,
			Size:                 int64(len(bytes)),
			SHA256:               hash,
			IdempotencyKey:       form.IdempotencyKey,
			Ready:                false,
			Status:               enums.PaymentProofStatusPending,
		}
		return model.Create(ctx, &proof)
	})
	if err != nil {
		return web.Fail(err)
	}
	if keyConflict {
		return web.Invalid("idempotency_key", "This submission key was already used for another proof.")
	}

	if !proof.Ready {
		if err := storage.Use(proof.Disk).Put(r, proof.Path, bytes); err != nil {
			return web.Invalid("document", "The proof file could not be stored. Please try again.")
		}
		err = db.Transaction(r, func(ctx context.Context) error {
			lockedFamily, err := model.Query[models.Family]().WhereEq("id", proof.FamilyID).LockForUpdate().First(ctx)
			if err != nil || lockedFamily.IsArchived() {
				_ = storage.Use(proof.Disk).Delete(ctx, proof.Path)
				return httpError(http.StatusForbidden)
			}
			lockedProof, err := model.Query[models.PaymentProof]().WhereEq("id", proof.ID).LockForUpdate().First(ctx)
			if err != nil {
				return err
			}
			if !lockedProof.Ready {
				if err := model.Update(ctx, &lockedProof, db.Values{"ready": true, "updated_at": date.Now(ctx).UTC()}); err != nil {
					return err
				}
				fid := lockedProof.FamilyID
				_, err = audit.Record(ctx, audit.Entry{
					FamilyID:      &fid,
					ActorID:       &user.ID,
					Action:        "payment_proof.submitted",
					AuditableType: models.PaymentProofMorphType,
					AuditableID:   lockedProof.ID,
				})
				return err
			}
			return nil
		})
		if err != nil {
			return web.Fail(err)
		}
	}

	return web.Back().With("success", "Payment proof submitted for officer review.")
}

func Download(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusForbidden)
	}

	proof, err := model.FromRoute[models.PaymentProof](r, "payment_proof")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.ViewPaymentProof(&proof)); err != nil {
		return web.Fail(err)
	}
	if !proof.Ready {
		return web.Abort(http.StatusNotFound)
	}

	return web.StreamDownload(proof.Filename, func(w io.Writer) error {
		stream, err := storage.Use(proof.Disk).ReadStream(r, proof.Path)
		if err != nil {
			return err
		}
		defer stream.Close()
		_, err = io.Copy(w, stream)
		return err
	}).
		WithHeader("Content-Type", "application/octet-stream").
		WithHeader("Cache-Control", "private, no-store").
		WithHeader("X-Content-Type-Options", "nosniff")
}

func Approve(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusForbidden)
	}

	proof, err := model.FromRoute[models.PaymentProof](r, "payment_proof")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.ReviewPaymentProof(&proof)); err != nil {
		return web.Fail(err)
	}

	batch, err := finance.ApprovePaymentProof(r, &proof, user)
	if err != nil {
		return web.Invalid("proof", err.Error())
	}

	return web.Back().With("success", fmt.Sprintf("Payment proof approved and Receipt #%d issued.", batch.ReceiptNumber))
}

func Reject(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusForbidden)
	}

	proof, err := model.FromRoute[models.PaymentProof](r, "payment_proof")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.ReviewPaymentProof(&proof)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[RejectInput]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := finance.RejectPaymentProof(r, &proof, user, form.Reason); err != nil {
		return web.Invalid("reason", err.Error())
	}

	return web.Back().With("success", "Payment proof rejected.")
}

func loadCampaignObligations(r *web.Request, family *models.Family, membership *models.FamilyMembership) []map[string]any {
	var householdID *int64
	if hm, err := model.Query[models.HouseholdMembership]().WhereEq("family_membership_id", membership.ID).First(r); err == nil {
		householdID = &hm.HouseholdID
	}

	q := model.Query[models.CampaignObligation]().
		WhereEq("family_id", family.ID).
		WhereRaw("campaign_id IN (SELECT id FROM campaigns WHERE status = ?)", string(enums.CampaignStatusActive)).
		With("campaign").
		OrderBy("due_date")
	if householdID != nil {
		q = q.WhereRaw("(family_membership_id = ? OR household_id = ?)", membership.ID, *householdID)
	} else {
		q = q.WhereEq("family_membership_id", membership.ID)
	}
	obs, err := q.Get(r)
	if err != nil {
		return []map[string]any{}
	}

	out := make([]map[string]any, 0)
	for _, ob := range obs {
		paid, _ := db.Table("campaign_payment_allocations").
			WhereEq("campaign_obligation_id", ob.ID).
			WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = campaign_payment_allocations.payment_batch_id)", audit.MorphPaymentBatch).
			Sum[int64](r, "amount")
		waived, _ := db.Table("campaign_obligation_waivers").
			WhereEq("campaign_obligation_id", ob.ID).
			Sum[int64](r, "amount")
		rem := ob.ExpectedAmount - paid - waived
		if rem <= 0 {
			continue
		}
		name := "Campaign"
		if ob.Campaign != nil {
			name = ob.Campaign.Name
		}
		out = append(out, map[string]any{
			"id":               ob.ID,
			"label":            fmt.Sprintf("%s — %s (#%d)", name, ob.SubjectName, ob.InstallmentNumber),
			"remaining_amount": rem,
		})
	}
	return out
}

func sanitizeFilename(name, fallback string) string {
	clean := strings.ReplaceAll(name, "\\", "/")
	clean = filepath.Base(clean)
	var b strings.Builder
	for _, r := range clean {
		if r >= 0x20 && r != 0x7f {
			b.WriteRune(r)
		}
	}
	res := strings.TrimSpace(b.String())
	if res == "" || res == "." || res == ".." {
		return fallback
	}
	return res
}

type statusErr struct{ code int }

func (e statusErr) Error() string   { return http.StatusText(e.code) }
func (e statusErr) StatusCode() int { return e.code }
func httpError(code int) error      { return statusErr{code: code} }
