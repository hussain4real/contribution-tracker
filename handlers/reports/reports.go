package reports

import (
	"fmt"
	"math"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"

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
	"app/policies"
	"app/reports"
)

type IndexQuery struct {
	BranchID *int64 `json:"branch_id"`
}

type PeriodQuery struct {
	Year     int    `json:"year"`
	Month    int    `json:"month"`
	BranchID *int64 `json:"branch_id"`
}

type ExportQuery struct {
	Type     string `json:"type"`
	Format   string `json:"format"`
	Year     *int   `json:"year"`
	Month    *int   `json:"month"`
	DateFrom string `json:"date_from"`
	DateTo   string `json:"date_to"`
	MemberID *int64 `json:"member_id"`
	BranchID *int64 `json:"branch_id"`
	Category string `json:"category"`
	Status   string `json:"status"`
}

type StoreScheduleForm struct {
	Name       string         `json:"name"`
	ReportType string         `json:"report_type"`
	Format     string         `json:"format"`
	Frequency  string         `json:"frequency"`
	Timezone   string         `json:"timezone"`
	NextRunAt  string         `json:"next_run_at"`
	Filters    map[string]any `json:"filters"`
	Channels   []string       `json:"channels"`
	Recipients []string       `json:"recipients"`
	BranchID   *int64         `json:"branch_id"`
}

func (f *StoreScheduleForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.ReportType, rule.Required),
		rule.Field(&f.Format, rule.Required),
		rule.Field(&f.Frequency, rule.Required),
		rule.Field(&f.Timezone, rule.Required, rule.Max(64)),
		rule.Field(&f.NextRunAt, rule.Required),
		rule.Field(&f.Channels, rule.Required, rule.Min(1)),
		rule.Field(&f.Recipients, rule.Required, rule.Min(1)),
	)
}

// Index renders the reporting dashboard with options, members, and active schedules.
func Index(r *web.Request) *web.Response {
	user, family, resp := authorizeReports(r)
	if resp != nil {
		return resp
	}

	query, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}
	branchIDs, err := finance.ResolveReadBranchIDs(r, user, family, query.BranchID, true)
	if err != nil {
		return web.Fail(err)
	}

	now := date.Now(r)
	currentYear := now.Year()
	years := make([]int, 0, 6)
	for y := currentYear - 5; y <= currentYear; y++ {
		years = append(years, y)
	}

	reportTypes := make([]map[string]string, 0)
	for _, t := range enums.AllReportTypes() {
		if t == enums.ReportTypeReceipt {
			continue
		}
		reportTypes = append(reportTypes, map[string]string{"value": string(t), "label": t.Label()})
	}
	formats := make([]map[string]string, 0)
	for _, f := range enums.AllReportFormats() {
		formats = append(formats, map[string]string{"value": string(f), "label": strings.ToUpper(string(f))})
	}
	frequencies := make([]map[string]string, 0)
	for _, fq := range enums.AllReportScheduleFrequencies() {
		frequencies = append(frequencies, map[string]string{"value": string(fq), "label": headline(string(fq))})
	}

	mq := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereNull("archived_at").
		With("user")
	if branchIDs != nil {
		if len(branchIDs) == 0 {
			mq = mq.WhereRaw("1 = 0")
		} else {
			mq = mq.WhereIn("primary_branch_id", branchIDs)
		}
	}
	mems, err := mq.Get(r)
	if err != nil {
		return web.Fail(err)
	}
	members := make([]map[string]any, 0, len(mems))
	for _, m := range mems {
		members = append(members, map[string]any{"id": m.UserID, "name": m.DisplayName()})
	}
	slices.SortFunc(members, func(a, b map[string]any) int {
		return strings.Compare(strings.ToLower(a["name"].(string)), strings.ToLower(b["name"].(string)))
	})

	sq := model.Query[models.ReportSchedule]().WhereEq("family_id", family.ID).OrderByDesc("id")
	if branchIDs != nil {
		if len(branchIDs) == 0 {
			sq = sq.WhereRaw("1 = 0")
		} else {
			sq = sq.WhereIn("branch_id", branchIDs)
		}
	}
	schedRows, err := sq.Get(r)
	if err != nil {
		return web.Fail(err)
	}
	schedules := make([]map[string]any, 0, len(schedRows))
	for _, s := range schedRows {
		delCount, _ := model.Query[models.ReportDelivery]().WhereEq("report_schedule_id", s.ID).Count(r)
		schedules = append(schedules, map[string]any{
			"id":               s.ID,
			"name":             s.Name,
			"report_type":      s.ReportType.Label(),
			"format":           strings.ToUpper(string(s.Format)),
			"frequency":        headline(string(s.Frequency)),
			"next_run_at":      s.NextRunAt.UTC().Format(time.RFC3339),
			"deliveries_count": delCount,
			"is_active":        s.IsActive,
		})
	}

	return inertia.Render("Reports/Index", inertia.Props{
		"years":              years,
		"current_year":       currentYear,
		"current_month":      int(now.Month()),
		"selected_branch_id": query.BranchID,
		"report_types":       reportTypes,
		"formats":            formats,
		"frequencies":        frequencies,
		"members":            members,
		"schedules":          schedules,
	})
}

