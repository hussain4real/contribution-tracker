package agents

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/db"
)

type UsageFilters struct {
	Since, Until time.Time `json:"-"`
	View         string    `json:"view"`
	FamilyID     *int64    `json:"family_id"`
	UserID       *int64    `json:"user_id"`
	Person       string    `json:"person"`
	FamilyName   string    `json:"family_name"`
	Channel      string    `json:"channel"`
	Kind         string    `json:"kind"`
	Provider     string    `json:"provider"`
	Model        string    `json:"model"`
	Tool         string    `json:"tool"`
	Status       string    `json:"status"`
	Pricing      string    `json:"pricing"`
	MinTokens    *int64    `json:"min_tokens"`
	MaxTokens    *int64    `json:"max_tokens"`
	Sort         string    `json:"sort"`
}

// Query applies the same scope to the totals, breakdowns and individual calls.
func (f UsageFilters) Query() *db.Query {
	q := db.Table(aiUsageEventsTable).WhereGe("occurred_at", f.Since.UTC()).
		WhereEqIf(f.View != "voice" && f.Channel != "", "ai_usage_events.channel", f.Channel).
		WhereEqIf(f.Kind != "", "kind", f.Kind).
		WhereEqIf(f.Model != "", "model", f.Model).
		WhereEqIf(f.Provider != "", "provider", f.Provider).
		WhereEqIf(f.Tool != "", "tool", f.Tool).
		WhereEqIf(f.Status != "", "failed", f.Status == "failed")
	if !f.Until.IsZero() {
		q = q.WhereLt("occurred_at", f.Until.UTC())
	}
	if f.FamilyID != nil {
		q = q.WhereEq("ai_usage_events.family_id", *f.FamilyID)
	}
	if f.UserID != nil {
		q = q.WhereEq("ai_usage_events.user_id", *f.UserID)
	}
	if f.Person != "" {
		q = q.WhereIn("ai_usage_events.user_id", db.Table("users").Select("id").WhereLike("name", "%"+f.Person+"%", false))
	}
	if f.FamilyName != "" {
		q = q.WhereIn("ai_usage_events.family_id", db.Table("families").Select("id").WhereLike("name", "%"+f.FamilyName+"%", false))
	}
	if f.MinTokens != nil {
		q = q.WhereRaw("(input_tokens + output_tokens) >= ?", *f.MinTokens)
	}
	if f.MaxTokens != nil {
		q = q.WhereRaw("(input_tokens + output_tokens) <= ?", *f.MaxTokens)
	}
	switch f.Pricing {
	case "priced":
		q = q.WhereNotNull("estimated_nano_usd")
	case "unpriced":
		q = q.Where("kind", "!=", "tool").WhereNull("estimated_nano_usd")
	}
	if f.View == "voice" {
		// A single matching call selects the entire note, even across a date boundary.
		matches := q.WhereEq("ai_usage_events.channel", "whatsapp").WhereNotNull("voice_note_id").Select("voice_note_id")
		return db.Table(aiUsageEventsTable).WhereEq("ai_usage_events.channel", "whatsapp").WhereIn("voice_note_id", matches)
	}
	return q
}

type UsageStats struct {
	People            int64    `db:"people" json:"people"`
	Families          int64    `db:"families" json:"families"`
	Requests          int64    `db:"requests" json:"requests"`
	ModelCalls        int64    `db:"model_calls" json:"model_calls"`
	ToolCalls         int64    `db:"tool_calls" json:"tool_calls"`
	Transcriptions    int64    `db:"transcriptions" json:"transcriptions"`
	SpeechReplies     int64    `db:"speech_replies" json:"speech_replies"`
	FailedCalls       int64    `db:"failed_calls" json:"failed_calls"`
	InputTokens       int64    `db:"input_tokens" json:"input_tokens"`
	OutputTokens      int64    `db:"output_tokens" json:"output_tokens"`
	TotalTokens       int64    `db:"total_tokens" json:"total_tokens"`
	CacheReadTokens   int64    `db:"cache_read_tokens" json:"cache_read_tokens"`
	CacheWriteTokens  int64    `db:"cache_write_tokens" json:"cache_write_tokens"`
	ReasoningTokens   int64    `db:"reasoning_tokens" json:"reasoning_tokens"`
	AudioMilliseconds int64    `db:"audio_milliseconds" json:"audio_milliseconds"`
	AvgLatencyMS      *float64 `db:"avg_latency_ms" json:"avg_latency_ms"`
	EstimatedNanoUSD  *int64   `db:"estimated_nano_usd" json:"estimated_nano_usd"`
	UnpricedCalls     int64    `db:"unpriced_calls" json:"unpriced_calls"`
}

type UsageGroup struct {
	ID       *int64     `json:"id"`
	Label    string     `json:"label"`
	Provider *string    `json:"provider"`
	Stats    UsageStats `json:"stats"`
}

type UsageReport struct {
	Summary UsageStats   `json:"summary"`
	Groups  []UsageGroup `json:"groups"`
	HasMore bool         `json:"hasMore"`
	Family  *string      `json:"family"`
	User    *string      `json:"user"`
}

