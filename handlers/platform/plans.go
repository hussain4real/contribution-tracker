package platform

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/plans"
)

type PlanItem struct {
	ID                 int64     `json:"id"`
	Name               string    `json:"name"`
	Slug               string    `json:"slug"`
	Price              int64     `json:"price"`
	FormattedPrice     string    `json:"formatted_price"`
	MaxMembers         *int64    `json:"max_members"`
	PaystackPlanCode   *string   `json:"paystack_plan_code"`
	Features           []string  `json:"features"`
	FeatureLabels      []string  `json:"feature_labels"`
	IsActive           bool      `json:"is_active"`
	SortOrder          int64     `json:"sort_order"`
	FamiliesCount      int       `json:"families_count"`
	PlanOverridesCount int       `json:"plan_overrides_count"`
	IsAssigned         bool      `json:"is_assigned"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

type PlanFilters struct {
	Active string `json:"active"`
}

type PlanForm struct {
	Name             string   `json:"name"`
	Slug             string   `json:"slug"`
	Price            int64    `json:"price"`
	MaxMembers       *int64   `json:"max_members"`
	PaystackPlanCode *string  `json:"paystack_plan_code"`
	SortOrder        int64    `json:"sort_order"`
	IsActive         *bool    `json:"is_active"`
	Features         []string `json:"features"`
}

func planFormRules(f *PlanForm, ignorePlan *models.PlatformPlan) []validation.FieldRules {
	slugUnique := model.Unique[models.PlatformPlan]("slug")
	if ignorePlan != nil {
		slugUnique = slugUnique.Ignore(ignorePlan)
	}

	return []validation.FieldRules{
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Slug, rule.Required, rule.Max(255), slugUnique),
		rule.Field(&f.Price, rule.Min(0)),
		rule.Field(&f.SortOrder, rule.Min(0)),
		rule.Field(&f.MaxMembers, rule.Min(1)),
		rule.Field(&f.PaystackPlanCode, rule.Max(255)),
	}
}

func PlansIndex(r *web.Request) *web.Response {
	raw, _ := r.Query[PlanFilters]()
	filters := PlanFilters{
		Active: strings.TrimSpace(raw.Active),
	}

	q := model.Query[models.PlatformPlan]().
		WithCount("families", "plan_overrides")

	if active := boolQueryFilter(filters.Active); active != nil {
		q = q.WhereEq("is_active", *active)
	}

	records, err := q.OrderBy("sort_order").
		OrderBy("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	labels := plans.FeatureLabels()
	items := make([]PlanItem, 0, len(records))
	for _, p := range records {
		items = append(items, toPlanItem(p, labels))
	}

	return inertia.Render("Platform/Plans/Index", inertia.Props{
		"plans":         items,
		"featureLabels": labels,
		"filters":       filters,
	})
}

func PlansCreate(r *web.Request) *web.Response {
	return inertia.Render("Platform/Plans/Form", inertia.Props{
		"plan":          nil,
		"featureLabels": plans.FeatureLabels(),
		"isEditing":     false,
	})
}

func PlansStore(r *web.Request) *web.Response {
	var form PlanForm
	if err := r.ValidateInto(&form, planFormRules(&form, nil)...); err != nil {
		return web.Fail(err)
	}

	features, invalid := normalizePlanFeatures(form.Features)
	if invalid != "" {
		return web.Invalid("features", "Unknown plan feature: "+invalid+".")
	}

	isActive := true
	if form.IsActive != nil {
		isActive = *form.IsActive
	}

	now := date.Now(r).UTC()
	plan := models.PlatformPlan{
		Name:             strings.TrimSpace(form.Name),
		Slug:             strings.TrimSpace(form.Slug),
		Price:            form.Price,
		MaxMembers:       form.MaxMembers,
		PaystackPlanCode: cleanOptionalString(form.PaystackPlanCode),
		Features:         &db.JSON[[]string]{V: features},
		IsActive:         &isActive,
		SortOrder:        form.SortOrder,
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	if err := model.Create(r, &plan); err != nil {
		return web.Fail(err)
	}

	flashSuccess(r, `Plan "`+plan.Name+`" has been created.`)
	return web.Redirect("/platform/plans")
}

func PlansEdit(r *web.Request) *web.Response {
	plan, resp := loadRoutePlan(r, true)
	if resp != nil {
		return resp
	}

	labels := plans.FeatureLabels()
	return inertia.Render("Platform/Plans/Form", inertia.Props{
		"plan":          toPlanItem(plan, labels),
		"featureLabels": labels,
		"isEditing":     true,
	})
}

func PlansUpdate(r *web.Request) *web.Response {
	plan, resp := loadRoutePlan(r, false)
	if resp != nil {
		return resp
	}

	var form PlanForm
	if err := r.ValidateInto(&form, planFormRules(&form, &plan)...); err != nil {
		return web.Fail(err)
	}

	features, invalid := normalizePlanFeatures(form.Features)
	if invalid != "" {
		return web.Invalid("features", "Unknown plan feature: "+invalid+".")
	}

	isActive := plan.Active()
	if form.IsActive != nil {
		isActive = *form.IsActive
	}

	if err := model.Update(r, &plan, db.Values{
		"name":               strings.TrimSpace(form.Name),
		"slug":               strings.TrimSpace(form.Slug),
		"price":              form.Price,
		"max_members":        form.MaxMembers,
		"paystack_plan_code": cleanOptionalString(form.PaystackPlanCode),
		"features":           db.JSON[[]string]{V: features},
		"is_active":          isActive,
		"sort_order":         form.SortOrder,
		"updated_at":         date.Now(r).UTC(),
	}); err != nil {
		return web.Fail(err)
	}

	flashSuccess(r, `Plan "`+strings.TrimSpace(form.Name)+`" has been updated.`)
	return web.Redirect("/platform/plans")
}

func PlansToggleActive(r *web.Request) *web.Response {
	plan, resp := loadRoutePlan(r, false)
	if resp != nil {
		return resp
	}

	next := !plan.Active()
	if err := model.Update(r, &plan, db.Values{
		"is_active":  next,
		"updated_at": date.Now(r).UTC(),
	}); err != nil {
		return web.Fail(err)
	}

	status := "deactivated"
	if next {
		status = "activated"
	}
	flashSuccess(r, `Plan "`+plan.Name+`" has been `+status+`.`)
	return web.Back()
}

func PlansDestroy(r *web.Request) *web.Response {
	plan, resp := loadRoutePlan(r, false)
	if resp != nil {
		return resp
	}

	hasFamilies, err := model.Query[models.Family]().
		WhereGroup(func(b *model.Builder[models.Family]) *model.Builder[models.Family] {
			return b.
				WhereEq("platform_plan_id", plan.ID).
				OrWhereEq("platform_plan_override_id", plan.ID)
		}).
		Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if hasFamilies {
		return web.Invalid("plan", "Cannot delete a plan that has families assigned to it.")
	}

	if err := model.Delete(r, &plan); err != nil {
		return web.Fail(err)
	}

	flashSuccess(r, `Plan "`+plan.Name+`" has been deleted.`)
	return web.Redirect("/platform/plans")
}

func loadRoutePlan(r *web.Request, withCounts bool) (models.PlatformPlan, *web.Response) {
	id, ok := parseID(routeParam(r, "plan", "id"))
	if !ok {
		return models.PlatformPlan{}, web.Abort(http.StatusNotFound)
	}

	q := model.Query[models.PlatformPlan]().WhereEq("id", id)
	if withCounts {
		q = q.WithCount("families", "plan_overrides")
	}

	plan, err := q.First(r)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return models.PlatformPlan{}, web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return models.PlatformPlan{}, web.Fail(err)
	}
	return plan, nil
}

func toPlanItem(p models.PlatformPlan, labels map[string]string) PlanItem {
	features := []string{}
	if p.Features != nil && p.Features.V != nil {
		features = slices.Clone(p.Features.V)
	}

	featureLabels := make([]string, 0, len(features))
	for _, key := range features {
		if label, ok := labels[key]; ok {
			featureLabels = append(featureLabels, label)
		} else {
			featureLabels = append(featureLabels, key)
		}
	}

	familiesCount := 0
	if p.FamiliesCount != nil {
		familiesCount = *p.FamiliesCount
	}
	overridesCount := 0
	if p.PlanOverridesCount != nil {
		overridesCount = *p.PlanOverridesCount
	}

	return PlanItem{
		ID:                 p.ID,
		Name:               p.Name,
		Slug:               p.Slug,
		Price:              p.Price,
		FormattedPrice:     p.FormattedPrice(),
		MaxMembers:         p.MaxMembers,
		PaystackPlanCode:   p.PaystackPlanCode,
		Features:           features,
		FeatureLabels:      featureLabels,
		IsActive:           p.Active(),
		SortOrder:          p.SortOrder,
		FamiliesCount:      familiesCount,
		PlanOverridesCount: overridesCount,
		IsAssigned:         familiesCount > 0 || overridesCount > 0,
		CreatedAt:          p.CreatedAt,
		UpdatedAt:          p.UpdatedAt,
	}
}

func normalizePlanFeatures(input []string) ([]string, string) {
	if len(input) == 0 {
		return []string{}, ""
	}
	allowed := plans.FeatureLabels()
	seen := make(map[string]struct{}, len(input))
	out := make([]string, 0, len(input))
	for _, raw := range input {
		key := strings.TrimSpace(raw)
		if key == "" {
			continue
		}
		if _, ok := allowed[key]; !ok {
			return nil, key
		}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, key)
	}
	return out, ""
}

func cleanOptionalString(s *string) *string {
	if s == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