// Monthly renders the monthly contribution summary report.
func Monthly(r *web.Request) *web.Response {
	user, family, resp := authorizeReports(r)
	if resp != nil {
		return resp
	}

	query, err := r.Query[PeriodQuery]()
	if err != nil {
		return web.Fail(err)
	}
	now := date.Now(r)
	year := query.Year
	if year < 2000 || year > 2100 {
		year = now.Year()
	}
	month := query.Month
	if month < 1 || month > 12 {
		month = int(now.Month())
	}

	branchIDs, err := finance.ResolveReadBranchIDs(r, user, family, query.BranchID, true)
	if err != nil {
		return web.Fail(err)
	}

	review, err := finance.BuildContributionReview(r, family, finance.ContributionReviewFilters{
		Year:      int64(year),
		Month:     int64(month),
		BranchIDs: branchIDs,
	})
	if err != nil {
		return web.Fail(err)
	}

	byCategory := make(map[string]map[string]any)
	for _, row := range review.Rows {
		slug := row.Category
		if slug == "" {
			slug = "uncategorized"
		}
		entry, ok := byCategory[slug]
		if !ok {
			label := row.CategoryLabel
			if label == "" {
				label = "Uncategorized"
			}
			entry = map[string]any{
				"label":       label,
				"expected":    int64(0),
				"collected":   int64(0),
				"outstanding": int64(0),
				"count":       0,
			}
			byCategory[slug] = entry
		}
		entry["expected"] = entry["expected"].(int64) + row.ExpectedAmount
		entry["collected"] = entry["collected"].(int64) + row.PaidAmount
		entry["outstanding"] = entry["outstanding"].(int64) + row.Balance
		entry["count"] = entry["count"].(int) + 1
	}

	monthDate := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	return inertia.Render("Reports/Monthly", inertia.Props{
		"year":        year,
		"month":       month,
		"month_name":  monthDate.Format("January"),
		"summary":     review.Summary,
		"by_category": byCategory,
		"members":     review.Rows,
	})
}

