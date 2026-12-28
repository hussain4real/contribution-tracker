package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
)

type ReconciliationImport struct {
	model.Model

	ID              int64                            `json:"id" db:"id"`
	FamilyID        int64                            `json:"family_id" db:"family_id"`
	UploadedBy      *int64                           `json:"uploaded_by" db:"uploaded_by"`
	Disk            string                           `json:"disk" db:"disk,default"`
	Path            string                           `json:"path" db:"path"`
	OriginalName    string                           `json:"original_name" db:"original_name"`
	MimeType        string                           `json:"mime_type" db:"mime_type"`
	Size            int64                            `json:"size" db:"size"`
	FileFingerprint string                           `json:"file_fingerprint" db:"file_fingerprint"`
	Delimiter       string                           `json:"delimiter" db:"delimiter,default"`
	Headers         db.JSON[[]string]                `json:"headers" db:"headers"`
	PreviewRows     db.JSON[[]map[string]*string]    `json:"preview_rows" db:"preview_rows"`
	Mapping         *db.JSON[map[string]*string]     `json:"mapping" db:"mapping"`
	Status          enums.ReconciliationImportStatus `json:"status" db:"status,default"`
	RowCount        int                              `json:"row_count" db:"row_count,default"`
	ImportedCount   int                              `json:"imported_count" db:"imported_count,default"`
	DuplicateCount  int                              `json:"duplicate_count" db:"duplicate_count,default"`
	ImportedAt      *time.Time                       `json:"imported_at" db:"imported_at"`
	FailedAt        *time.Time                       `json:"failed_at" db:"failed_at"`
	Error           *string                          `json:"error" db:"error"`
	CreatedAt       time.Time                        `json:"created_at" db:"created_at"`
	UpdatedAt       time.Time                        `json:"updated_at" db:"updated_at"`

	Transactions []BankTransaction `json:"transactions,omitzero" model:"has_many"`
}
