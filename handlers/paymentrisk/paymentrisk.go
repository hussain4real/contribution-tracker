package paymentrisk

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/feature"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/enums"
	"app/familymw"
	"app/features"
	"app/models"
	"app/paymentrisk"
	"app/plans"
	"app/policies"
)

const refreshUnavailableMessage = "Payment-risk insights are temporarily unavailable. No predictions were changed."

type IndexQuery struct {
	Period string `json:"period"`
	Band   string `json:"band"`
}

type RefreshForm struct {
	Period string `json:"period"`
}

func (f *RefreshForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Period, rule.Required, rule.Regex(`^\d{4}-(0[1-9]|1[0-2])$`)),
	)
}

type predictionRow struct {
	ContributionID int64    `json:"contribution_id"`
	MemberName     string   `json:"member_name"`
	Period         string   `json:"period"`
	Amount         int64    `json:"amount"`
	DueDate        string   `json:"due_date"`
	CutoffAt       string   `json:"cutoff_at"`
	Probability    *float64 `json:"probability"`
	AdvisoryBand   *string  `json:"advisory_band"`
	HistoryTier    string   `json:"history_tier"`
	HistoryPeriods int      `json:"history_periods"`
	Factors        []string `json:"factors"`
	Warning        string   `json:"warning"`
}

// Index renders the officer-only advisory payment-risk view.
func Index(r *web.Request) *web.Response {
	family, resp := authorizeAccess(r)
	if resp != nil {
		return resp
	}

	query, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}

	period := strings.TrimSpace(query.Period)
	if period == "" {
		period = date.Now(r).Format("2006-01")
	}
	year, month, ok := parsePeriod(period)
	if !ok {
		return web.Invalid("period", "Period must be in YYYY-MM format.")
	}

	var bandFilter *string
	if b := strings.TrimSpace(query.Band); b != "" {
		ab := enums.PaymentRiskAdvisoryBand(b)
		if !ab.Valid() {
			return web.Invalid("band", "The selected advisory band is invalid.")
		}
		bandFilter = &b
	}

	readiness := paymentrisk.NewPaymentRiskReadinessService(nil).Inspect(r)
	rows := make([]predictionRow, 0)
	priorityCount := 0
	routineCount := 0
	unavailableCount := 0

	if readiness.Readiness.Status == "ready" && readiness.ModelVersionID != nil {
		contributions, err := model.Query[models.Contribution]().
			WhereEq("family_id", family.ID).
			WhereEq("year", year).
			WhereEq("month", month).
			Get(r)
		if err != nil {
			return web.Fail(err)
		}

		contribByID := make(map[int64]models.Contribution, len(contributions))
		contribIDs := make([]int64, 0, len(contributions))
		for _, c := range contributions {
			contribByID[c.ID] = c
			contribIDs = append(contribIDs, c.ID)
		}

		if len(contribIDs) > 0 {
			pq := model.Query[models.PaymentRiskPrediction]().
				WhereEq("family_id", family.ID).
				WhereEq("payment_risk_model_version_id", *readiness.ModelVersionID).
				WhereIn("contribution_id", contribIDs).
				OrderByRaw("CASE WHEN probability IS NULL THEN 1 ELSE 0 END").
				OrderByDesc("probability").
				OrderBy("id")
			if bandFilter != nil {
				pq = pq.WhereEq("advisory_band", *bandFilter)
			}

			predictions, err := pq.Get(r)
			if err != nil {
				return web.Fail(err)
			}

			memberIDs := make([]int64, 0, len(predictions))
			for _, p := range predictions {
				memberIDs = append(memberIDs, p.FamilyMembershipID)
			}

			memberships, err := model.Query[models.FamilyMembership]().
				WhereEq("family_id", family.ID).
				WhereIn("id", memberIDs).
				With("user").
				Get(r)
			if err != nil {
				return web.Fail(err)
			}
			memberByID := make(map[int64]models.FamilyMembership, len(memberships))
			for _, m := range memberships {
				memberByID[m.ID] = m
			}

			for _, p := range predictions {
				contrib, hasContrib := contribByID[p.ContributionID]
				membership, hasMember := memberByID[p.FamilyMembershipID]
				if !hasContrib || !hasMember ||
					p.FamilyID != family.ID ||
					contrib.FamilyID == nil || *contrib.FamilyID != family.ID ||
					membership.FamilyID != family.ID ||
					membership.UserID != contrib.UserID {
					return web.Fail(fmt.Errorf("payment-risk prediction %d has inconsistent tenant, contribution, or membership data", p.ID))
				}

				factors := p.Factors.V
				if len(factors) > 3 {
					factors = factors[:3]
				}
				if factors == nil {
					factors = []string{}
				}

				warning := p.HistoryTier.Warning()
				if p.HistoryTier == enums.PaymentRiskHistoryTierUnavailable && len(factors) > 0 {
					warning = factors[0]
				}

				var band *string
				if p.AdvisoryBand != nil {
					s := string(*p.AdvisoryBand)
					band = &s
					if *p.AdvisoryBand == enums.PaymentRiskAdvisoryBandPriorityReview {
						priorityCount++
					} else if *p.AdvisoryBand == enums.PaymentRiskAdvisoryBandRoutineReview {
						routineCount++
					}
				} else {
					unavailableCount++
				}

				dueDate := ""
				if contrib.DueDate != nil {
					dueDate = contrib.DueDate.String()
				}

				rows = append(rows, predictionRow{
					ContributionID: p.ContributionID,
					MemberName:     membership.DisplayName(),
					Period:         period,
					Amount:         contrib.ExpectedAmount,
					DueDate:        dueDate,
					CutoffAt:       p.CutoffAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
					Probability:    p.Probability,
					AdvisoryBand:   band,
					HistoryTier:    string(p.HistoryTier),
					HistoryPeriods: p.HistoryPeriods,
					Factors:        factors,
					Warning:        warning,
				})
			}
		}
	}

	return inertia.Render("PaymentRisk/Index", inertia.Props{
		"readiness": readiness.Readiness,
		"model":     readiness.Model,
		"filters": map[string]any{
			"period": period,
			"band":   bandFilter,
		},
		"predictions": rows,
		"summary": map[string]int{
			"total":       len(rows),
			"priority":    priorityCount,
			"routine":     routineCount,
			"unavailable": unavailableCount,
		},
	})
}

