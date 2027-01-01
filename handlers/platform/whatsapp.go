package platform

import (
	"encoding/json/v2"
	"errors"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

type WhatsAppDeliveryStats struct {
	AttemptsToday      int64   `json:"attempts_today"`
	ConfirmedToday     int64   `json:"confirmed_today"`
	FailedToday        int64   `json:"failed_today"`
	Last7DaysTotal     int64   `json:"last_7_days_total"`
	Last7DaysConfirmed int64   `json:"last_7_days_confirmed"`
	Last7DaysFailed    int64   `json:"last_7_days_failed"`
	ConfirmationRate7d float64 `json:"confirmation_rate_7d"`
}

type WhatsAppMessageItem struct {
	ID            int64                    `json:"id"`
	WAMessageID   *string                  `json:"wa_message_id"`
	Direction     models.WhatsAppDirection `json:"direction"`
	From          *string                  `json:"from"`
	FromMasked    string                   `json:"from_masked"`
	To            *string                  `json:"to"`
	ToMasked      string                   `json:"to_masked"`
	Type          string                   `json:"type"`
	Body          *string                  `json:"body"`
	TemplateName  *string                  `json:"template_name"`
	TemplateLabel string                   `json:"template_label"`
	Status        string                   `json:"status"`
	StatusLabel   string                   `json:"status_label"`
	StatusColor   string                   `json:"status_color"`
	ErrorCode     *string                  `json:"error_code"`
	ErrorMessage  *string                  `json:"error_message"`
	FamilyID      *int64                   `json:"family_id"`
	FamilyName    *string                  `json:"family_name"`
	UserID        *int64                   `json:"user_id"`
	UserName      *string                  `json:"user_name"`
	WATimestamp   *time.Time               `json:"wa_timestamp"`
	ReadAt        *time.Time               `json:"read_at"`
	CreatedAt     time.Time                `json:"created_at"`
	UpdatedAt     time.Time                `json:"updated_at"`
}

type WhatsAppMessageDetail struct {
	WhatsAppMessageItem
	UserEmail *string           `json:"user_email"`
	Payload   map[string]string `json:"payload"`
}

type WhatsAppFilters struct {
	Direction    string `json:"direction"`
	Status       string `json:"status"`
	Template     string `json:"template"`
	TemplateName string `json:"template_name"`
	FamilyID     string `json:"family_id"`
	Family       string `json:"family"`
	Search       string `json:"search"`
	From         string `json:"from"`
	Until        string `json:"until"`
}

type whatsAppSummaryRow struct {
	Total     int64 `db:"total"`
	Confirmed int64 `db:"confirmed"`
	Failed    int64 `db:"failed"`
}

var allowedWhatsAppStatuses = []string{"pending", "sent", "delivered", "read", "played", "failed"}

func WhatsAppIndex(r *web.Request) *web.Response {
	raw, _ := r.Query[WhatsAppFilters]()
	tmpl := strings.TrimSpace(raw.Template)
	if tmpl == "" {
		tmpl = strings.TrimSpace(raw.TemplateName)
	}
	famID := strings.TrimSpace(raw.FamilyID)
	if famID == "" {
		famID = strings.TrimSpace(raw.Family)
	}
	filters := WhatsAppFilters{
		Direction: strings.ToLower(strings.TrimSpace(raw.Direction)),
		Status:    strings.ToLower(strings.TrimSpace(raw.Status)),
		Template:  tmpl,
		FamilyID:  famID,
		Search:    strings.TrimSpace(raw.Search),
		From:      strings.TrimSpace(raw.From),
		Until:     strings.TrimSpace(raw.Until),
	}

	q := model.Query[models.WhatsAppMessage]()

	switch filters.Direction {
	case string(models.WhatsAppDirectionInbound), string(models.WhatsAppDirectionOutbound):
		q = q.WhereEq("direction", filters.Direction)
	default:
		filters.Direction = ""
	}

	if filters.Status != "" {
		selected := filterAllowedStatuses(filters.Status)
		if len(selected) == 1 {
			q = q.WhereEq("status", selected[0])
		} else if len(selected) > 1 {
			q = q.WhereIn("status", selected)
		}
	}

	if filters.Template != "" {
		q = q.WhereEq("template_name", filters.Template)
	}

	if familyID, ok := parseOptionalInt64(filters.FamilyID); ok && familyID != nil {
		q = q.WhereEq("family_id", *familyID)
	}

	if filters.From != "" {
		if t, err := time.Parse("2006-01-02", filters.From); err == nil {
			q = q.WhereGe("created_at", t.UTC())
		}
	}
	if filters.Until != "" {
		if t, err := time.Parse("2006-01-02", filters.Until); err == nil {
			endOfDay := time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 999999999, time.UTC)
			q = q.WhereLe("created_at", endOfDay)
		}
	}

	if filters.Search != "" {
		pattern := containsPattern(filters.Search)
		q = q.WhereGroup(func(b *model.Builder[models.WhatsAppMessage]) *model.Builder[models.WhatsAppMessage] {
			return b.
				WhereRaw(`LOWER("to") LIKE ?`, pattern).
				OrWhereRaw(`LOWER("from") LIKE ?`, pattern).
				OrWhereRaw("LOWER(template_name) LIKE ?", pattern).
				OrWhereRaw("LOWER(wa_message_id) LIKE ?", pattern).
				OrWhereRaw("LOWER(body) LIKE ?", pattern).
				OrWhereRaw("LOWER(error_message) LIKE ?", pattern).
				OrWhereRaw("EXISTS (SELECT 1 FROM users WHERE users.id = whatsapp_messages.user_id AND LOWER(users.name) LIKE ?)", pattern).
				OrWhereRaw("EXISTS (SELECT 1 FROM families WHERE families.id = whatsapp_messages.family_id AND LOWER(families.name) LIKE ?)", pattern)
		})
	}

	page, err := q.OrderByDesc("created_at").
		OrderByDesc("id").
		Paginate(r, r.Page(defaultPageSize))
	if err != nil {
		return web.Fail(err)
	}

	familyNames, userNames, err := loadMessageRelations(r, page.Items())
	if err != nil {
		return web.Fail(err)
	}

	items := page.Appends(url.Values{
		"direction": {filters.Direction},
		"status":    {filters.Status},
		"template":  {filters.Template},
		"family_id": {filters.FamilyID},
		"search":    {filters.Search},
		"from":      {filters.From},
		"until":     {filters.Until},
	}).Map(func(m models.WhatsAppMessage) WhatsAppMessageItem {
		return toWhatsAppItem(m, familyNames, userNames)
	})

	stats, err := computeWhatsAppDeliveryStats(r)
	if err != nil {
		return web.Fail(err)
	}

	type templateRow struct {
		TemplateName string `db:"template_name"`
	}
	templateRows, err := db.Table("whatsapp_messages").
		WhereEq("direction", string(models.WhatsAppDirectionOutbound)).
		WhereNotNull("template_name").
		Distinct().
		Select("template_name").
		OrderBy("template_name").
		Get[templateRow](r)
	if err != nil {
		return web.Fail(err)
	}
	templates := make([]SelectOption, 0, len(templateRows))
	for _, row := range templateRows {
		name := row.TemplateName
		templates = append(templates, SelectOption{
			Value: name,
			Label: headline(&name, name),
		})
	}

	type familyOptRow struct {
		ID   int64  `db:"id"`
		Name string `db:"name"`
	}
	familyRows, err := db.Table("families").
		Select("id", "name").
		OrderBy("name").
		Get[familyOptRow](r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Platform/WhatsApp/Index", inertia.Props{
		"messages":  items,
		"stats":     stats,
		"filters":   filters,
		"templates": templates,
		"families":  familyRows,
	})
}

