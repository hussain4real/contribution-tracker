package notifications

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/db"

	"app/models"
)

const contributionReminderType = `App\Notifications\ContributionReminderNotification`

type InboxItem struct {
	ID        string         `json:"id"`
	Type      string         `json:"type"`
	Data      map[string]any `json:"data"`
	ReadAt    *time.Time     `json:"read_at"`
	CreatedAt time.Time      `json:"created_at"`
}

// InboxItems presents the same historical and current notifications in the feed and bell.
func InboxItems(ctx context.Context, rows []models.Notification, userID int64, family *models.Family) ([]InboxItem, error) {
	items := make([]InboxItem, len(rows))
	var ids []int64
	byContribution := make(map[int64][]int)
	for i, row := range rows {
		data := inboxData(row)
		items[i] = InboxItem{ID: row.ID.String(), Type: row.Type, Data: data, ReadAt: row.ReadAt, CreatedAt: row.CreatedAt.UTC()}
		if family == nil || row.Type != contributionReminderType || data["url"] != nil || data["action_url"] != nil {
			continue
		}
		number, ok := data["contribution_id"].(json.Number)
		if !ok {
			continue
		}
		id, err := number.Int64()
		if err != nil || id <= 0 {
			continue
		}
		ids = append(ids, id)
		byContribution[id] = append(byContribution[id], i)
	}
	if len(ids) == 0 {
		return items, nil
	}

	// Legacy reminders lack a URL. The inbox spans families, so the active slug alone isn't enough.
	owned, err := db.Table("contributions").
		WhereEq("family_id", family.ID).
		WhereEq("user_id", userID).
		WhereIn("id", ids).
		Pluck[int64](ctx, "id")
	if err != nil {
		return nil, err
	}
	for _, id := range owned {
		for _, i := range byContribution[id] {
			items[i].Data["url"] = fmt.Sprintf("/f/%s/contributions/%d", family.Slug, id)
		}
	}
	return items, nil
}

func inboxData(row models.Notification) map[string]any {
	var data map[string]any
	decoder := json.NewDecoder(strings.NewReader(row.Data))
	decoder.UseNumber()
	if err := decoder.Decode(&data); err != nil || data == nil {
		data = make(map[string]any)
	}
	text := func(key string) string {
		value, _ := data[key].(string)
		return strings.TrimSpace(value)
	}
	title := text("title")
	if title == "" || title == row.Type {
		data["title"] = "FamilyFund update"
		if row.Type == contributionReminderType {
			kind := "reminder"
			if text("type") == "follow_up" {
				kind = "follow-up"
			}
			if period := text("period_label"); period != "" {
				data["title"] = period + " contribution " + kind
			} else {
				data["title"] = "Contribution " + kind
			}
		}
	}
	if row.Type == contributionReminderType && text("message") == "" && text("body") == "" {
		var details []string
		if family := text("family_name"); family != "" {
			details = append(details, family)
		}
		if due, err := time.Parse(time.DateOnly, text("due_date")); err == nil {
			details = append(details, "Due date "+due.Format("2 Jan 2006"))
		}
		if len(details) > 0 {
			data["message"] = strings.Join(details, " · ")
		}
	}
	return data
}
