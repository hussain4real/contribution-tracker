package feature_test

import (
	"fmt"
	"testing"
	"time"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
)

func TestNotificationFeedAndBellShowHistoricalReminders(t *testing.T) {
	client := newDefaultClient(t)
	family := createFamily(t, client, familyOpts{name: "River Family"})
	member, _ := createUser(t, client, userOpts{role: enums.RoleMember, family: &family})
	other, _ := createUser(t, client, userOpts{role: enums.RoleMember, family: &family})
	own := createContribution(t, client, family, member, 2026, 5, 5000)
	unrelated := createContribution(t, client, family, other, 2026, 5, 5000)

	second := createFamily(t, client, familyOpts{name: "Lake Family"})
	addMembership(t, client, &second, &member, enums.RoleMember, nil)
	otherFamily := createContribution(t, client, second, member, 2026, 4, 5000)

	reminder := `App\Notifications\ContributionReminderNotification`
	rows := []struct{ kind, data string }{
		{reminder, fmt.Sprintf(`{"type":"reminder","family_name":"River Family","period_label":"May 2026","due_date":"2026-05-28","contribution_id":%d,"total_outstanding":5000}`, own.ID)},
		{reminder, fmt.Sprintf(`{"type":"follow_up","period_label":"May 2026","contribution_id":%d}`, unrelated.ID)},
		{reminder, `{"type":"reminder","title":"Your custom title","message":"Saved message","url":"/saved"}`},
		{`App\Notifications\NewType`, `{"title":"  ","period_label":"June 2026"}`},
		{reminder, fmt.Sprintf(`{"type":"reminder","body":"Saved body","contribution_id":%d}`, otherFamily.ID)},
		{reminder, fmt.Sprintf(`{"type":"reminder","period_label":"May 2026","contribution_id":%d}`, own.ID)},
	}
	for i, row := range rows {
		created := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC).Add(-time.Duration(i) * time.Hour)
		n := models.Notification{
			ID: uuid.New(), Type: row.kind, Data: row.data,
			NotifiableType: model.MorphName[models.User](), NotifiableID: member.ID,
			CreatedAt: created, UpdatedAt: created,
		}
		if err := model.Create(client.Context(), &n); err != nil {
			t.Fatal(err)
		}
	}

	url := "/f/" + family.Slug + "/notifications"
	response := client.ActingAs(&member).Get(url).AssertOK().AssertInertia("Notifications/Index")
	for _, path := range []string{"notificationFeed.data.", "notifications.recent."} {
		response.AssertProp(path+"0.data.title", "May 2026 contribution reminder").
			AssertProp(path+"0.data.message", "River Family · Due date 28 May 2026").
			AssertProp(path+"0.data.url", fmt.Sprintf("/f/%s/contributions/%d", family.Slug, own.ID)).
			AssertProp(path+"1.data.title", "May 2026 contribution follow-up").
			AssertPropMissing(path+"1.data.url").
			AssertProp(path+"2.data.title", "Your custom title").
			AssertProp(path+"2.data.message", "Saved message").
			AssertProp(path+"2.data.url", "/saved").
			AssertProp(path+"3.data.title", "FamilyFund update").
			AssertProp(path+"4.data.title", "Contribution reminder").
			AssertProp(path+"4.data.body", "Saved body").
			AssertPropMissing(path+"4.data.message").
			AssertPropMissing(path+"4.data.url").
			AssertProp(path+"5.data.url", fmt.Sprintf("/f/%s/contributions/%d", family.Slug, own.ID))
	}
	response.AssertProp("notificationSummary.unread", len(rows)).
		AssertProp("notifications.unread_count", len(rows))
	client.AssertDatabaseHas("notifications", db.Values{"notifiable_id": member.ID, "data": rows[0].data, "read_at": nil})
	client.ActingAs(&member).Get(url+"?type=follow_up").AssertOK().
		AssertProp("notificationFeed.total", 1).
		AssertProp("notificationFeed.data.0.data.title", "May 2026 contribution follow-up")
}