// Annual renders the annual contribution summary across all 12 months.
func Annual(r *web.Request) *web.Response {
	user, family, resp := authorizeReports(r)
	if resp != nil {
		return resp
	}

	query, err := r.Query[PeriodQuery]()
	if err != nil {
		return web.Fail(err)
	}
	year := query.Year
	if year < 2000 || year > 2100 {
		year = date.Now(r).Year()
	}

	branchIDs, err := finance.ResolveReadBranchIDs(r, user, family, query.BranchID, true)
	if err != nil {
		return web.Fail(err)
	}

	cq := model.Query[models.Contribution]().
		WhereEq("family_id", family.ID).
		WhereEq("year", year)
	if branchIDs != nil {
		if len(branchIDs) == 0 {
			cq = cq.WhereRaw("1 = 0")
		} else {
			cq = cq.WhereIn("branch_id", branchIDs)
		}
	}
	contribs, err := cq.Get(r)
	if err != nil {
		return web.Fail(err)
	}

	paidByContrib := make(map[int64]int64, len(contribs))
	if len(contribs) > 0 {
		ids := make([]int64, 0, len(contribs))
		for _, c := range contribs {
			ids = append(ids, c.ID)
		}
		payments, _ := model.Query[models.Payment]().WhereIn("contribution_id", ids).Get(r)
		for _, p := range payments {
			paidByContrib[p.ContributionID] += p.Amount
		}
	}

	monthly := make([]map[string]any, 0, 12)
	var totalExpected, totalCollected int64
	byCategory := make(map[string]map[string]any)

	for m := 1; m <= 12; m++ {
		var mExp, mCol int64
		count := 0
		for _, c := range contribs {
			if c.Month != int64(m) {
				continue
			}
			count++
			paid := paidByContrib[c.ID]
			mExp += c.ExpectedAmount
			mCol += paid

			slug := "uncategorized"
			if c.CategorySlug != nil && *c.CategorySlug != "" {
				slug = *c.CategorySlug
			}
			label := "Uncategorized"
			if c.CategoryName != nil && *c.CategoryName != "" {
				label = *c.CategoryName
			}
			entry, ok := byCategory[slug]
			if !ok {
				entry = map[string]any{
					"label":       label,
					"expected":    int64(0),
					"collected":   int64(0),
					"outstanding": int64(0),
					"count":       0,
				}
				byCategory[slug] = entry
			}
			entry["expected"] = entry["expected"].(int64) + c.ExpectedAmount
			entry["collected"] = entry["collected"].(int64) + paid
			entry["outstanding"] = entry["outstanding"].(int64) + (c.ExpectedAmount - paid)
			entry["count"] = entry["count"].(int) + 1
		}
		mOut := mExp - mCol
		rate := 0.0
		if mExp > 0 {
			rate = math.Round((float64(mCol)/float64(mExp))*1000) / 10
		}
		md := time.Date(year, time.Month(m), 1, 0, 0, 0, 0, time.UTC)
		monthly = append(monthly, map[string]any{
			"month":              m,
			"month_name":         md.Format("January"),
			"short_name":         md.Format("Jan"),
			"expected":           mExp,
			"collected":          mCol,
			"outstanding":        mOut,
			"collection_rate":    rate,
			"contribution_count": count,
		})
		totalExpected += mExp
		totalCollected += mCol
	}

	totalRate := 0.0
	if totalExpected > 0 {
		totalRate = math.Round((float64(totalCollected)/float64(totalExpected))*1000) / 10
	}

	return inertia.Render("Reports/Annual", inertia.Props{
		"year":              year,
		"monthly_breakdown": monthly,
		"total": map[string]any{
			"expected":        totalExpected,
			"collected":       totalCollected,
			"outstanding":     totalExpected - totalCollected,
			"collection_rate": totalRate,
		},
		"by_category": byCategory,
	})
}

// Export generates and downloads a CSV or PDF report artifact.
func Export(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusForbidden)
	}
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}

	query, err := r.Query[ExportQuery]()
	if err != nil {
		return web.Fail(err)
	}

	reportType := enums.ReportType(strings.TrimSpace(query.Type))
	if reportType == "" {
		reportType = enums.ReportTypeContributionRegister
	}
	if !reportType.Valid() || reportType == enums.ReportTypeReceipt {
		return web.Invalid("type", "Select a valid report type.")
	}

	format := enums.ReportFormat(strings.ToLower(strings.TrimSpace(query.Format)))
	if format == "" {
		format = enums.ReportFormatCsv
	}
	if !format.Valid() {
		return web.Invalid("format", "Select a valid report format.")
	}

	isSelfStatement := reportType == enums.ReportTypeMemberStatement && query.MemberID != nil && *query.MemberID == user.ID
	if !isSelfStatement {
		if !user.HasFamilyPermission(enums.FamilyPermissionExportsDownload, family) {
			canReport, err := policies.CanGenerateReports(r, user, family)
			if err != nil {
				return web.Fail(err)
			}
			if !canReport {
				return web.Abort(http.StatusForbidden)
			}
		}
	}

	filters := map[string]any{}
	if query.Year != nil {
		filters["year"] = *query.Year
	}
	if query.Month != nil {
		filters["month"] = *query.Month
	}
	if query.DateFrom != "" {
		filters["date_from"] = query.DateFrom
	}
	if query.DateTo != "" {
		filters["date_to"] = query.DateTo
	}
	if query.MemberID != nil {
		filters["member_id"] = *query.MemberID
	}
	if query.Category != "" {
		filters["category"] = query.Category
	}
	if query.Status != "" {
		filters["status"] = query.Status
	}

	if !isSelfStatement {
		branchIDs, err := finance.ResolveReadBranchIDs(r, user, family, query.BranchID, true)
		if err != nil {
			return web.Fail(err)
		}
		if query.BranchID != nil {
			filters["branch_id"] = *query.BranchID
		}
		if branchIDs != nil {
			filters["branch_ids"] = branchIDs
		}
		if query.MemberID != nil {
			if target, err := model.Query[models.FamilyMembership]().
				WhereEq("family_id", family.ID).
				WhereEq("user_id", *query.MemberID).
				First(r); err == nil {
				if err := finance.EnsureBranchAccessible(r, user, family, target.PrimaryBranchID, true); err != nil {
					return web.Fail(err)
				}
			}
		}
	}

	data := buildReportData(r, family, reportType, filters)
	artifact, err := reports.NewReportArtifactService().Generate(r, family, reportType, format, filters, data, user)
	if err != nil {
		return web.Fail(err)
	}

	return downloadArtifact(r, &artifact)
}

