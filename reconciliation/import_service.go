package reconciliation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"app/audit"
	"app/enums"
	"app/models"
)

var nonNumericAmountChars = regexp.MustCompile(`[^0-9.\-]`)

// ColumnMapping maps logical statement fields to CSV header names.
type ColumnMapping struct {
	Date          string  `json:"date"`
	Amount        *string `json:"amount,omitempty"`
	Direction     *string `json:"direction,omitempty"`
	Credit        *string `json:"credit,omitempty"`
	Debit         *string `json:"debit,omitempty"`
	Reference     *string `json:"reference,omitempty"`
	Description   *string `json:"description,omitempty"`
	SourceAccount *string `json:"source_account,omitempty"`
}

func (m ColumnMapping) toMap() map[string]*string {
	d := m.Date
	return map[string]*string{
		"date":           &d,
		"amount":         m.Amount,
		"direction":      m.Direction,
		"credit":         m.Credit,
		"debit":          m.Debit,
		"reference":      m.Reference,
		"description":    m.Description,
		"source_account": m.SourceAccount,
	}
}

// NormalizedRow holds a parsed bank statement CSV row ready for persistence.
type NormalizedRow struct {
	Direction      enums.BankTransactionDirection
	TransactedAt   date.Date
	Amount         int64
	Reference      *string
	Description    *string
	SourceAccount  *string
	RowFingerprint string
}

// ImportResult summarizes a committed bank statement import.
type ImportResult struct {
	Rows       int `json:"rows"`
	Imported   int `json:"imported"`
	Duplicates int `json:"duplicates"`
}

