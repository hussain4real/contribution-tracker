package platform

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/audit"
	"app/authflow"
	"app/models"
)

type DashboardStats struct {
	TotalFamilies          int    `json:"total_families"`
	NewFamiliesThisMonth   int    `json:"new_families_this_month"`
	TotalUsers             int    `json:"total_users"`
	ActiveUsers            int    `json:"active_users"`
	ArchivedUsers          int    `json:"archived_users"`
	TotalContributions     int    `json:"total_contributions"`
	TotalPayments          int64  `json:"total_payments"`
	FormattedTotalPayments string `json:"formatted_total_payments"`
	TotalExpenses          int64  `json:"total_expenses"`
	FormattedTotalExpenses string `json:"formatted_total_expenses"`
}

type RecentFamilyItem struct {
	ID           int64      `json:"id"`
	Name         string     `json:"name"`
	Slug         string     `json:"slug"`
	Currency     string     `json:"currency"`
	MembersCount int        `json:"members_count"`
	IsSuspended  bool       `json:"is_suspended"`
	IsArchived   bool       `json:"is_archived"`
	CreatedAt    time.Time  `json:"created_at"`
	SuspendedAt  *time.Time `json:"suspended_at"`
}

type RecentPaymentItem struct {
	ID              int64     `json:"id"`
	Amount          int64     `json:"amount"`
	FormattedAmount string    `json:"formatted_amount"`
	PaidAt          string    `json:"paid_at"`
	MemberName      *string   `json:"member_name"`
	RecorderName    *string   `json:"recorder_name"`
	CreatedAt       time.Time `json:"created_at"`
}

type recentPaymentRow struct {
	ID           int64     `db:"id"`
	Amount       int64     `db:"amount"`
	PaidAt       string    `db:"paid_at"`
	MemberName   *string   `db:"member_name"`
	RecorderName *string   `db:"recorder_name"`
	CreatedAt    time.Time `db:"created_at"`
}

func Dashboard(r *web.Request) *web.Response {
	now := date.Now(r).UTC()
	startOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)

	totalFamilies, err := model.Query[models.Family]().Count(r)
	if err != nil {
		return web.Fail(err)
	}
	newFamiliesThisMonth, err := model.Query[models.Family]().
		WhereGe("created_at", startOfMonth).
		Count(r)
	if err != nil {
		return web.Fail(err)
	}
	totalUsers, err := model.Query[models.User]().Count(r)
	if err != nil {
		return web.Fail(err)
	}
	activeUsers, err := model.Query[models.User]().Scope(models.ActiveUsers).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	archivedUsers, err := model.Query[models.User]().Scope(models.ArchivedUsers).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	totalContributions, err := model.Query[models.Contribution]().Count(r)
	if err != nil {
		return web.Fail(err)
	}

	totalPayments, err := db.Table("payments").
		WhereRaw("(payment_batch_id IS NULL OR NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = payments.payment_batch_id))", audit.MorphPaymentBatch).
		Sum[int64](r, "amount")
	if err != nil {
		return web.Fail(err)
	}

	totalExpenses, err := db.Table("expenses").
		WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = expenses.id)", audit.MorphExpense).
		Sum[int64](r, "amount")
	if err != nil {
		return web.Fail(err)
	}

	families, err := model.Query[models.Family]().
		WithCount("members").
		OrderByDesc("created_at").
		OrderByDesc("id").
		Limit(10).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	recentFamilies := make([]RecentFamilyItem, 0, len(families))
	for _, f := range families {
		membersCount := 0
		if f.MembersCount != nil {
			membersCount = *f.MembersCount
		}
		recentFamilies = append(recentFamilies, RecentFamilyItem{
			ID:           f.ID,
			Name:         f.Name,
			Slug:         f.Slug,
			Currency:     f.Currency,
			MembersCount: membersCount,
			IsSuspended:  f.IsSuspended(),
			IsArchived:   f.IsArchived(),
			CreatedAt:    f.CreatedAt,
			SuspendedAt:  f.SuspendedAt,
		})
	}

	paymentRows, err := db.Table("payments").
		LeftJoin("contributions", "contributions.id", "=", "payments.contribution_id").
		LeftJoin("users as members", "members.id", "=", "contributions.user_id").
		LeftJoin("users as recorders", "recorders.id", "=", "payments.recorded_by").
		WhereRaw("(payments.payment_batch_id IS NULL OR NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = payments.payment_batch_id))", audit.MorphPaymentBatch).
		SelectRaw("payments.id, payments.amount, payments.paid_at, members.name AS member_name, recorders.name AS recorder_name, payments.created_at").
		OrderByDesc("payments.created_at").
		OrderByDesc("payments.id").
		Limit(5).
		Get[recentPaymentRow](r)
	if err != nil {
		return web.Fail(err)
	}

	recentPayments := make([]RecentPaymentItem, 0, len(paymentRows))
	for _, p := range paymentRows {
		recentPayments = append(recentPayments, RecentPaymentItem{
			ID:              p.ID,
			Amount:          p.Amount,
			FormattedAmount: formatNaira(p.Amount),
			PaidAt:          p.PaidAt,
			MemberName:      p.MemberName,
			RecorderName:    p.RecorderName,
			CreatedAt:       p.CreatedAt,
		})
	}

	familyDashboardURL := ""
	if user := models.CurrentUser(r); user != nil {
		if family, _, err := authflow.ResolveUserActiveFamily(r, user); err != nil {
			return web.Fail(err)
		} else if family != nil && family.Slug != "" {
			familyDashboardURL = "/f/" + family.Slug + "/dashboard"
		}
	}

	return inertia.Render("Platform/Dashboard", inertia.Props{
		"stats": DashboardStats{
			TotalFamilies:          totalFamilies,
			NewFamiliesThisMonth:   newFamiliesThisMonth,
			TotalUsers:             totalUsers,
			ActiveUsers:            activeUsers,
			ArchivedUsers:          archivedUsers,
			TotalContributions:     totalContributions,
			TotalPayments:          totalPayments,
			FormattedTotalPayments: formatNaira(totalPayments),
			TotalExpenses:          totalExpenses,
			FormattedTotalExpenses: formatNaira(totalExpenses),
		},
		"recentFamilies":     recentFamilies,
		"recentPayments":     recentPayments,
		"familyDashboardUrl": familyDashboardURL,
	})
}
