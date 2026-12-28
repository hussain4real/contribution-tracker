package notifications

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/familymw"
	"app/models"
)

var (
	allChannels       = []string{"mail", "whatsapp", "webpush"}
	allTypes          = []string{"contribution_due", "contribution_follow_up", "campaign_due", "receipt", "proof_update", "dispute_update", "autopay_notice"}
	digestFrequencies = []string{"immediate", "daily", "weekly"}
	hhmmPattern       = regexp.MustCompile(`^\d{2}:\d{2}$`)
)

type FilterQuery struct {
	Status string `json:"status"`
	Type   string `json:"type"`
	Page   int    `json:"page"`
}

type UpdatePreferencesInput struct {
	Channels          []string `json:"channels"`
	ReminderTypes     []string `json:"reminder_types"`
	DigestFrequency   *string  `json:"digest_frequency"`
	QuietHoursEnabled *bool    `json:"quiet_hours_enabled"`
	QuietHoursStart   *string  `json:"quiet_hours_start"`
	QuietHoursEnd     *string  `json:"quiet_hours_end"`
	Timezone          *string  `json:"timezone"`
}

func (f *UpdatePreferencesInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Channels, rule.Each(rule.In("mail", "whatsapp", "webpush"))),
		rule.Field(&f.ReminderTypes, rule.Each(rule.In(
			"contribution_due", "contribution_follow_up", "campaign_due",
			"receipt", "proof_update", "dispute_update", "autopay_notice",
		))),
		rule.Field(&f.DigestFrequency, rule.In("immediate", "daily", "weekly")),
		rule.Field(&f.QuietHoursStart, rule.Regex(`^\d{2}:\d{2}$`)),
		rule.Field(&f.QuietHoursEnd, rule.Regex(`^\d{2}:\d{2}$`)),
		rule.Field(&f.Timezone, rule.Func(func(_ context.Context, field validation.Field) error {
			v, _ := field.Value.(string)
			if v == "" {
				return nil
			}
			if _, err := time.LoadLocation(v); err != nil {
				return field.Fail("The selected timezone is invalid.")
			}
			return nil
		})),
	)
}

type quietHours struct {
	Enabled  bool   `json:"enabled"`
	Start    string `json:"start"`
	End      string `json:"end"`
	Timezone string `json:"timezone"`
}

type memberPreferences struct {
	Channels        []string   `json:"channels"`
	ReminderTypes   []string   `json:"reminder_types"`
	DigestFrequency string     `json:"digest_frequency"`
	QuietHours      quietHours `json:"quiet_hours"`
}

func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	membership := familymw.CurrentMembership(r)
	if user == nil || family == nil || membership == nil {
		return web.Abort(http.StatusForbidden)
	}

	fq, _ := r.Query[FilterQuery]()
	filters := normalizeFilters(fq)
	morph := model.MorphName[models.User]()

	q := model.Query[models.Notification]().
		WhereEq("notifiable_type", morph).
		WhereEq("notifiable_id", user.ID).
		Latest().
		OrderByDesc("id")
	if filters["status"] == "unread" {
		q = q.WhereNull("read_at")
	} else if filters["status"] == "read" {
		q = q.WhereNotNull("read_at")
	}
	if filters["type"] != "all" {
		q = whereNotificationType(r, q, filters["type"])
	}

	page := 1
	if fq.Page > 0 {
		page = fq.Page
	}
	feed, err := q.Paginate(r, pagination.Page{Number: page, Size: 12})
	if err != nil {
		return web.Fail(err)
	}

	feedItems := feed.Items()
	items := make([]map[string]any, 0, len(feedItems))
	for _, n := range feedItems {
		items = append(items, notificationPayload(n))
	}

	summary, err := buildSummary(r, morph, user.ID)
	if err != nil {
		return web.Fail(err)
	}

	prefs := preferencesFromMembership(membership)
	reminderChannels := allChannels
	if membership.ReminderChannels != nil {
		reminderChannels = membership.ReminderChannels.V
		if reminderChannels == nil {
			reminderChannels = []string{}
		}
	}

	from := 0
	to := 0
	if feed.Total() > 0 && len(feedItems) > 0 {
		from = (feed.CurrentPage()-1)*feed.PerPage() + 1
		to = from + len(feedItems) - 1
	}

	return inertia.Render("Notifications/Index", inertia.Props{
		"notificationFeed": map[string]any{
			"data":         items,
			"current_page": feed.CurrentPage(),
			"last_page":    feed.LastPage(),
			"per_page":     feed.PerPage(),
			"total":        feed.Total(),
			"from":         from,
			"to":           to,
		},
		"notificationSummary":     summary,
		"notificationFilters":     filters,
		"reminderChannels":        reminderChannels,
		"notificationPreferences": prefs,
	})
}

