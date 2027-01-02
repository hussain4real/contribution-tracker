package platform

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/pagination"
	"go.laravel.com/web"

	"app/agents"
)

type AiUsageFilters struct {
	agents.UsageFilters
	Days      int    `json:"days"`
	Since     string `json:"since"`
	Until     string `json:"until"`
	Group     string `json:"group"`
	GroupPage int    `json:"group_page"`
}

type AiUsageTotals struct {
	agents.UsageStats
	EstimatedUSD string `json:"estimated_usd"`
}

type AiUsageEventRow struct {
	ID                  string    `db:"id" json:"id"`
	OccurredAt          time.Time `db:"occurred_at" json:"occurred_at"`
	Channel             string    `db:"channel" json:"channel"`
	Kind                string    `db:"kind" json:"kind"`
	Failed              bool      `db:"failed" json:"failed"`
	Provider            *string   `db:"provider" json:"provider"`
	Model               *string   `db:"model" json:"model"`
	Tool                *string   `db:"tool" json:"tool"`
	InputTokens         int64     `db:"input_tokens" json:"input_tokens"`
	OutputTokens        int64     `db:"output_tokens" json:"output_tokens"`
	CacheReadTokens     *int64    `db:"cache_read_input_tokens" json:"cache_read_tokens"`
	CacheWriteTokens    *int64    `db:"cache_write_input_tokens" json:"cache_write_tokens"`
	ReasoningTokens     *int64    `db:"reasoning_tokens" json:"reasoning_tokens"`
	AudioMilliseconds   *int64    `db:"audio_milliseconds" json:"audio_milliseconds"`
	LatencyMilliseconds *int64    `db:"latency_milliseconds" json:"latency_milliseconds"`
	EstimatedNanoUSD    *int64    `db:"estimated_nano_usd" json:"estimated_nano_usd"`
	UserID              *int64    `db:"user_id" json:"user_id"`
	UserName            *string   `db:"user_name" json:"user_name"`
	FamilyID            *int64    `db:"family_id" json:"family_id"`
	FamilyName          *string   `db:"family_name" json:"family_name"`
}

type AiUsageEventItem struct {
	AiUsageEventRow
	EstimatedUSD string `json:"estimated_usd"`
}

type AiUsageQuery struct {
	View       string `json:"view"`
	Days       string `json:"days"`
	Since      string `json:"since"`
	Group      string `json:"group"`
	By         string `json:"by"`
	FamilyID   string `json:"family_id"`
	Family     string `json:"family"`
	UserID     string `json:"user_id"`
	User       string `json:"user"`
	Until      string `json:"until"`
	Person     string `json:"person"`
	FamilyName string `json:"family_name"`
	Channel    string `json:"channel"`
	Kind       string `json:"kind"`
	Provider   string `json:"provider"`
	Model      string `json:"model"`
	Tool       string `json:"tool"`
	Status     string `json:"status"`
	Pricing    string `json:"pricing"`
	MinTokens  string `json:"min_tokens"`
	MaxTokens  string `json:"max_tokens"`
	Sort       string `json:"sort"`
	GroupPage  string `json:"group_page"`
}

func usageChoice(raw string, values ...string) string {
	v := strings.TrimSpace(raw)
	if slices.Contains(values, v) {
		return v
	}
	return ""
}

func tokenLimit(raw string) *int64 {
	value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || value < 0 {
		return nil
	}
	return &value
}

func (q AiUsageQuery) filters(now time.Time) AiUsageFilters {
	group := usageChoice(cmp.Or(q.Group, q.By), "channel", "family", "user", "tool", "model", "provider", "kind")
	page, _ := strconv.Atoi(q.GroupPage)
	days := parseAiUsageDays(q.Days)
	familyID, _ := parseOptionalInt64(cmp.Or(q.FamilyID, q.Family))
	userID, _ := parseOptionalInt64(cmp.Or(q.UserID, q.User))
	f := AiUsageFilters{
		Group: cmp.Or(group, "channel"), GroupPage: min(10000, max(1, page)), Days: days,
		UsageFilters: agents.UsageFilters{
			View:     cmp.Or(usageChoice(q.View, "voice"), "calls"),
			FamilyID: familyID, UserID: userID,
			Person: strings.TrimSpace(q.Person), FamilyName: strings.TrimSpace(q.FamilyName),
			Channel:  usageChoice(q.Channel, "whatsapp", "app", "unknown"),
			Kind:     usageChoice(q.Kind, "model", "tool", "transcription", "speech"),
			Provider: strings.TrimSpace(q.Provider), Model: strings.TrimSpace(q.Model), Tool: strings.TrimSpace(q.Tool),
			Status:    usageChoice(q.Status, "success", "failed"),
			Pricing:   usageChoice(q.Pricing, "priced", "unpriced"),
			MinTokens: tokenLimit(q.MinTokens), MaxTokens: tokenLimit(q.MaxTokens),
			Sort: cmp.Or(usageChoice(q.Sort, "tokens", "cost", "latency", "oldest"), "newest"),
		},
	}
	if f.View == "voice" {
		f.Channel = "whatsapp"
	}
	end := now.UTC()
	if until, err := time.Parse(time.DateOnly, strings.TrimSpace(q.Until)); err == nil {
		f.Until = until.Format(time.DateOnly)
		end = until.AddDate(0, 0, 1)
		f.UsageFilters.Until = end
	}
	f.UsageFilters.Since = end.AddDate(0, 0, -days)
	if since, ok := parseSinceTime(strings.TrimSpace(q.Since)); ok {
		f.Since = strings.TrimSpace(q.Since)
		f.UsageFilters.Since = since
	}
	return f
}

