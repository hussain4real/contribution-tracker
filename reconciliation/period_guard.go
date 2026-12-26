package reconciliation

import (
	"context"
	"errors"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
)

// ErrClosedFinancialPeriod is returned when a mutation targets a date inside a closed reconciliation period.
var ErrClosedFinancialPeriod = errors.New("this date belongs to a closed reconciliation period; reopen the period before making changes")

// EnsureDateIsWritable locks the family row and verifies ledgerDate does not fall inside a closed period.
func EnsureDateIsWritable(ctx context.Context, familyID int64, ledgerDate date.Date) error {
	dateStr := ledgerDate.String()
	if _, err := model.Query[models.Family]().WhereEq("id", familyID).LockForUpdate().First(ctx); err != nil {
		return err
	}

	closed, err := model.Query[models.ReconciliationPeriod]().
		WhereEq("family_id", familyID).
		WhereEq("status", enums.ReconciliationPeriodStatusClosed).
		Where("starts_at", "<=", dateStr).
		Where("ends_at", ">=", dateStr).
		Exists(ctx)
	if err != nil {
		return err
	}
	if closed {
		return ErrClosedFinancialPeriod
	}

	return nil
}

// EnsureDateStringIsWritable parses YYYY-MM-DD and checks period writability.
func EnsureDateStringIsWritable(ctx context.Context, familyID int64, ledgerDate string) error {
	d, err := date.Parse(ledgerDate)
	if err != nil {
		return err
	}
	return EnsureDateIsWritable(ctx, familyID, d)
}