// PreviewStatement stores a bank statement CSV, detects its delimiter, extracts preview rows, and deduplicates by file SHA-256.
func PreviewStatement(ctx context.Context, family *models.Family, actor *models.User, filename, mimeType string, content []byte) (*models.ReconciliationImport, error) {
	if len(content) == 0 {
		return nil, errors.New("the uploaded statement is empty")
	}

	sum := sha256.Sum256(content)
	fingerprint := hex.EncodeToString(sum[:])

	existing, err := model.Query[models.ReconciliationImport]().
		WhereEq("family_id", family.ID).
		WhereEq("file_fingerprint", fingerprint).
		First(ctx)
	if err == nil {
		if existing.Status == enums.ReconciliationImportStatusFailed {
			if err := model.Update(ctx, &existing, db.Values{
				"status":          enums.ReconciliationImportStatusPreviewed,
				"mapping":         nil,
				"row_count":       0,
				"imported_count":  0,
				"duplicate_count": 0,
				"imported_at":     nil,
				"failed_at":       nil,
				"error":           nil,
				"updated_at":      date.Now(ctx).UTC(),
			}); err != nil {
				return nil, err
			}
			fid := family.ID
			actorID := actor.ID
			if _, err := audit.Record(ctx, audit.Entry{
				FamilyID:      &fid,
				ActorID:       &actorID,
				Action:        "reconciliation.import.retried",
				AuditableType: "reconciliation_import",
				AuditableID:   existing.ID,
			}); err != nil {
				return nil, err
			}
		}
		return &existing, nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	delimiter := DetectDelimiter(content)
	headers, previewRows, err := readPreview(content, delimiter)
	if err != nil {
		return nil, err
	}

	path := fmt.Sprintf("reconciliation/%d/%s.csv", family.ID, uuid.New().String())
	if err := storage.From(ctx).Disk("local").Put(ctx, path, content); err != nil {
		return nil, fmt.Errorf("store bank statement: %w", err)
	}

	if strings.TrimSpace(mimeType) == "" {
		mimeType = "text/csv"
	}

	imp := models.ReconciliationImport{
		FamilyID:        family.ID,
		UploadedBy:      &actor.ID,
		Disk:            "local",
		Path:            path,
		OriginalName:    filename,
		MimeType:        mimeType,
		Size:            int64(len(content)),
		FileFingerprint: fingerprint,
		Delimiter:       delimiter,
		Headers:         db.JSON[[]string]{V: headers},
		PreviewRows:     db.JSON[[]map[string]*string]{V: previewRows},
		Status:          enums.ReconciliationImportStatusPreviewed,
	}
	if err := model.Create(ctx, &imp); err != nil {
		return nil, err
	}

	fid := family.ID
	actorID := actor.ID
	if _, err := audit.Record(ctx, audit.Entry{
		FamilyID:      &fid,
		ActorID:       &actorID,
		Action:        "reconciliation.import.previewed",
		AuditableType: "reconciliation_import",
		AuditableID:   imp.ID,
		After: map[string]any{
			"original_name":    imp.OriginalName,
			"file_fingerprint": imp.FileFingerprint,
		},
	}); err != nil {
		return nil, err
	}

	return &imp, nil
}

// CommitImport parses a previewed bank statement CSV, inserts unique BankTransaction rows, and attempts auto-matching.
func CommitImport(ctx context.Context, imp *models.ReconciliationImport, actor *models.User, mapping ColumnMapping) (ImportResult, error) {
	content, err := storage.From(ctx).Disk(imp.Disk).Get(ctx, imp.Path)
	if err != nil {
		return ImportResult{}, fmt.Errorf("read stored bank statement: %w", err)
	}

	var result ImportResult
	err = db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := model.Query[models.ReconciliationImport]().WhereEq("id", imp.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if locked.Status == enums.ReconciliationImportStatusImported {
			result = ImportResult{
				Rows:       locked.RowCount,
				Imported:   locked.ImportedCount,
				Duplicates: locked.DuplicateCount,
			}
			return nil
		}
		if locked.Status != enums.ReconciliationImportStatusPreviewed {
			return errors.New("only previewed bank statement imports can be committed")
		}

		reader := newCSVReader(content, locked.Delimiter)
		rawHeaders, err := reader.Read()
		if err != nil {
			return errors.New("the bank statement is empty")
		}
		headers := normalizeHeaders(rawHeaders)
		occurrences := make(map[string]int)
		rowNumber := 1

		for {
			values, err := reader.Read()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return fmt.Errorf("read CSV row %d: %w", rowNumber+1, err)
			}
			rowNumber++
			if rowIsEmpty(values) {
				continue
			}

			result.Rows++
			raw := combineRow(headers, values)
			normalized, err := NormalizeRow(locked.FamilyID, raw, mapping)
			if err != nil {
				return fmt.Errorf("row %d: %w", rowNumber, err)
			}

			occurrences[normalized.RowFingerprint]++
			occHash := sha256.Sum256([]byte(fmt.Sprintf("%s|%d", normalized.RowFingerprint, occurrences[normalized.RowFingerprint])))
			normalized.RowFingerprint = hex.EncodeToString(occHash[:])

			exists, err := model.Query[models.BankTransaction]().
				WhereEq("family_id", locked.FamilyID).
				WhereEq("row_fingerprint", normalized.RowFingerprint).
				Exists(ctx)
			if err != nil {
				return err
			}
			if exists {
				result.Duplicates++
				continue
			}

			if err := assertDateImportable(ctx, locked.FamilyID, normalized.TransactedAt.String()); err != nil {
				return err
			}

			bt := models.BankTransaction{
				FamilyID:               locked.FamilyID,
				ReconciliationImportID: locked.ID,
				RowNumber:              rowNumber,
				Direction:              normalized.Direction,
				TransactedAt:           normalized.TransactedAt,
				Amount:                 normalized.Amount,
				Reference:              normalized.Reference,
				Description:            normalized.Description,
				SourceAccount:          normalized.SourceAccount,
				RawData:                db.JSON[map[string]*string]{V: raw},
				RowFingerprint:         normalized.RowFingerprint,
				Status:                 enums.ReconciliationStatusUnmatched,
			}
			if err := model.Create(ctx, &bt); err != nil {
				return err
			}
			result.Imported++

			if _, err := AutoMatch(ctx, &bt, actor); err != nil {
				return err
			}
		}

		now := date.Now(ctx).UTC()
		mappingJSON := db.JSON[map[string]*string]{V: mapping.toMap()}
		if err := model.Update(ctx, &locked, db.Values{
			"mapping":         mappingJSON,
			"status":          enums.ReconciliationImportStatusImported,
			"row_count":       result.Rows,
			"imported_count":  result.Imported,
			"duplicate_count": result.Duplicates,
			"imported_at":     now,
			"failed_at":       nil,
			"error":           nil,
			"updated_at":      now,
		}); err != nil {
			return err
		}

		fid := locked.FamilyID
		actorID := actor.ID
		_, err = audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &actorID,
			Action:        "reconciliation.import.completed",
			AuditableType: "reconciliation_import",
			AuditableID:   locked.ID,
			After: map[string]any{
				"rows":       result.Rows,
				"imported":   result.Imported,
				"duplicates": result.Duplicates,
			},
		})
		return err
	})

	if err != nil {
		msg := err.Error()
		if len(msg) > 1000 {
			msg = msg[:1000]
		}
		_, _ = model.Query[models.ReconciliationImport]().
			WhereEq("id", imp.ID).
			WhereEq("status", enums.ReconciliationImportStatusPreviewed).
			Update(ctx, db.Values{
				"status":     enums.ReconciliationImportStatusFailed,
				"failed_at":  date.Now(ctx).UTC(),
				"error":      msg,
				"updated_at": date.Now(ctx).UTC(),
			})
		return ImportResult{}, err
	}

	return result, nil
}

