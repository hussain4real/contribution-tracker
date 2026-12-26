package family

import (
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/finance"
	"app/models"
)

type ReviewStepForm struct {
	Step string `json:"step"`
}

func (f *ReviewStepForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Step, rule.Required, rule.In("workspace", "rules")),
	)
}

// OnboardingIndex displays the admin setup checklist for a family workspace.
func OnboardingIndex(r *web.Request) *web.Response {
	_, family, resp := adminFamily(r)
	if resp != nil {
		return resp
	}

	guide, err := finance.OnboardingForFamily(r, family)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Family/Onboarding", inertia.Props{
		"guide": guide,
	})
}

// OnboardingReview marks an onboarding review step complete.
func OnboardingReview(r *web.Request) *web.Response {
	_, family, resp := adminFamily(r)
	if resp != nil {
		return resp
	}

	form, err := r.Validate[ReviewStepForm]()
	if err != nil {
		return web.Fail(err)
	}

	if form.Step == "rules" {
		hasCats, err := model.Query[models.FamilyCategory]().
			WhereEq("family_id", family.ID).
			Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if !hasCats {
			return web.Invalid("step", "Add a contribution category before marking the rules as reviewed.")
		}
	}

	column := "details_reviewed_at"
	if form.Step == "rules" {
		column = "contribution_rules_reviewed_at"
	}

	if _, err := model.Query[models.Family]().
		WhereEq("id", family.ID).
		WhereNull(column).
		Update(r, db.Values{column: date.Now(r)}); err != nil {
		return web.Fail(err)
	}

	if urls.Has(r, "family.onboarding") {
		return web.RedirectRoute("family.onboarding", "current_family", family.Slug).
			With("success", "Setup step marked as reviewed.")
	}
	return web.Redirect("/f/"+family.Slug+"/get-started").With("success", "Setup step marked as reviewed.")
}