func UpdateReminderPreferences(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	membership := familymw.CurrentMembership(r)
	if user == nil || family == nil || membership == nil {
		return web.Abort(http.StatusForbidden)
	}

	form, err := r.Validate[UpdatePreferencesInput]()
	if err != nil {
		return web.Fail(err)
	}

	current := preferencesFromMembership(membership)
	channels := uniqueStrings(filterAllowed(form.Channels, allChannels))
	if form.Channels == nil {
		channels = current.Channels
	}

	reminderTypes := current.ReminderTypes
	if form.ReminderTypes != nil {
		reminderTypes = uniqueStrings(filterAllowed(form.ReminderTypes, allTypes))
	}

	digest := current.DigestFrequency
	if form.DigestFrequency != nil && slices.Contains(digestFrequencies, *form.DigestFrequency) {
		digest = *form.DigestFrequency
	}

	quiet := current.QuietHours
	if form.QuietHoursEnabled != nil {
		quiet.Enabled = *form.QuietHoursEnabled
	}
	if form.QuietHoursStart != nil {
		quiet.Start = *form.QuietHoursStart
	}
	if form.QuietHoursEnd != nil {
		quiet.End = *form.QuietHoursEnd
	}
	if form.Timezone != nil {
		quiet.Timezone = *form.Timezone
	}

	prefsMap := map[string]any{
		"channels":         channels,
		"reminder_types":   reminderTypes,
		"digest_frequency": digest,
		"quiet_hours": map[string]any{
			"enabled":  quiet.Enabled,
			"start":    quiet.Start,
			"end":      quiet.End,
			"timezone": quiet.Timezone,
		},
	}

	if err := model.Update(r, membership, db.Values{
		"reminder_channels":        db.JSON[[]string]{V: channels},
		"notification_preferences": db.JSON[map[string]any]{V: prefsMap},
		"updated_at":               date.Now(r).UTC(),
	}); err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", "Reminder preferences updated.")
}

func MarkAsRead(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusForbidden)
	}

	id, err := uuid.Parse(r.PathValue("notification"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	n, err := model.Query[models.Notification]().WhereEq("id", id).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if n.NotifiableID != user.ID {
		return web.Abort(http.StatusForbidden)
	}

	if n.ReadAt == nil {
		now := date.Now(r).UTC()
		if err := model.Update(r, &n, db.Values{"read_at": now, "updated_at": now}); err != nil {
			return web.Fail(err)
		}
	}

	return web.Back()
}

func MarkAllAsRead(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusForbidden)
	}

	now := date.Now(r).UTC()
	if _, err := db.Table("notifications").
		WhereEq("notifiable_type", model.MorphName[models.User]()).
		WhereEq("notifiable_id", user.ID).
		WhereNull("read_at").
		Update(r, db.Values{"read_at": now, "updated_at": now}); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

func normalizeFilters(q FilterQuery) map[string]string {
	status := "all"
	if q.Status == "unread" || q.Status == "read" {
		status = q.Status
	}
	typ := "all"
	if q.Type == "reminder" || q.Type == "follow_up" {
		typ = q.Type
	}
	return map[string]string{"status": status, "type": typ}
}

