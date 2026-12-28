package feature_test

import (
	"testing"

	"app/tests"
)

func TestPWAResourcesSupportCurrentAndExistingInstalls(t *testing.T) {
	client := tests.New(t)
	for _, path := range []string{"/manifest.webmanifest", "/build/manifest.webmanifest"} {
		client.Get(path).AssertOK().
			AssertHeader("Content-Type", "application/manifest+json").
			AssertHeaderContains("Cache-Control", "no-cache").
			AssertHeaderMissing("Set-Cookie").
			AssertJSONPath("scope", "/").
			AssertJSONPath("start_url", "/dashboard")
	}
	for _, path := range []string{"/web-push-sw.js", "/build/sw.js"} {
		client.Get(path).AssertOK().
			AssertHeaderContains("Content-Type", "javascript").
			AssertHeader("Service-Worker-Allowed", "/").
			AssertHeaderContains("Cache-Control", "no-cache").
			AssertHeaderMissing("Set-Cookie").
			AssertSee("notificationclick")
	}
	client.Get("/offline.html").AssertOK().
		AssertHeaderContains("Content-Type", "text/html").
		AssertHeaderMissing("Set-Cookie").
		AssertSee("Try Again")
}