// Cache and reasoning counts are breakdowns of usage, never additional tokens.
const usageTotalsSQL = `
	COUNT(*) AS requests,
	COUNT(DISTINCT ai_usage_events.user_id) AS people,
	COUNT(DISTINCT ai_usage_events.family_id) AS families,
	COUNT(CASE WHEN kind IN ('model','transcription') THEN 1 END) AS model_calls,
	COUNT(CASE WHEN kind = 'tool' THEN 1 END) AS tool_calls,
	COUNT(CASE WHEN kind = 'transcription' THEN 1 END) AS transcriptions,
	COUNT(CASE WHEN kind = 'speech' THEN 1 END) AS speech_replies,
	COUNT(CASE WHEN failed THEN 1 END) AS failed_calls,
	COALESCE(SUM(input_tokens), 0) AS input_tokens,
	COALESCE(SUM(output_tokens), 0) AS output_tokens,
	COALESCE(SUM(input_tokens + output_tokens), 0) AS total_tokens,
	COALESCE(SUM(cache_read_input_tokens), 0) AS cache_read_tokens,
	COALESCE(SUM(cache_write_input_tokens), 0) AS cache_write_tokens,
	COALESCE(SUM(reasoning_tokens), 0) AS reasoning_tokens,
	COALESCE(SUM(audio_milliseconds), 0) AS audio_milliseconds,
	AVG(latency_milliseconds) AS avg_latency_ms,
	SUM(estimated_nano_usd) AS estimated_nano_usd,
	COUNT(CASE WHEN kind <> 'tool' AND estimated_nano_usd IS NULL THEN 1 END) AS unpriced_calls
`

type usageTotalsRow struct {
	UsageStats
	OwnerID  *int64  `db:"owner_id"`
	Label    *string `db:"label"`
	Provider *string `db:"provider"`
}

func (u *AiUsage) Report(ctx context.Context, f UsageFilters, group string, page int) (*UsageReport, error) {
	summary, err := f.Query().SelectRaw(usageTotalsSQL).First[UsageStats](ctx)
	if err != nil {
		return nil, err
	}
	report := &UsageReport{
		Summary: summary, Groups: []UsageGroup{},
		Family: lookupOwnerName(ctx, "families", f.FamilyID),
		User:   lookupOwnerName(ctx, "users", f.UserID),
	}
	if f.View == "voice" {
		return report, nil
	}
	q := f.Query().SelectRaw(usageTotalsSQL)
	fallback := "Unknown"
	switch group {
	case "family":
		fallback = "No family"
		q = q.LeftJoin("families", "families.id", "=", "ai_usage_events.family_id").
			SelectRaw("ai_usage_events.family_id AS owner_id, families.name AS label").
			GroupBy("ai_usage_events.family_id", "families.name")
	case "user":
		fallback = "Deleted user"
		q = q.LeftJoin("users", "users.id", "=", "ai_usage_events.user_id").
			SelectRaw("ai_usage_events.user_id AS owner_id, users.name AS label").
			GroupBy("ai_usage_events.user_id", "users.name")
	case "tool":
		q = q.WhereEq("kind", "tool").SelectRaw("tool AS label").GroupBy("tool")
	case "model":
		q = q.WhereNotNull("model").SelectRaw("model AS label, provider").GroupBy("provider", "model")
	case "channel":
		q = q.SelectRaw("channel AS label").GroupBy("channel")
	case "provider":
		q = q.WhereNotNull("provider").SelectRaw("provider AS label").GroupBy("provider")
	case "kind":
		q = q.SelectRaw("kind AS label").GroupBy("kind")
	default:
		return nil, fmt.Errorf("unsupported usage report group %q", group)
	}

	q = f.orderGroups(q).OrderByDesc("requests").OrderBy("label")
	if group == "family" || group == "user" {
		q = q.OrderBy("owner_id")
	} else if group == "model" {
		q = q.OrderBy("provider")
	}

	rows, err := q.Offset((max(page, 1) - 1) * UsagePageSize).Limit(UsagePageSize + 1).Get[usageTotalsRow](ctx)
	if err != nil {
		return nil, err
	}
	report.HasMore = len(rows) > UsagePageSize
	for _, row := range rows[:min(UsagePageSize, len(rows))] {
		label := fallback
		if row.Label != nil && *row.Label != "" {
			label = *row.Label
		}
		report.Groups = append(report.Groups, UsageGroup{
			ID: row.OwnerID, Label: label, Provider: row.Provider, Stats: row.UsageStats,
		})
	}
	return report, nil
}

// VoiceNotes groups before pagination so a note's calls cannot straddle pages.
func (f UsageFilters) VoiceNotes() *db.Query {
	f.View = "voice"
	q := f.Query().Select("voice_note_id").SelectRaw(usageTotalsSQL).GroupBy("voice_note_id")
	if f.Sort == "newest" {
		// Sort by the displayed start time, even when two notes finish out of order.
		return q.OrderByRaw("MIN(occurred_at) DESC").OrderBy("voice_note_id")
	}
	return f.orderGroups(q).OrderBy("voice_note_id")
}

func (f UsageFilters) orderGroups(q *db.Query) *db.Query {
	switch f.Sort {
	case "newest":
		return q.OrderByRaw("MAX(occurred_at) DESC")
	case "oldest":
		return q.OrderByRaw("MIN(occurred_at) ASC")
	case "tokens":
		return q.OrderByDesc("total_tokens")
	case "cost":
		return q.OrderByRaw("SUM(estimated_nano_usd) IS NULL").OrderByDesc("estimated_nano_usd")
	case "latency":
		return q.OrderByRaw("AVG(latency_milliseconds) IS NULL").OrderByDesc("avg_latency_ms")
	}
	return q
}

func lookupOwnerName(ctx context.Context, table string, id *int64) *string {
	if id == nil {
		return nil
	}
	type nameRow struct {
		Name string `db:"name"`
	}
	row, err := db.Table(table).WhereEq("id", *id).Select("name").First[nameRow](ctx)
	if err != nil || row.Name == "" {
		fallback := fmt.Sprintf("#%d", *id)
		return &fallback
	}
	return &row.Name
}