// ArtifactShow downloads an authorized stored report artifact.
func ArtifactShow(r *web.Request) *web.Response {
	artifact, err := model.FromRoute[models.ReportArtifact](r, "reportArtifact")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.ViewReportArtifact(&artifact)); err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil || artifact.FamilyID != family.ID {
		return web.Abort(http.StatusForbidden)
	}
	if artifact.ExpiresAt != nil && artifact.ExpiresAt.Before(date.Now(r)) {
		return web.Abort(http.StatusGone)
	}

	isSelf := (artifact.Type == enums.ReportTypeMemberStatement || artifact.Type == enums.ReportTypeReceipt) &&
		artifact.Filters.V != nil && fmt.Sprint(artifact.Filters.V["member_id"]) == fmt.Sprint(user.ID)
	if !isSelf {
		if err := finance.EnsureBranchAccessible(r, user, family, artifact.BranchID, true); err != nil {
			return web.Fail(err)
		}
	}

	return downloadArtifact(r, &artifact)
}

// Delivery serves a public signed report delivery download link.
func Delivery(r *web.Request) *web.Response {
	if !r.HasValidSignature() {
		return web.Abort(http.StatusForbidden)
	}

	delivery, err := model.FromRoute[models.ReportDelivery](r, "reportDelivery")
	if err != nil {
		return web.Fail(err)
	}
	if delivery.ReportArtifactID == nil {
		return web.Abort(http.StatusNotFound)
	}

	artifact, err := model.Query[models.ReportArtifact]().WhereEq("id", *delivery.ReportArtifactID).First(r)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if artifact.ExpiresAt != nil && artifact.ExpiresAt.Before(date.Now(r)) {
		return web.Abort(http.StatusGone)
	}

	if user := models.CurrentUser(r); user != nil {
		if family, err := model.Query[models.Family]().WhereEq("id", artifact.FamilyID).First(r); err == nil {
			inFamily, _ := model.Query[models.FamilyMembership]().
				WhereEq("family_id", family.ID).
				WhereEq("user_id", user.ID).
				WhereNull("archived_at").
				Exists(r)
			if inFamily {
				branchID := delivery.BranchID
				if branchID == nil {
					branchID = artifact.BranchID
				}
				if err := finance.EnsureBranchAccessible(r, user, &family, branchID, true); err != nil {
					return web.Fail(err)
				}
			}
		}
	}

	return downloadArtifact(r, &artifact)
}

// ScheduleStore creates a recurring report schedule.
func ScheduleStore(r *web.Request) *web.Response {
	user, family, resp := authorizeReports(r)
	if resp != nil {
		return resp
	}

	form, err := r.Validate[StoreScheduleForm]()
	if err != nil {
		return web.Fail(err)
	}
	reportType := enums.ReportType(form.ReportType)
	if !reportType.Valid() || reportType == enums.ReportTypeReceipt {
		return web.Invalid("report_type", "Select a valid report type.")
	}
	format := enums.ReportFormat(form.Format)
	if !format.Valid() {
		return web.Invalid("format", "Select a valid format.")
	}
	freq := enums.ReportScheduleFrequency(form.Frequency)
	if !freq.Valid() {
		return web.Invalid("frequency", "Select a valid schedule frequency.")
	}
	loc, err := time.LoadLocation(form.Timezone)
	if err != nil {
		return web.Invalid("timezone", "Enter a valid timezone.")
	}
	nextRunLocal, err := time.ParseInLocation("2006-01-02T15:04", form.NextRunAt, loc)
	if err != nil {
		nextRunLocal, err = time.Parse(time.RFC3339, form.NextRunAt)
		if err != nil {
			return web.Invalid("next_run_at", "Enter a valid next run date and time.")
		}
	}

	filters := form.Filters
	if filters == nil {
		filters = map[string]any{}
	}
	branchID := form.BranchID
	if family.BranchesEnabled {
		branchIDs, err := finance.ResolveReadBranchIDs(r, user, family, branchID, true)
		if err != nil {
			return web.Fail(err)
		}
		if branchID == nil && len(branchIDs) > 0 {
			id := branchIDs[0]
			branchID = &id
		}
		if branchID != nil {
			filters["branch_id"] = *branchID
		}
	}

	uid := user.ID
	schedule := models.ReportSchedule{
		FamilyID:   family.ID,
		BranchID:   branchID,
		CreatedBy:  &uid,
		Name:       strings.TrimSpace(form.Name),
		ReportType: reportType,
		Format:     format,
		Filters:    db.JSON[map[string]any]{V: filters},
		Channels:   db.JSON[[]string]{V: form.Channels},
		Recipients: db.JSON[[]string]{V: form.Recipients},
		Frequency:  freq,
		Timezone:   form.Timezone,
		NextRunAt:  nextRunLocal.UTC(),
		IsActive:   true,
	}
	if err := model.Create(r, &schedule); err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", "Report schedule created.")
}