func AiUsage(r *web.Request) *web.Response {
	q, _ := r.Query[AiUsageQuery]()
	f := q.filters(date.Now(r))
	report, err := agents.NewAiUsage().Report(r, f.UsageFilters, f.Group, f.GroupPage)
	if err != nil {
		return web.Fail(err)
	}
	options := make(map[string][]string)
	optionCalls := db.Table("ai_usage_events")
	if f.View == "voice" {
		optionCalls = optionCalls.WhereEq("channel", "whatsapp").WhereNotNull("voice_note_id")
	}
	for _, column := range []string{"model", "provider", "tool"} {
		values, err := optionCalls.WhereNotNull(column).Where(column, "!=", "").
			Distinct().OrderBy(column).Pluck[string](r, column)
		if err != nil {
			return web.Fail(err)
		}
		options[column] = values
	}

	props := inertia.Props{
		"group": f.Group, "filters": f, "options": options, "report": report,
		"totals": AiUsageTotals{UsageStats: report.Summary, EstimatedUSD: formatCostNanoUSD(report.Summary.EstimatedNanoUSD)},
	}
	if f.View == "voice" {
		notes, err := voiceNoteUsage(r, f)
		if err != nil {
			return web.Fail(err)
		}
		props["voiceNotes"] = notes
		return inertia.Render("Platform/AiUsage", props)
	}
	eventsQ := usageEvents(f.Query())
	switch f.Sort {
	case "tokens":
		eventsQ = eventsQ.OrderByRaw("(input_tokens + output_tokens) DESC")
	case "cost":
		eventsQ = eventsQ.OrderByRaw("estimated_nano_usd IS NULL").OrderByDesc("estimated_nano_usd")
	case "latency":
		eventsQ = eventsQ.OrderByRaw("latency_milliseconds IS NULL").OrderByDesc("latency_milliseconds")
	}
	if f.Sort == "oldest" {
		eventsQ = eventsQ.OrderBy("occurred_at")
	} else {
		eventsQ = eventsQ.OrderByDesc("occurred_at")
	}

	eventsPage, err := eventsQ.OrderByDesc("ai_usage_events.id").Paginate[AiUsageEventRow](r, r.Page(agents.UsagePageSize))
	if err != nil {
		return web.Fail(err)
	}
	props["events"] = eventsPage.WithQueryString().Map(usageEventItem)
	return inertia.Render("Platform/AiUsage", props)
}

func usageEvents(q *db.Query) *db.Query {
	return q.LeftJoin("users", "users.id", "=", "ai_usage_events.user_id").
		LeftJoin("families", "families.id", "=", "ai_usage_events.family_id").
		SelectRaw(`ai_usage_events.id, occurred_at, ai_usage_events.channel, kind, failed, provider, model, tool,
			input_tokens, output_tokens, cache_read_input_tokens, cache_write_input_tokens, reasoning_tokens,
			audio_milliseconds, latency_milliseconds, estimated_nano_usd, ai_usage_events.user_id, users.name AS user_name,
			ai_usage_events.family_id, families.name AS family_name`)
}

func usageEventItem(row AiUsageEventRow) AiUsageEventItem {
	// PostgreSQL pads shorter identifiers in the fixed-width CHAR(64) column.
	row.ID = strings.TrimRight(row.ID, " ")
	return AiUsageEventItem{AiUsageEventRow: row, EstimatedUSD: formatCostNanoUSD(row.EstimatedNanoUSD)}
}

type voiceNoteItem struct {
	AiUsageTotals
	Steps []AiUsageEventItem `json:"steps"`
}

func voiceNoteUsage(r *web.Request, f AiUsageFilters) (*pagination.Paginator[voiceNoteItem], error) {
	type note struct {
		agents.UsageStats
		ID string `db:"voice_note_id"`
	}
	page, err := f.VoiceNotes().Paginate[note](r, r.Page(agents.UsagePageSize))
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(page.Items()))
	for _, n := range page.Items() {
		ids = append(ids, n.ID)
	}
	type step struct {
		AiUsageEventRow
		NoteID string `db:"voice_note_id"`
	}
	steps := make(map[string][]AiUsageEventItem, len(ids))
	if len(ids) > 0 {
		q := db.Table("ai_usage_events").WhereEq("ai_usage_events.channel", "whatsapp").WhereIn("voice_note_id", ids)
		rows, err := usageEvents(q).Select("voice_note_id").OrderBy("occurred_at").
			OrderByRaw("CASE kind WHEN 'transcription' THEN 0 WHEN 'speech' THEN 2 ELSE 1 END").
			OrderBy("ai_usage_events.id").Get[step](r)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			steps[row.NoteID] = append(steps[row.NoteID], usageEventItem(row.AiUsageEventRow))
		}
	}
	return page.WithQueryString().Map(func(n note) voiceNoteItem {
		return voiceNoteItem{
			AiUsageTotals: AiUsageTotals{UsageStats: n.UsageStats, EstimatedUSD: formatCostNanoUSD(n.EstimatedNanoUSD)},
			Steps:         steps[n.ID],
		}
	}), nil
}

func parseAiUsageDays(raw string) int {
	switch raw {
	case "1":
		return 1
	case "7":
		return 7
	case "90":
		return 90
	default:
		return 30
	}
}

func parseSinceTime(raw string) (time.Time, bool) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.UTC(), true
	}
	if t, err := time.Parse("2006-01-02", raw); err == nil {
		return t.UTC(), true
	}
	return time.Time{}, false
}