func WhatsAppShow(r *web.Request) *web.Response {
	id, ok := parseID(routeParam(r, "message", "id"))
	if !ok {
		return web.Abort(http.StatusNotFound)
	}

	msg, err := model.Query[models.WhatsAppMessage]().
		WhereEq("id", id).
		First(r)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}

	familyNames, userNames, err := loadMessageRelations(r, []models.WhatsAppMessage{msg})
	if err != nil {
		return web.Fail(err)
	}

	var userEmail *string
	if msg.UserID != nil {
		u, err := model.Query[models.User]().WhereEq("id", *msg.UserID).First(r)
		if err == nil {
			email := u.Email
			userEmail = &email
		}
	}

	payload := formatWhatsAppPayload(msg.Payload)
	detail := WhatsAppMessageDetail{
		WhatsAppMessageItem: toWhatsAppItem(msg, familyNames, userNames),
		UserEmail:           userEmail,
		Payload:             payload,
	}

	return inertia.Render("Platform/WhatsApp/Show", inertia.Props{
		"message": detail,
	})
}

func computeWhatsAppDeliveryStats(r *web.Request) (WhatsAppDeliveryStats, error) {
	now := date.Now(r).UTC()
	startOfToday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	startOf7d := startOfToday.AddDate(0, 0, -6)

	today, err := deliverySummarySince(r, startOfToday)
	if err != nil {
		return WhatsAppDeliveryStats{}, err
	}
	last7d, err := deliverySummarySince(r, startOf7d)
	if err != nil {
		return WhatsAppDeliveryStats{}, err
	}

	var rate float64
	if last7d.Total > 0 {
		rate = math.Round((float64(last7d.Confirmed)/float64(last7d.Total))*1000) / 10
	}

	return WhatsAppDeliveryStats{
		AttemptsToday:      today.Total,
		ConfirmedToday:     today.Confirmed,
		FailedToday:        today.Failed,
		Last7DaysTotal:     last7d.Total,
		Last7DaysConfirmed: last7d.Confirmed,
		Last7DaysFailed:    last7d.Failed,
		ConfirmationRate7d: rate,
	}, nil
}

