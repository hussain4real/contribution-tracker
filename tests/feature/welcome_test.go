package feature_test

import (
	"testing"

	"go.laravel.com/webtest"

	"app/tests"
)

func TestTheWelcomePageRenders(t *testing.T) {
	client := tests.New(t)

	client.Get("/").
		AssertOK().
		AssertInertia("Welcome").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Has("canRegister").
				Has("availableFeatures").
				Has("pricingPreviewPlans")
		})
}