// DetectDelimiter guesses ',', ';', or '\t' from the first non-empty line.
func DetectDelimiter(content []byte) string {
	lines := strings.Split(string(content), "\n")
	sample := ""
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			sample = line
			break
		}
	}
	best := ","
	bestCount := strings.Count(sample, ",")
	for _, cand := range []string{";", "\t"} {
		if c := strings.Count(sample, cand); c > bestCount {
			best = cand
			bestCount = c
		}
	}
	return best
}

// NormalizeRow validates, normalizes, and fingerprints a single parsed CSV row.
func NormalizeRow(familyID int64, row map[string]*string, mapping ColumnMapping) (NormalizedRow, error) {
	dateVal, err := mappedValue(row, mapping.Date, "date", true)
	if err != nil {
		return NormalizedRow{}, err
	}
	parsedDate, err := parseStatementDate(dateVal)
	if err != nil {
		return NormalizedRow{}, err
	}

	creditStr := optionalMapped(row, mapping.Credit)
	debitStr := optionalMapped(row, mapping.Debit)
	amountStr := optionalMapped(row, mapping.Amount)

	credit, err := ParseWholeAmount(creditStr, true)
	if err != nil {
		return NormalizedRow{}, err
	}
	debit, err := ParseWholeAmount(debitStr, true)
	if err != nil {
		return NormalizedRow{}, err
	}
	amount, err := ParseWholeAmount(amountStr, true)
	if err != nil {
		return NormalizedRow{}, err
	}

	if credit > 0 && debit > 0 {
		return NormalizedRow{}, errors.New("a statement row cannot contain both a credit and a debit amount")
	}

	var direction enums.BankTransactionDirection
	if credit > 0 || debit > 0 {
		if credit > 0 {
			direction = enums.BankTransactionDirectionCredit
			amount = credit
		} else {
			direction = enums.BankTransactionDirectionDebit
			amount = debit
		}
	} else {
		dirStr := strings.ToLower(optionalMapped(row, mapping.Direction))
		switch dirStr {
		case "credit", "cr", "c", "in", "deposit":
			direction = enums.BankTransactionDirectionCredit
		case "debit", "dr", "d", "out", "withdrawal":
			direction = enums.BankTransactionDirectionDebit
		default:
			return NormalizedRow{}, fmt.Errorf("unsupported transaction direction [%s]", dirStr)
		}
	}

	if amount < 1 {
		return NormalizedRow{}, errors.New("every statement row must have an amount greater than zero")
	}

	ref := nullableTrimmed(optionalMapped(row, mapping.Reference))
	desc := nullableTrimmed(optionalMapped(row, mapping.Description))
	src := nullableTrimmed(optionalMapped(row, mapping.SourceAccount))

	parts := []string{
		strconv.FormatInt(familyID, 10),
		parsedDate.String(),
		string(direction),
		strconv.FormatInt(amount, 10),
		strings.ToLower(derefOrEmpty(ref)),
		strings.ToLower(derefOrEmpty(desc)),
		strings.ToLower(derefOrEmpty(src)),
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))

	return NormalizedRow{
		Direction:      direction,
		TransactedAt:   parsedDate,
		Amount:         amount,
		Reference:      ref,
		Description:    desc,
		SourceAccount:  src,
		RowFingerprint: hex.EncodeToString(sum[:]),
	}, nil
}

