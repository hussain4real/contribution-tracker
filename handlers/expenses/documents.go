package expenses

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"unicode"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/audit"
	"app/models"
)

const maxExpenseDocumentBytes = 10 << 20 // 10 MiB

type StoreDocumentForm struct {
	ExpenseRequestID *int64      `json:"expense_request_id"`
	ExpenseID        *int64      `json:"expense_id"`
	IdempotencyKey   string      `json:"idempotency_key"`
	Document         *web.Upload `json:"document"`
}

func (f *StoreDocumentForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.IdempotencyKey, rule.Required, rule.UUID),
		rule.Field(&f.Document, rule.Required),
	)
}

// DocumentStore validates and stores a private supporting document on the local disk.
func DocumentStore(r *web.Request) *web.Response {
	user, family, resp := officerFamily(r, nil)
	if resp != nil {
		return resp
	}

	form, err := r.Validate[StoreDocumentForm]()
	if err != nil {
		return web.Fail(err)
	}
	if (form.ExpenseRequestID == nil && form.ExpenseID == nil) ||
		(form.ExpenseRequestID != nil && form.ExpenseID != nil) {
		return web.Invalid("document", "Attach the document to either an expense request or an expense.")
	}
	keyUUID, err := uuid.Parse(form.IdempotencyKey)
	if err != nil {
		return web.Invalid("idempotency_key", "Enter a valid idempotency key.")
	}

	if form.ExpenseRequestID != nil {
		exists, err := model.Query[models.ExpenseRequest]().
			WhereEq("family_id", family.ID).
			WhereEq("id", *form.ExpenseRequestID).
			Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if !exists {
			return web.Abort(http.StatusNotFound)
		}
	} else {
		exists, err := model.Query[models.Expense]().
			WhereEq("family_id", family.ID).
			WhereEq("id", *form.ExpenseID).
			Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if !exists {
			return web.Abort(http.StatusNotFound)
		}
	}

	f, err := form.Document.Open()
	if err != nil {
		return web.Invalid("document", "Could not read uploaded document.")
	}
	defer f.Close()

	bytes, err := io.ReadAll(io.LimitReader(f, maxExpenseDocumentBytes+1))
	if err != nil {
		return web.Invalid("document", "Could not read uploaded document.")
	}
	if len(bytes) == 0 || len(bytes) > maxExpenseDocumentBytes {
		return web.Invalid("document", "Document must be non-empty and at most 10 MB.")
	}

	detectedMime := http.DetectContentType(bytes)
	var canonicalExt, canonicalMime string
	switch {
	case detectedMime == "application/pdf" || strings.HasPrefix(string(bytes), "%PDF-"):
		canonicalExt, canonicalMime = "pdf", "application/pdf"
	case detectedMime == "image/png":
		canonicalExt, canonicalMime = "png", "image/png"
	case detectedMime == "image/jpeg":
		canonicalExt, canonicalMime = "jpg", "image/jpeg"
	default:
		return web.Invalid("document", "Choose a PDF, JPG or PNG document with matching file contents.")
	}

	origName := sanitizeFilename(form.Document.Name, "document."+canonicalExt)
	clientExt := strings.ToLower(strings.TrimPrefix(filepath.Ext(origName), "."))
	extMatches := clientExt == canonicalExt || (canonicalExt == "jpg" && clientExt == "jpeg")
	if !extMatches {
		return web.Invalid("document", "The filename extension must match the document contents.")
	}

	sum := sha256.Sum256(bytes)
	hashHex := hex.EncodeToString(sum[:])

	var doc models.ExpenseDocument
	err = db.Transaction(r, func(ctx context.Context) error {
		if _, err := model.Query[models.Family]().WhereEq("id", family.ID).LockForUpdate().First(ctx); err != nil {
			return err
		}
		existing, err := model.Query[models.ExpenseDocument]().
			WhereEq("family_id", family.ID).
			WhereEq("idempotency_key", keyUUID.String()).
			First(ctx)
		if err == nil {
			upMatch := existing.UploadedBy != nil && *existing.UploadedBy == user.ID
			if existing.SHA256 != hashHex ||
				!equalInt64Ptr(existing.ExpenseRequestID, form.ExpenseRequestID) ||
				!equalInt64Ptr(existing.ExpenseID, form.ExpenseID) || !upMatch {
				return errIdempotencyConflict
			}
			doc = existing
			return nil
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		uid := user.ID
		doc = models.ExpenseDocument{
			FamilyID:         family.ID,
			ExpenseRequestID: form.ExpenseRequestID,
			ExpenseID:        form.ExpenseID,
			UploadedBy:       &uid,
			IdempotencyKey:   keyUUID,
			Disk:             "local",
			Path:             fmt.Sprintf("expense-documents/%d/%s.%s", family.ID, uuid.New().String(), canonicalExt),
			Filename:         truncate(origName, 200),
			MimeType:         canonicalMime,
			Size:             int64(len(bytes)),
			SHA256:           hashHex,
			Ready:            false,
		}
		return model.Create(ctx, &doc)
	})
	if errors.Is(err, errIdempotencyConflict) {
		return web.Invalid("idempotency_key", "This upload key was already used for another document.")
	}
	if err != nil {
		return web.Fail(err)
	}

	if !doc.Ready {
		if err := storage.Use("local").Put(r, doc.Path, bytes); err != nil {
			return web.Invalid("document", "The document could not be stored. Retry this upload.")
		}
		err = db.Transaction(r, func(ctx context.Context) error {
			fam, err := model.Query[models.Family]().WhereEq("id", doc.FamilyID).LockForUpdate().First(ctx)
			if errors.Is(err, sql.ErrNoRows) {
				_ = storage.Use("local").Delete(ctx, doc.Path)
				return errNotFound
			}
			if err != nil {
				return err
			}
			if fam.IsArchived() {
				return errForbidden
			}
			locked, err := model.Query[models.ExpenseDocument]().WhereEq("id", doc.ID).LockForUpdate().First(ctx)
			if err != nil {
				return err
			}
			if !locked.Ready {
				if err := model.Update(ctx, &locked, db.Values{
					"ready":      true,
					"updated_at": date.Now(ctx),
				}); err != nil {
					return err
				}
				fid, uid := locked.FamilyID, user.ID
				_, err = audit.Record(ctx, audit.Entry{
					FamilyID:      &fid,
					ActorID:       &uid,
					Action:        "expense_document.added",
					AuditableType: "expense_document",
					AuditableID:   locked.ID,
				})
				return err
			}
			return nil
		})
		if errors.Is(err, errNotFound) {
			return web.Abort(http.StatusNotFound)
		}
		if errors.Is(err, errForbidden) {
			return web.Abort(http.StatusForbidden)
		}
		if err != nil {
			return web.Fail(err)
		}
	}

	return web.Back().With("success", "Private supporting document uploaded.")
}

// DocumentDownload streams a private expense supporting document safely.
func DocumentDownload(r *web.Request) *web.Response {
	doc, err := model.FromRoute[models.ExpenseDocument](r, "expense_document")
	if err != nil {
		return web.Fail(err)
	}
	user, family, resp := officerFamily(r, &doc.FamilyID)
	if resp != nil {
		return resp
	}
	inFamily, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereEq("user_id", user.ID).
		WhereNull("archived_at").
		Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if !inFamily {
		return web.Abort(http.StatusForbidden)
	}
	if !doc.Ready || !isSafeStoragePath(doc.Path) {
		return web.Abort(http.StatusNotFound)
	}

	diskName := doc.Disk
	if diskName == "" {
		diskName = "local"
	}
	filename := sanitizeFilename(doc.Filename, "document")
	return web.DiskDownload(storage.Use(diskName), doc.Path, filename).
		WithHeader("Content-Type", "application/octet-stream").
		WithHeader("Cache-Control", "private, no-store").
		WithHeader("X-Content-Type-Options", "nosniff")
}

func isSafeStoragePath(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.Contains(p, "\\") || strings.Contains(p, "\x00") {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return false
		}
	}
	return true
}

func sanitizeFilename(raw, fallback string) string {
	normalized := strings.ReplaceAll(raw, "\\", "/")
	base := filepath.Base(normalized)
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, base)
	clean = strings.TrimSpace(clean)
	if clean == "" || clean == "." || clean == "/" {
		return fallback
	}
	return clean
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}

var errNotFound = errors.New("not found")