func deliverySummarySince(r *web.Request, since time.Time) (whatsAppSummaryRow, error) {
	row, err := db.Table("whatsapp_messages").
		WhereEq("direction", string(models.WhatsAppDirectionOutbound)).
		WhereGe("created_at", since).
		SelectRaw("COUNT(*) AS total, COALESCE(SUM(CASE WHEN status IN ('delivered', 'read', 'played') THEN 1 ELSE 0 END), 0) AS confirmed, COALESCE(SUM(CASE WHEN status = 'failed' THEN 1 ELSE 0 END), 0) AS failed").
		First[whatsAppSummaryRow](r)
	if err != nil && !db.IsNotFound(err) {
		return whatsAppSummaryRow{}, err
	}
	return row, nil
}

func loadMessageRelations(r *web.Request, messages []models.WhatsAppMessage) (map[int64]string, map[int64]string, error) {
	familyNames := make(map[int64]string)
	userNames := make(map[int64]string)

	var familyIDs, userIDs []int64
	seenFamily := make(map[int64]struct{})
	seenUser := make(map[int64]struct{})
	for _, m := range messages {
		if m.FamilyID != nil {
			if _, ok := seenFamily[*m.FamilyID]; !ok {
				seenFamily[*m.FamilyID] = struct{}{}
				familyIDs = append(familyIDs, *m.FamilyID)
			}
		}
		if m.UserID != nil {
			if _, ok := seenUser[*m.UserID]; !ok {
				seenUser[*m.UserID] = struct{}{}
				userIDs = append(userIDs, *m.UserID)
			}
		}
	}

	type nameRow struct {
		ID   int64  `db:"id"`
		Name string `db:"name"`
	}

	if len(familyIDs) > 0 {
		rows, err := db.Table("families").
			WhereIn("id", familyIDs).
			Select("id", "name").
			Get[nameRow](r)
		if err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			familyNames[row.ID] = row.Name
		}
	}

	if len(userIDs) > 0 {
		rows, err := db.Table("users").
			WhereIn("id", userIDs).
			Select("id", "name").
			Get[nameRow](r)
		if err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			userNames[row.ID] = row.Name
		}
	}

	return familyNames, userNames, nil
}

func toWhatsAppItem(m models.WhatsAppMessage, familyNames, userNames map[int64]string) WhatsAppMessageItem {
	var familyName, userName *string
	if m.FamilyID != nil {
		if name, ok := familyNames[*m.FamilyID]; ok {
			familyName = &name
		}
	}
	if m.UserID != nil {
		if name, ok := userNames[*m.UserID]; ok {
			userName = &name
		}
	}

	return WhatsAppMessageItem{
		ID:            m.ID,
		WAMessageID:   m.WAMessageID,
		Direction:     m.Direction,
		From:          m.From,
		FromMasked:    maskPhone(m.From),
		To:            m.To,
		ToMasked:      maskPhone(m.To),
		Type:          m.Type,
		Body:          m.Body,
		TemplateName:  m.TemplateName,
		TemplateLabel: headline(m.TemplateName, "Direct message"),
		Status:        m.Status,
		StatusLabel:   whatsAppStatusLabel(m.Status),
		StatusColor:   whatsAppStatusColor(m.Status),
		ErrorCode:     m.ErrorCode,
		ErrorMessage:  m.ErrorMessage,
		FamilyID:      m.FamilyID,
		FamilyName:    familyName,
		UserID:        m.UserID,
		UserName:      userName,
		WATimestamp:   m.WATimestamp,
		ReadAt:        m.ReadAt,
		CreatedAt:     m.CreatedAt,
		UpdatedAt:     m.UpdatedAt,
	}
}

func whatsAppStatusLabel(status string) string {
	switch status {
	case "pending":
		return "Pending"
	case "sent":
		return "Sent"
	case "delivered":
		return "Delivered"
	case "read":
		return "Read"
	case "played":
		return "Played"
	case "failed":
		return "Failed"
	case "":
		return "Unknown"
	default:
		return strings.ToUpper(status[:1]) + strings.ToLower(status[1:])
	}
}

func whatsAppStatusColor(status string) string {
	switch status {
	case "sent":
		return "info"
	case "delivered", "read", "played":
		return "success"
	case "failed":
		return "danger"
	default:
		return "gray"
	}
}

func filterAllowedStatuses(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		s := strings.ToLower(strings.TrimSpace(part))
		if slices.Contains(allowedWhatsAppStatuses, s) && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

func formatWhatsAppPayload(raw *db.JSON[map[string]any]) map[string]string {
	if raw == nil || len(raw.V) == 0 {
		return map[string]string{}
	}
	out := make(map[string]string, len(raw.V))
	for k, v := range raw.V {
		switch val := v.(type) {
		case nil:
			out[k] = ""
		case bool:
			if val {
				out[k] = "true"
			} else {
				out[k] = "false"
			}
		case string:
			out[k] = val
		default:
			if encoded, err := json.Marshal(val); err == nil {
				out[k] = string(encoded)
			} else {
				out[k] = ""
			}
		}
	}
	return out
}