func buildSummary(r *web.Request, morph string, userID int64) (map[string]int, error) {
	base := func() *model.Builder[models.Notification] {
		return model.Query[models.Notification]().
			WhereEq("notifiable_type", morph).
			WhereEq("notifiable_id", userID)
	}

	total, err := base().Count(r)
	if err != nil {
		return nil, err
	}
	unread, err := base().WhereNull("read_at").Count(r)
	if err != nil {
		return nil, err
	}
	reminders, err := whereNotificationType(r, base(), "reminder").Count(r)
	if err != nil {
		return nil, err
	}
	followUps, err := whereNotificationType(r, base(), "follow_up").Count(r)
	if err != nil {
		return nil, err
	}

	return map[string]int{
		"total":      total,
		"unread":     unread,
		"read":       total - unread,
		"reminders":  reminders,
		"follow_ups": followUps,
	}, nil
}

func whereNotificationType(r *web.Request, q *model.Builder[models.Notification], typ string) *model.Builder[models.Notification] {
	switch db.From(r).Dialect() {
	case db.Postgres:
		return q.WhereRaw("(data)::jsonb ->> 'type' = ?", typ)
	case db.SQLite:
		return q.WhereRaw("json_extract(data, '$.type') = ?", typ)
	default:
		return q.WhereRaw("json_unquote(json_extract(data, '$.type')) = ?", typ)
	}
}

func notificationPayload(n models.Notification) map[string]any {
	var data any
	if err := json.Unmarshal([]byte(n.Data), &data); err != nil {
		data = map[string]any{}
	}

	var readAt *string
	if n.ReadAt != nil {
		s := n.ReadAt.UTC().Format(time.RFC3339)
		readAt = &s
	}

	return map[string]any{
		"id":         n.ID.String(),
		"type":       n.Type,
		"data":       data,
		"read_at":    readAt,
		"created_at": n.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func preferencesFromMembership(m *models.FamilyMembership) memberPreferences {
	raw := map[string]any{}
	if m.NotificationPreferences != nil && m.NotificationPreferences.V != nil {
		raw = m.NotificationPreferences.V
	}
	fallbackChannels := allChannels
	if m.ReminderChannels != nil {
		fallbackChannels = m.ReminderChannels.V
	}

	channels := fallbackChannels
	if c, ok := stringSliceFromAny(raw["channels"]); ok {
		channels = c
	}
	channels = uniqueStrings(filterAllowed(channels, allChannels))

	types := slices.Clone(allTypes)
	if rawTypes, exists := raw["reminder_types"]; exists {
		if t, ok := stringSliceFromAny(rawTypes); ok {
			types = uniqueStrings(filterAllowed(t, allTypes))
		} else {
			types = []string{}
		}
	}

	digest := "immediate"
	if d, ok := raw["digest_frequency"].(string); ok && slices.Contains(digestFrequencies, d) {
		digest = d
	}

	qh := quietHours{Enabled: false, Start: "22:00", End: "07:00", Timezone: "UTC"}
	if rawQ, ok := raw["quiet_hours"].(map[string]any); ok {
		if e, ok := rawQ["enabled"].(bool); ok {
			qh.Enabled = e
		}
		if s, ok := rawQ["start"].(string); ok && hhmmPattern.MatchString(s) {
			qh.Start = s
		}
		if e, ok := rawQ["end"].(string); ok && hhmmPattern.MatchString(e) {
			qh.End = e
		}
		if tz, ok := rawQ["timezone"].(string); ok {
			if _, err := time.LoadLocation(tz); err == nil {
				qh.Timezone = tz
			}
		}
	}

	return memberPreferences{
		Channels:        channels,
		ReminderTypes:   types,
		DigestFrequency: digest,
		QuietHours:      qh,
	}
}

func stringSliceFromAny(v any) ([]string, bool) {
	switch s := v.(type) {
	case []string:
		return s, true
	case []any:
		out := make([]string, 0, len(s))
		for _, item := range s {
			if str, ok := item.(string); ok {
				out = append(out, str)
			}
		}
		return out, true
	default:
		return nil, false
	}
}

func filterAllowed(items, allowed []string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if slices.Contains(allowed, item) {
			out = append(out, item)
		}
	}
	return out
}

func uniqueStrings(items []string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if !slices.Contains(out, item) {
			out = append(out, item)
		}
	}
	return out
}
