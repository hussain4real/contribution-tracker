package feature_test

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tests"
)

const pushPath = "/settings/web-push/subscription"

func pushClient(t *testing.T) *laraveltest.Client {
	t.Helper()
	return tests.New(t, laraveltest.Env(map[string]string{
		"VAPID_PUBLIC_KEY":  "server-public",
		"VAPID_PRIVATE_KEY": "server-private",
		"VAPID_SUBJECT":     "https://familyfund.test",
	}))
}

func TestBrowserPushStatusIsPrivateAndAccountSpecific(t *testing.T) {
	client := pushClient(t)
	member := client.Create(factories.User)
	other := client.Create(factories.User)
	client.GetJSON(pushPath).AssertStatus(http.StatusUnauthorized)

	const first = "https://push.example.test/first"
	const second = "https://push.example.test/second"
	data := map[string]any{
		"userId":   member.ID,
		"endpoint": first,
		"keys":     map[string]string{"p256dh": "device-key", "auth": "device-auth"},
	}
	client.ActingAs(&member).PostJSON(pushPath, data).AssertNoContent()
	client.ActingAs(&member).GetJSON(pushPath).AssertOK().
		AssertHeaderContains("Cache-Control", "no-store").
		AssertJSONPath("userId", member.ID).
		AssertJSONPath("publicKey", "server-public").
		AssertJSONCount("endpointIds", 1).
		AssertJSONPath("endpointIds.0", fmt.Sprintf("%x", sha256.Sum256([]byte(first)))).
		AssertDontSee("push.example.test").
		AssertDontSee("device-key").
		AssertDontSee("device-auth").
		AssertDontSee("server-private")

	client.ActingAs(&other).GetJSON(pushPath).AssertOK().AssertJSONCount("endpointIds", 0)
	client.ActingAs(&other).DeleteJSON(pushPath, map[string]string{"endpoint": first}).AssertStatus(http.StatusConflict)
	client.AssertDatabaseHas("push_subscriptions", db.Values{"subscribable_id": member.ID, "endpoint": first})
	data["endpoint"] = second
	client.ActingAs(&member).PostJSON(pushPath, data).AssertNoContent()
	client.ActingAs(&member).GetJSON(pushPath).AssertJSONCount("endpointIds", 2)
	client.ActingAs(&member).DeleteJSON(pushPath, map[string]any{"endpoint": first, "userId": member.ID}).AssertNoContent()
	client.ActingAs(&member).GetJSON(pushPath).AssertJSONCount("endpointIds", 1).
		AssertJSONPath("endpointIds.0", fmt.Sprintf("%x", sha256.Sum256([]byte(second))))
	client.AssertDatabaseMissing("push_subscriptions", db.Values{"endpoint": first})
}

func TestBrowserPushIgnoresIncompleteSubscriptionsAndRejectsStaleWrites(t *testing.T) {
	client := pushClient(t)
	member := client.Create(factories.User)
	sub := models.PushSubscription{
		SubscribableID:   member.ID,
		SubscribableType: model.MorphName[models.User](),
		Endpoint:         "https://push.example.test/incomplete",
	}
	if err := model.Create(client.Context(), &sub); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&member).GetJSON(pushPath).AssertOK().AssertJSONCount("endpointIds", 0)
	client.ActingAs(&member).PostJSON(pushPath, map[string]string{"endpoint": "invalid"}).AssertInvalid("endpoint")
	data := map[string]any{
		"endpoint": sub.Endpoint,
		"userId":   member.ID + 1,
		"keys":     map[string]string{"p256dh": "public", "auth": "auth"},
	}
	client.ActingAs(&member).PostJSON(pushPath, data).AssertStatus(http.StatusConflict)
	client.ActingAs(&member).DeleteJSON(pushPath, data).AssertStatus(http.StatusConflict)
	client.AssertDatabaseHas("push_subscriptions", db.Values{"endpoint": sub.Endpoint, "public_key": nil})
}

func TestBrowserPushNeedsFullDeliveryConfiguration(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"VAPID_PUBLIC_KEY": "server-public", "VAPID_PRIVATE_KEY": ""}))
	member := client.Create(factories.User)
	client.ActingAs(&member).GetJSON(pushPath).AssertOK().AssertJSONPath("publicKey", "").AssertJSONCount("endpointIds", 0)
	const endpoint = "https://push.example.test/unavailable"
	client.ActingAs(&member).PostJSON(pushPath, map[string]any{
		"endpoint": endpoint,
		"keys":     map[string]string{"p256dh": "public", "auth": "auth"},
	}).AssertStatus(http.StatusServiceUnavailable)
	client.AssertDatabaseMissing("push_subscriptions", db.Values{"endpoint": endpoint})
}