// ParseWholeAmount parses a currency cell string as an absolute whole Naira integer.
func ParseWholeAmount(value string, emptyAllowed bool) (int64, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" && emptyAllowed {
		return 0, nil
	}
	cleaned := nonNumericAmountChars.ReplaceAllString(trimmed, "")
	if cleaned == "" {
		return 0, fmt.Errorf("invalid amount [%s]", value)
	}
	f, err := strconv.ParseFloat(cleaned, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid amount [%s]", value)
	}
	absVal := math.Abs(f)
	if math.Floor(absVal) != absVal {
		return 0, errors.New("statement amounts must use whole Naira values")
	}
	return int64(absVal), nil
}

func assertDateImportable(ctx context.Context, familyID int64, dateStr string) error {
	closed, err := model.Query[models.ReconciliationPeriod]().
		WhereEq("family_id", familyID).
		Where("starts_at", "<=", dateStr).
		Where("ends_at", ">=", dateStr).
		WhereEq("status", enums.ReconciliationPeriodStatusClosed).
		LockForUpdate().
		Exists(ctx)
	if err != nil {
		return err
	}
	if closed {
		return errors.New("statement rows cannot be imported into a closed reconciliation period; reopen the period first")
	}
	return nil
}

func newCSVReader(content []byte, delimiter string) *csv.Reader {
	content = bytes.TrimPrefix(content, []byte{0xEF, 0xBB, 0xBF})
	r := csv.NewReader(bytes.NewReader(content))
	if delimiter != "" {
		r.Comma = []rune(delimiter)[0]
	}
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	return r
}

func readPreview(content []byte, delimiter string) ([]string, []map[string]*string, error) {
	r := newCSVReader(content, delimiter)
	rawHeaders, err := r.Read()
	if err != nil {
		return nil, nil, errors.New("the bank statement is empty")
	}
	headers := normalizeHeaders(rawHeaders)
	preview := make([]map[string]*string, 0, 10)
	for len(preview) < 10 {
		values, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		if rowIsEmpty(values) {
			continue
		}
		preview = append(preview, combineRow(headers, values))
	}
	return headers, preview, nil
}

func normalizeHeaders(raw []string) []string {
	out := make([]string, len(raw))
	for i, h := range raw {
		trimmed := strings.TrimSpace(strings.TrimPrefix(h, "\uFEFF"))
		if trimmed == "" {
			trimmed = fmt.Sprintf("column_%d", i+1)
		}
		out[i] = trimmed
	}
	return out
}

func rowIsEmpty(values []string) bool {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return false
		}
	}
	return true
}

func combineRow(headers, values []string) map[string]*string {
	row := make(map[string]*string, len(headers))
	for i, h := range headers {
		if i < len(values) {
			v := values[i]
			row[h] = &v
		} else {
			row[h] = nil
		}
	}
	return row
}

func mappedValue(row map[string]*string, col, field string, required bool) (string, error) {
	val := ""
	if col != "" {
		if ptr, ok := row[col]; ok && ptr != nil {
			val = strings.TrimSpace(*ptr)
		}
	}
	if required && val == "" {
		return "", fmt.Errorf("the mapped %s value is missing from a statement row", field)
	}
	return val, nil
}

func optionalMapped(row map[string]*string, col *string) string {
	if col == nil || *col == "" {
		return ""
	}
	if ptr, ok := row[*col]; ok && ptr != nil {
		return strings.TrimSpace(*ptr)
	}
	return ""
}

func nullableTrimmed(s string) *string {
	t := strings.TrimSpace(s)
	if t == "" {
		return nil
	}
	return &t
}

func derefOrEmpty(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func parseStatementDate(s string) (date.Date, error) {
	for _, layout := range []string{
		"2006-01-02",
		time.RFC3339,
		"2006-01-02 15:04:05",
		"02/01/2006",
		"01/02/2006",
		"02-01-2006",
		"2 Jan 2006",
		"02 Jan 2006",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return date.Date{Year: t.Year(), Month: t.Month(), Day: t.Day()}, nil
		}
	}
	return date.Date{}, fmt.Errorf("invalid statement date [%s]", s)
}
