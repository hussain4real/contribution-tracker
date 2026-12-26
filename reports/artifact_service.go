package reports

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
	"uuid"

	pdf "github.com/spatie/laravel-pdf-go"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"app/enums"
	"app/models"
)

const utf8BOM = "\xEF\xBB\xBF"

type ReportColumn struct {
	Key   string
	Label string
}

type ReportTotal struct {
	Label string
	Value string
}

type ReportData struct {
	Title   string
	Columns []ReportColumn
	Rows    []map[string]any
	Totals  []ReportTotal
	Filters map[string]any
}

type ReceiptAllocationView struct {
	Label  string
	Amount string
}

type ReceiptViewData struct {
	FamilyName    string
	ReceiptNumber string
	MemberName    string
	PaidAt        string
	MethodLabel   string
	Reference     string
	Currency      string
	TotalAmount   string
	Reversed      bool
	ReversedAt    string
	Allocations   []ReceiptAllocationView
	GeneratedAt   string
}

type ReportViewData struct {
	Title       string
	FamilyName  string
	GeneratedAt string
	DateFrom    string
	DateTo      string
	Category    string
	Status      string
	Totals      []ReportTotal
	Headers     []string
	Rows        [][]string
	Currency    string
}

type ReportArtifactService struct{}

func NewReportArtifactService() *ReportArtifactService {
	return &ReportArtifactService{}
}