// ScheduleDestroy removes a recurring report schedule.
func ScheduleDestroy(r *web.Request) *web.Response {
	schedule, err := model.FromRoute[models.ReportSchedule](r, "reportSchedule")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.DeleteReportSchedule(&schedule)); err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &schedule); err != nil {
		return web.Fail(err)
	}
	return web.Back().With("success", "Report schedule removed.")
}

func buildReportData(r *web.Request, family *models.Family, reportType enums.ReportType, filters map[string]any) reports.ReportData {
	data := reports.ReportData{
		Title:   reportType.Label(),
		Filters: filters,
	}
	switch reportType {
	case enums.ReportTypeExpenseTotals:
		data.Columns = []reports.ReportColumn{
			{Key: "spent_at", Label: "Date"},
			{Key: "description", Label: "Description"},
			{Key: "amount", Label: "Amount"},
		}
		rows, _ := model.Query[models.Expense]().
			WhereEq("family_id", family.ID).
			WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = expenses.id)", audit.MorphExpense).
			OrderByDesc("spent_at").
			Get(r)
		for _, e := range rows {
			data.Rows = append(data.Rows, map[string]any{
				"spent_at":    e.SpentAt.String(),
				"description": e.Description,
				"amount":      e.Amount,
			})
		}
	default:
		data.Columns = []reports.ReportColumn{
			{Key: "period", Label: "Period"},
			{Key: "expected_amount", Label: "Expected"},
			{Key: "status", Label: "Status"},
		}
		rows, _ := model.Query[models.Contribution]().
			WhereEq("family_id", family.ID).
			OrderByDesc("year").
			OrderByDesc("month").
			Get(r)
		now := date.Now(r).UTC()
		for _, c := range rows {
			data.Rows = append(data.Rows, map[string]any{
				"period":          fmt.Sprintf("%04d-%02d", c.Year, c.Month),
				"expected_amount": c.ExpectedAmount,
				"status":          string(c.Status(now)),
			})
		}
	}
	return data
}

func downloadArtifact(r *web.Request, artifact *models.ReportArtifact) *web.Response {
	if !isSafeStoragePath(artifact.Path) {
		return web.Abort(http.StatusNotFound)
	}
	diskName := artifact.Disk
	if diskName == "" {
		diskName = "local"
	}
	disk := storage.Use(diskName)
	exists, err := disk.Exists(r, artifact.Path)
	if err != nil || !exists {
		return web.Abort(http.StatusNotFound)
	}
	filename := filepath.Base(strings.ReplaceAll(artifact.Filename, "\\", "/"))
	return web.DiskDownload(disk, artifact.Path, filename).
		WithHeader("Content-Type", artifact.MimeType).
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

func authorizeReports(r *web.Request) (*models.User, *models.Family, *web.Response) {
	user := models.CurrentUser(r)
	if user == nil {
		return nil, nil, web.Abort(http.StatusForbidden)
	}
	family := currentFamily(r, user)
	if family == nil {
		return nil, nil, web.Abort(http.StatusForbidden)
	}
	ok, err := policies.CanGenerateReports(r, user, family)
	if err != nil {
		return nil, nil, web.Fail(err)
	}
	if !ok {
		return nil, nil, web.Abort(http.StatusForbidden)
	}
	return user, family, nil
}

func currentFamily(r *web.Request, user *models.User) *models.Family {
	if f := familymw.CurrentFamily(r); f != nil {
		return f
	}
	if user == nil {
		return nil
	}
	if user.CurrentFamily != nil {
		return user.CurrentFamily
	}
	return user.Family
}

func headline(s string) string {
	parts := strings.Split(strings.ReplaceAll(s, "_", " "), " ")
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}
