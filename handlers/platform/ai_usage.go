package platform

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/agents"
)

type AiUsageFilters struct {
	Days     int    `json:"days"`
	Since    string `json:"since"`
	Group    string `json:"group"`
	FamilyID *int64 `json:"family_id"`
	UserID   *int64 `json:"user_id"`
	Page     int    `json:"page"`
}

type AiUsageTotals struct {
	Requests          int64  `json:"requests"`
	ModelCalls        int64  `json:"model_calls"`
	ToolCalls         int64  `json:"tool_calls"`
	FailedCalls       int64  `json:"failed_calls"`
	InputTokens       int64  `json:"input_tokens"`
	OutputTokens      int64  `json:"output_tokens"`
	TotalTokens       int64  `json:"total_tokens"`
	AudioMilliseconds int64  `json:"audio_milliseconds"`
	EstimatedNanoUSD  *int64 `json:"estimated_nano_usd"`
	EstimatedUSD      string `json:"estimated_usd"`
	UnpricedCalls     int64  `json:"unpriced_calls"`
}

type AiUsageEventRow struct {
	ID                  string    `db:"id" json:"id"`
	OccurredAt          time.Time `db:"occurred_at" json:"occurred_at"`
	Kind                string    `db:"kind" json:"kind"`
	Failed              bool      `db:"failed" json:"failed"`
	Provider            *string   `db:"provider" json:"provider"`
	Model               *string   `db:"model" json:"model"`
	Tool                *string   `db:"tool" json:"tool"`
	InputTokens         int64     `db:"input_tokens" json:"input_tokens"`
	OutputTokens        int64     `db:"output_tokens" json:"output_tokens"`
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
	Days     string `json:"days"`
	Since    string `json:"since"`
	Group    string `json:"group"`
	By       string `json:"by"`
	FamilyID string `json:"family_id"`
	Family   string `json:"family"`
	UserID   string `json:"user_id"`
	User     string `json:"user"`
	Page     string `json:"page"`
}

func AiUsage(r *web.Request) *web.Response {
	q, _ := r.Query[AiUsageQuery]()
	days := parseAiUsageDays(strings.TrimSpace(q.Days))
	since := date.Now(r).UTC().AddDate(0, 0, -days)
	sinceParam := strings.TrimSpace(q.Since)
	if sinceParam != "" {
		if parsed, ok := parseSinceTime(sinceParam); ok {
			since = parsed
		}
	}

	group := strings.TrimSpace(q.Group)
	if group == "" {
		group = strings.TrimSpace(q.By)
	}
	switch group {
	case "family", "user", "tool", "model":
	default:
		group = "family"
	}

	rawFamilyID := strings.TrimSpace(q.FamilyID)
	if rawFamilyID == "" {
		rawFamilyID = strings.TrimSpace(q.Family)
	}
	familyID, ok := parseOptionalInt64(rawFamilyID)
	if !ok {
		familyID = nil
	}
	rawUserID := strings.TrimSpace(q.UserID)
	if rawUserID == "" {
		rawUserID = strings.TrimSpace(q.User)
	}
	userID, ok := parseOptionalInt64(rawUserID)
	if !ok {
		userID = nil
	}

	pageNum := 1
	if raw := strings.TrimSpace(q.Page); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			pageNum = parsed
		}
	}
	if pageNum < 1 {
		pageNum = 1
	} else if pageNum > 10_000 {
		pageNum = 10_000
	}

	report, err := agents.NewAiUsage().Report(r, since, familyID, userID, group, pageNum)
	if err != nil {
		return web.Fail(err)
	}

	eventsQ := db.Table("ai_usage_events").
		LeftJoin("users", "users.id", "=", "ai_usage_events.user_id").
		LeftJoin("families", "families.id", "=", "ai_usage_events.family_id").
		WhereGe("ai_usage_events.occurred_at", since.UTC()).
		SelectRaw("ai_usage_events.id, ai_usage_events.occurred_at, ai_usage_events.kind, ai_usage_events.failed, ai_usage_events.provider, ai_usage_events.model, ai_usage_events.tool, ai_usage_events.input_tokens, ai_usage_events.output_tokens, ai_usage_events.audio_milliseconds, ai_usage_events.latency_milliseconds, ai_usage_events.estimated_nano_usd, ai_usage_events.user_id, users.name AS user_name, ai_usage_events.family_id, families.name AS family_name")
	if familyID != nil {
		eventsQ = eventsQ.WhereEq("ai_usage_events.family_id", *familyID)
	}
	if userID != nil {
		eventsQ = eventsQ.WhereEq("ai_usage_events.user_id", *userID)
	}

	eventsPage, err := eventsQ.
		OrderByDesc("ai_usage_events.occurred_at").
		OrderByDesc("ai_usage_events.id").
		Paginate[AiUsageEventRow](r, r.Page(agents.UsagePageSize))
	if err != nil {
		return web.Fail(err)
	}

	familyStr := ""
	if familyID != nil {
		familyStr = strconv.FormatInt(*familyID, 10)
	}
	userStr := ""
	if userID != nil {
		userStr = strconv.FormatInt(*userID, 10)
	}

	events := eventsPage.Appends(url.Values{
		"days":      {strconv.Itoa(days)},
		"since":     {sinceParam},
		"group":     {group},
		"family_id": {familyStr},
		"user_id":   {userStr},
	}).Map(func(row AiUsageEventRow) AiUsageEventItem {
		return AiUsageEventItem{
			AiUsageEventRow: row,
			EstimatedUSD:    formatCostNanoUSD(row.EstimatedNanoUSD),
		}
	})

	totals := AiUsageTotals{
		Requests:          report.Summary.ModelCalls + report.Summary.ToolCalls,
		ModelCalls:        report.Summary.ModelCalls,
		ToolCalls:         report.Summary.ToolCalls,
		FailedCalls:       report.Summary.FailedCalls,
		InputTokens:       report.Summary.InputTokens,
		OutputTokens:      report.Summary.OutputTokens,
		TotalTokens:       report.Summary.InputTokens + report.Summary.OutputTokens,
		AudioMilliseconds: report.Summary.AudioMilliseconds,
		EstimatedNanoUSD:  report.Summary.EstimatedNanoUSD,
		EstimatedUSD:      formatCostNanoUSD(report.Summary.EstimatedNanoUSD),
		UnpricedCalls:     report.Summary.UnpricedCalls,
	}

	return inertia.Render("Platform/AiUsage", inertia.Props{
		"group":  group,
		"days":   days,
		"since":  since.UTC().Format(time.RFC3339),
		"page":   pageNum,
		"report": report,
		"totals": totals,
		"events": events,
		"filters": AiUsageFilters{
			Days:     days,
			Since:    sinceParam,
			Group:    group,
			FamilyID: familyID,
			UserID:   userID,
			Page:     pageNum,
		},
	})
}

func parseAiUsageDays(raw string) int {
	switch raw {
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