func (s *ReportArtifactService) RenderCSV(report ReportData) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString(utf8BOM)

	writer := csv.NewWriter(&buf)
	headers := make([]string, len(report.Columns))
	for i, col := range report.Columns {
		headers[i] = SanitizeCSVCell(col.Label)
	}
	if err := writer.Write(headers); err != nil {
		return nil, err
	}

	for _, row := range report.Rows {
		record := make([]string, len(report.Columns))
		for i, col := range report.Columns {
			record[i] = SanitizeCSVCell(formatCellValue(row[col.Key]))
		}
		if err := writer.Write(record); err != nil {
			return nil, err
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

func (s *ReportArtifactService) RenderPDF(ctx context.Context, family *models.Family, report ReportData) ([]byte, error) {
	now := date.Now(ctx).UTC()
	headers := make([]string, len(report.Columns))
	for i, col := range report.Columns {
		headers[i] = col.Label
	}
	rows := make([][]string, len(report.Rows))
	for i, r := range report.Rows {
		cells := make([]string, len(report.Columns))
		for j, col := range report.Columns {
			v := r[col.Key]
			if v == nil || fmt.Sprint(v) == "" {
				cells[j] = "—"
			} else {
				cells[j] = formatCellValue(v)
			}
		}
		rows[i] = cells
	}

	dateFrom := stringFilter(report.Filters, "date_from", "Beginning")
	dateTo := stringFilter(report.Filters, "date_to", "Today")
	viewData := ReportViewData{
		Title:       report.Title,
		FamilyName:  family.Name,
		GeneratedAt: now.Format("02 Jan 2006, 15:04 MST"),
		DateFrom:    dateFrom,
		DateTo:      dateTo,
		Category:    stringFilter(report.Filters, "category", ""),
		Status:      stringFilter(report.Filters, "status", ""),
		Totals:      report.Totals,
		Headers:     headers,
		Rows:        rows,
		Currency:    family.Currency,
	}

	return pdf.From(ctx).
		View("pdf.report", viewData).
		Format(pdf.A4).
		Bytes(ctx)
}

func (s *ReportArtifactService) Generate(
	ctx context.Context,
	family *models.Family,
	reportType enums.ReportType,
	format enums.ReportFormat,
	filters map[string]any,
	report ReportData,
	requester *models.User,
) (models.ReportArtifact, error) {
	normalized := normalizeFilters(filters)
	report.Filters = normalized

	var (
		contents []byte
		err      error
	)
	if format == enums.ReportFormatPdf {
		contents, err = s.RenderPDF(ctx, family, report)
	} else {
		contents, err = s.RenderCSV(report)
	}
	if err != nil {
		return models.ReportArtifact{}, err
	}

	return s.store(ctx, family, reportType, format, normalized, contents, requester, "", nil)
}

func (s *ReportArtifactService) Receipt(ctx context.Context, family *models.Family, batch *models.PaymentBatch, requester *models.User) (models.ReportArtifact, error) {
	if err := model.Load(ctx, batch, "membership", "allocations"); err != nil {
		return models.ReportArtifact{}, err
	}

	reversal, revErr := model.Query[models.FinancialReversal]().
		WhereEq("family_id", family.ID).
		WhereEq("reversible_id", batch.ID).
		WhereEq("reversible_type", models.PaymentBatchMorphType).
		First(ctx)
	hasReversal := revErr == nil

	allocViews := make([]ReceiptAllocationView, 0, len(batch.Allocations))
	for _, alloc := range batch.Allocations {
		label := "Contribution"
		if c, err := model.Find[models.Contribution](ctx, alloc.ContributionID); err == nil {
			if pl := c.PeriodLabel(); pl != "" {
				label = pl
			}
		}
		allocViews = append(allocViews, ReceiptAllocationView{
			Label:  label,
			Amount: formatAmount(alloc.Amount),
		})
	}

	campaignAllocs, _ := model.Query[models.CampaignPaymentAllocation]().
		WhereEq("payment_batch_id", batch.ID).
		Get(ctx)
	for _, ca := range campaignAllocs {
		label := "Campaign"
		if camp, err := model.Find[models.Campaign](ctx, ca.CampaignID); err == nil {
			label = camp.Name
		}
		if ob, err := model.Find[models.CampaignObligation](ctx, ca.CampaignObligationID); err == nil {
			label = fmt.Sprintf("%s — %s (Installment #%d)", label, ob.SubjectName, ob.InstallmentNumber)
		}
		allocViews = append(allocViews, ReceiptAllocationView{
			Label:  label,
			Amount: formatAmount(ca.Amount),
		})
	}

	ref := "—"
	if batch.Reference != nil && *batch.Reference != "" {
		ref = *batch.Reference
	}
	reversedAt := ""
	if hasReversal {
		reversedAt = reversal.CreatedAt.Format("02 Jan 2006")
	}

	viewData := ReceiptViewData{
		FamilyName:    family.Name,
		ReceiptNumber: fmt.Sprintf("%06d", batch.ReceiptNumber),
		MemberName:    batch.MemberName,
		PaidAt:        batch.PaidAt.Format("02 Jan 2006"),
		MethodLabel:   batch.Method.Label(),
		Reference:     ref,
		Currency:      family.Currency,
		TotalAmount:   formatAmount(batch.TotalAmount),
		Reversed:      hasReversal,
		ReversedAt:    reversedAt,
		Allocations:   allocViews,
		GeneratedAt:   date.Now(ctx).UTC().Format("02 Jan 2006, 15:04 MST"),
	}

	contents, err := pdf.From(ctx).
		View("pdf.receipt", viewData).
		Format(pdf.A4).
		Bytes(ctx)
	if err != nil {
		return models.ReportArtifact{}, err
	}

	filters := map[string]any{
		"payment_batch_id": batch.ID,
	}
	if batch.Membership != nil {
		filters["member_id"] = batch.Membership.UserID
	}

	return s.store(
		ctx,
		family,
		enums.ReportTypeReceipt,
		enums.ReportFormatPdf,
		filters,
		contents,
		requester,
		fmt.Sprintf("receipt-%06d.pdf", batch.ReceiptNumber),
		batch.BranchID,
	)
}

func (s *ReportArtifactService) store(
	ctx context.Context,
	family *models.Family,
	reportType enums.ReportType,
	format enums.ReportFormat,
	filters map[string]any,
	contents []byte,
	requester *models.User,
	filename string,
	branchID *int64,
) (models.ReportArtifact, error) {
	id := uuid.NewV7()
	now := date.Now(ctx).UTC()
	if filename == "" {
		filename = fmt.Sprintf("%s-%s.%s", slugify(reportType.Label()), now.Format("20060102-150405"), string(format))
	}
	storagePath := fmt.Sprintf("reports/%d/%s.%s", family.ID, id.String(), string(format))

	if err := storage.Use("local").Put(ctx, storagePath, contents); err != nil {
		return models.ReportArtifact{}, fmt.Errorf("unable to store the generated report artifact: %w", err)
	}

	if branchID == nil {
		if raw, ok := filters["branch_id"]; ok {
			switch n := raw.(type) {
			case int64:
				v := n
				branchID = &v
			case int:
				v := int64(n)
				branchID = &v
			case float64:
				v := int64(n)
				branchID = &v
			}
		}
	}

	filterJSON, _ := json.Marshal(filters)
	sum := sha256.Sum256(filterJSON)
	var requesterID *int64
	if requester != nil {
		rid := requester.ID
		requesterID = &rid
	}
	expires := now.Add(7 * 24 * time.Hour)

	artifact := models.ReportArtifact{
		UUID:        id,
		FamilyID:    family.ID,
		BranchID:    branchID,
		RequestedBy: requesterID,
		Type:        reportType,
		Format:      format,
		Filters:     db.JSON[map[string]any]{V: filters},
		FilterHash:  hex.EncodeToString(sum[:]),
		Disk:        "local",
		Path:        storagePath,
		Filename:    filename,
		MimeType:    format.MimeType(),
		Size:        int64(len(contents)),
		ExpiresAt:   &expires,
	}
	if err := model.Create(ctx, &artifact); err != nil {
		return models.ReportArtifact{}, err
	}

	return artifact, nil
}

func normalizeFilters(filters map[string]any) map[string]any {
	out := make(map[string]any, len(filters))
	keys := make([]string, 0, len(filters))
	for k := range filters {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out[k] = filters[k]
	}
	return out
}

func stringFilter(filters map[string]any, key, fallback string) string {
	if filters == nil {
		return fallback
	}
	if v, ok := filters[key].(string); ok && strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}

func formatCellValue(v any) string {
	switch val := v.(type) {
	case nil:
		return ""
	case []any, map[string]any:
		b, err := json.Marshal(val)
		if err != nil {
			return fmt.Sprint(val)
		}
		return string(b)
	default:
		return fmt.Sprint(val)
	}
}

func formatAmount(amount int64) string {
	return fmt.Sprintf("%d.00", amount)
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	lastDash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.TrimRight(b.String(), "-")
}
