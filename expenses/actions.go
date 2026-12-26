package expenses

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/audit"
	"app/models"
	"app/reconciliation"
)

// ReverseExpense creates an append-only FinancialReversal for an immutable Expense.
func ReverseExpense(ctx context.Context, expense *models.Expense, actor *models.User, reason string, replacement *models.Expense) (*models.FinancialReversal, error) {
	trimmedReason := strings.TrimSpace(reason)

	var result *models.FinancialReversal
	err := db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := model.Query[models.Expense]().WhereEq("id", expense.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if locked.FamilyID == nil {
			return errors.New("expense family_id is required")
		}
		familyID := *locked.FamilyID

		existing, err := model.Query[models.FinancialReversal]().
			WhereEq("reversible_type", audit.MorphExpense).
			WhereEq("reversible_id", locked.ID).
			First(ctx)
		if err == nil {
			result = &existing
			return nil
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		if trimmedReason == "" {
			return errors.New("a reversal reason is required")
		}
		if err := reconciliation.EnsureDateIsWritable(ctx, familyID, locked.SpentAt); err != nil {
			return err
		}

		linked, err := model.Query[models.ReconciliationLink]().
			WhereEq("reconcilable_type", audit.MorphExpense).
			WhereEq("reconcilable_id", locked.ID).
			Exists(ctx)
		if err != nil {
			return err
		}
		if linked {
			return errors.New("remove reconciliation links before reversing this expense")
		}

		var replType *string
		var replID *int64
		if replacement != nil {
			if replacement.FamilyID == nil || *replacement.FamilyID != familyID {
				return errors.New("a replacement expense must belong to the same family")
			}
			rt := audit.MorphExpense
			rid := replacement.ID
			replType = &rt
			replID = &rid
		}

		actorID := actor.ID
		rev := models.FinancialReversal{
			FamilyID:        familyID,
			ReversibleType:  audit.MorphExpense,
			ReversibleID:    locked.ID,
			ReplacementType: replType,
			ReplacementID:   replID,
			Reason:          trimmedReason,
			ReversedBy:      &actorID,
			RequestID:       audit.RequestID(ctx),
		}
		if err := model.Create(ctx, &rev); err != nil {
			return err
		}
		if _, err := audit.RecordFinancialReversal(ctx, &rev); err != nil {
			return err
		}

		result = &rev
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// CorrectExpense posts a replacement immutable Expense and reverses the original in a single transaction.
func CorrectExpense(ctx context.Context, original *models.Expense, actor *models.User, reason string, amount int64, description string, spentAt date.Date) (*models.Expense, error) {
	var replacement *models.Expense
	err := db.Transaction(ctx, func(ctx context.Context) error {
		actorID := actor.ID
		rep := models.Expense{
			FamilyID:          original.FamilyID,
			BranchID:          original.BranchID,
			ExpenseCategoryID: original.ExpenseCategoryID,
			Amount:            amount,
			Description:       description,
			SpentAt:           spentAt,
			RecordedBy:        &actorID,
		}
		posted, err := PostExpense(ctx, &rep)
		if err != nil {
			return err
		}
		if _, err := ReverseExpense(ctx, original, actor, reason, posted); err != nil {
			return err
		}
		replacement = posted
		return nil
	})
	if err != nil {
		return nil, err
	}
	return replacement, nil
}