// Refresh recomputes advisory point-in-time payment-risk predictions for a period.
func Refresh(r *web.Request) *web.Response {
	family, resp := authorizeAccess(r)
	if resp != nil {
		return resp
	}

	form, err := r.Validate[RefreshForm]()
	if err != nil {
		return web.Fail(err)
	}

	year, month, ok := parsePeriod(form.Period)
	if !ok {
		return web.Invalid("period", "Period must be in YYYY-MM format.")
	}

	counts, err := paymentrisk.NewScoreFamilyPaymentRisk(nil, nil, nil).Handle(r, family, year, month)
	if err != nil {
		r.Report(err)
		return redirectIndex(r, family.Slug, form.Period).With("error", refreshUnavailableMessage)
	}

	msg := fmt.Sprintf("Payment-risk refresh completed: %d new, %d unchanged.", counts.Created, counts.Existing)
	return redirectIndex(r, family.Slug, form.Period).With("success", msg)
}

func authorizeAccess(r *web.Request) (*models.Family, *web.Response) {
	user := models.CurrentUser(r)
	if user == nil {
		return nil, web.Abort(http.StatusForbidden)
	}

	family := resolveFamily(r, user)
	if family == nil {
		return nil, web.Abort(http.StatusForbidden)
	}

	canReport, err := policies.CanGenerateReports(r, user, family)
	if err != nil {
		return nil, web.Fail(err)
	}
	if !canReport {
		return nil, web.Abort(http.StatusForbidden)
	}

	// Defense-in-depth strict plan entitlement check alongside subscription:reports,strict middleware.
	ent, err := plans.ForFamily(r, family)
	if err != nil {
		return nil, web.Fail(err)
	}
	if !plans.AllowsStrict(ent, plans.Reports) {
		return nil, web.Abort(http.StatusForbidden)
	}

	active, err := feature.For(feature.Global{}).Active(r, features.PredictiveAnalytics)
	if err != nil {
		return nil, web.Fail(err)
	}
	if !active {
		return nil, web.Abort(http.StatusForbidden)
	}

	return family, nil
}

func resolveFamily(r *web.Request, user *models.User) *models.Family {
	if f := familymw.CurrentFamily(r); f != nil {
		return f
	}
	if user.CurrentFamily != nil {
		return user.CurrentFamily
	}
	if user.Family != nil {
		return user.Family
	}
	fid, ok := user.CurrentFamilyIDOrDefault()
	if !ok {
		return nil
	}
	f, err := model.Query[models.Family]().WhereEq("id", fid).First(r)
	if err != nil {
		return nil
	}
	return &f
}

func parsePeriod(period string) (int, int, bool) {
	parts := strings.Split(period, "-")
	if len(parts) != 2 || len(parts[0]) != 4 || len(parts[1]) != 2 {
		return 0, 0, false
	}
	year, errY := strconv.Atoi(parts[0])
	month, errM := strconv.Atoi(parts[1])
	if errY != nil || errM != nil || year < 2000 || year > 2100 || month < 1 || month > 12 {
		return 0, 0, false
	}
	return year, month, true
}

func redirectIndex(r *web.Request, slug, period string) *web.Response {
	if urls.Has(r, "payment-risk.index") {
		return web.RedirectRoute("payment-risk.index", "current_family", slug, "period", period)
	}
	return web.Redirect("/f/" + slug + "/payment-risk?period=" + period)
}
