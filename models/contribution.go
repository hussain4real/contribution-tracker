package models

import (
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/enums"
)

const ContributionDueDay = 28

type Contribution struct {
	model.Model

	ID               int64      `json:"id" db:"id"`
	FamilyID         *int64     `json:"family_id" db:"family_id"`
	BranchID         *int64     `json:"branch_id" db:"branch_id"`
	FamilyCategoryID *int64     `json:"family_category_id" db:"family_category_id"`
	CategoryName     *string    `json:"category_name" db:"category_name"`
	CategorySlug     *string    `json:"category_slug" db:"category_slug"`
	CategoryAmount   *int64     `json:"category_amount" db:"category_amount"`
	UserID           int64      `json:"user_id" db:"user_id"`
	Year             int64      `json:"year" db:"year"`
	Month            int64      `json:"month" db:"month"`
	ExpectedAmount   int64      `json:"expected_amount" db:"expected_amount"`
	DueDate          *date.Date `json:"due_date" db:"due_date"`
	ReminderSentAt   *time.Time `json:"reminder_sent_at" db:"reminder_sent_at"`
	FollowUpSentAt   *time.Time `json:"follow_up_sent_at" db:"follow_up_sent_at"`
	CreatedAt        time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at" db:"updated_at"`

	Family         *Family         `json:"family,omitzero" model:"belongs_to,foreign_key=family_id"`
	Branch         *FamilyBranch   `json:"branch,omitzero" model:"belongs_to,foreign_key=branch_id"`
	FamilyCategory *FamilyCategory `json:"family_category,omitzero" model:"belongs_to,foreign_key=family_category_id"`
	User           *User           `json:"user,omitzero" model:"belongs_to,foreign_key=user_id"`
	Payments       []Payment       `json:"payments,omitzero" model:"has_many,foreign_key=contribution_id,scope=Effective"`
	AllPayments    []Payment       `json:"all_payments,omitzero" model:"has_many,foreign_key=contribution_id"`
}

func (Contribution) TableName() string {
	return "contributions"
}

func ContributionDueDateForMonth(year, month, dueDay int) date.Date {
	lastDay := time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
	day := dueDay
	if day < 1 {
		day = 1
	} else if day > lastDay {
		day = lastDay
	}

	return date.Date{Year: year, Month: time.Month(month), Day: day}
}

func (c Contribution) EffectiveDueDate() date.Date {
	if c.DueDate != nil && !c.DueDate.IsZero() {
		return *c.DueDate
	}

	return ContributionDueDateForMonth(int(c.Year), int(c.Month), ContributionDueDay)
}

func (c Contribution) WithinOnlinePaymentWindow(now time.Time) bool {
	now = now.UTC()
	return c.Year*12+c.Month <= int64(now.Year()*12+int(now.Month())+6)
}

func (c Contribution) TotalPaid() int64 {
	var total int64
	for _, p := range c.Payments {
		total += p.Amount
	}

	return total
}

func (c Contribution) RemainingAmount() int64 {
	remaining := c.ExpectedAmount - c.TotalPaid()
	if remaining < 0 {
		return 0
	}

	return remaining
}

func (c Contribution) IsPaid() bool {
	return c.TotalPaid() >= c.ExpectedAmount
}

func (c Contribution) IsPartiallyPaid() bool {
	paid := c.TotalPaid()
	return paid > 0 && paid < c.ExpectedAmount
}

func (c Contribution) IsOverdue(now time.Time) bool {
	if c.IsPaid() {
		return false
	}

	return date.Of(now).After(c.EffectiveDueDate())
}

func (c Contribution) Status(now time.Time) enums.PaymentStatus {
	paid := c.TotalPaid()
	if paid >= c.ExpectedAmount {
		return enums.PaymentStatusPaid
	}
	if date.Of(now).After(c.EffectiveDueDate()) {
		return enums.PaymentStatusOverdue
	}
	if paid > 0 {
		return enums.PaymentStatusPartial
	}

	return enums.PaymentStatusUnpaid
}

func (c Contribution) PeriodLabel() string {
	return fmt.Sprintf("%s %d", time.Month(c.Month).String(), c.Year)
}

func ContributionsForMonth(year, month int) func(*model.Builder[Contribution]) *model.Builder[Contribution] {
	return func(q *model.Builder[Contribution]) *model.Builder[Contribution] {
		return q.WhereEq("year", year).WhereEq("month", month)
	}
}

func ContributionsForUser(userID int64) func(*model.Builder[Contribution]) *model.Builder[Contribution] {
	return func(q *model.Builder[Contribution]) *model.Builder[Contribution] {
		return q.WhereEq("user_id", userID)
	}
}

func ContributionsOldestFirst(q *model.Builder[Contribution]) *model.Builder[Contribution] {
	return q.OrderBy("year").OrderBy("month")
}
