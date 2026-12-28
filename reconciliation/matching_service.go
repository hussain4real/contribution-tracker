package reconciliation

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/audit"
	"app/enums"
	"app/models"
)

// Suggestion represents a candidate ledger match for a bank transaction.
type Suggestion struct {
	Type   string `json:"type"`
	ID     int64  `json:"id"`
	Label  string `json:"label"`
	Amount int64  `json:"amount"`
	Date   string `json:"date"`
}

// AutoMatch links a bank transaction automatically when exactly one reference+amount match exists.
func AutoMatch(ctx context.Context, tx *models.BankTransaction, actor *models.User) (*Suggestion, error) {
	exact, err := ExactCandidates(ctx, tx)
	if err != nil {
		return nil, err
	}

	if len(exact) == 1 {
		note := "Exact unique reference and amount match."
		if _, err := Link(ctx, tx, exact[0].Type, exact[0].ID, tx.Amount, actor, &note); err != nil {
			return nil, err
		}
		return &exact[0], nil
	}

	suggestions, err := Suggestions(ctx, tx)
	if err != nil {
		return nil, err
	}
	if len(suggestions) > 0 {
		if err := model.Update(ctx, tx, db.Values{
			"status":     enums.ReconciliationStatusSuggested,
			"updated_at": date.Now(ctx).UTC(),
		}); err != nil {
			return nil, err
		}
	}

	return nil, nil
}

// ExactCandidates returns unlinked PaymentBatches and ProviderSettlementGroups with matching reference and amount.
func ExactCandidates(ctx context.Context, tx *models.BankTransaction) ([]Suggestion, error) {
	if tx.Reference == nil || strings.TrimSpace(*tx.Reference) == "" {
		return nil, nil
	}
	if tx.Direction != enums.BankTransactionDirectionCredit {
		return nil, nil
	}

	ref := strings.ToLower(strings.TrimSpace(*tx.Reference))
	batches, err := model.Query[models.PaymentBatch]().
		WhereEq("family_id", tx.FamilyID).
		WhereEq("total_amount", tx.Amount).
		WhereRaw("LOWER(reference) = ?", ref).
		WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = payment_batches.id)", audit.MorphPaymentBatch).
		WhereRaw("NOT EXISTS (SELECT 1 FROM reconciliation_links WHERE reconcilable_type = ? AND reconcilable_id = payment_batches.id)", audit.MorphPaymentBatch).
		WhereRaw("NOT EXISTS (SELECT 1 FROM paystack_transactions pt INNER JOIN provider_settlement_items psi ON psi.paystack_transaction_id = pt.id WHERE pt.payment_batch_id = payment_batches.id)").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	settlements, err := model.Query[models.ProviderSettlementGroup]().
		WhereEq("family_id", tx.FamilyID).
		WhereEq("net_amount", tx.Amount).
		WhereRaw("LOWER(reference) = ?", ref).
		WhereRaw("NOT EXISTS (SELECT 1 FROM reconciliation_links WHERE reconcilable_type = ? AND reconcilable_id = provider_settlement_groups.id)", audit.MorphProviderSettlementGroup).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]Suggestion, 0, len(batches)+len(settlements))
	for _, b := range batches {
		out = append(out, Suggestion{
			Type:   audit.MorphPaymentBatch,
			ID:     b.ID,
			Label:  fmt.Sprintf("Receipt #%d", b.ReceiptNumber),
			Amount: b.TotalAmount,
			Date:   b.PaidAt.String(),
		})
	}
	for _, s := range settlements {
		out = append(out, Suggestion{
			Type:   audit.MorphProviderSettlementGroup,
			ID:     s.ID,
			Label:  fmt.Sprintf("Settlement %s", s.Reference),
			Amount: s.NetAmount,
			Date:   s.SettledAt.String(),
		})
	}
	return out, nil
}

// Suggestions returns up to 5 candidate ledger matches within +/- 3 days with matching amount and direction.
func Suggestions(ctx context.Context, tx *models.BankTransaction) ([]Suggestion, error) {
	base := tx.TransactedAt.In(time.UTC)
	from := base.AddDate(0, 0, -3).Format("2006-01-02")
	to := base.AddDate(0, 0, 3).Format("2006-01-02")

	if tx.Direction == enums.BankTransactionDirectionCredit {
		batches, err := model.Query[models.PaymentBatch]().
			WhereEq("family_id", tx.FamilyID).
			WhereEq("total_amount", tx.Amount).
			Where("paid_at", ">=", from).
			Where("paid_at", "<=", to).
			WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = payment_batches.id)", audit.MorphPaymentBatch).
			WhereRaw("NOT EXISTS (SELECT 1 FROM paystack_transactions pt INNER JOIN provider_settlement_items psi ON psi.paystack_transaction_id = pt.id WHERE pt.payment_batch_id = payment_batches.id)").
			Limit(5).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		adjustments, err := model.Query[models.FundAdjustment]().
			WhereEq("family_id", tx.FamilyID).
			WhereEq("amount", tx.Amount).
			Where("recorded_at", ">=", from).
			Where("recorded_at", "<=", to).
			WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = fund_adjustments.id)", audit.MorphFundAdjustment).
			Limit(5).
			Get(ctx)
		if err != nil {
			return nil, err
		}

		out := make([]Suggestion, 0, 5)
		for _, b := range batches {
			out = append(out, Suggestion{
				Type:   audit.MorphPaymentBatch,
				ID:     b.ID,
				Label:  fmt.Sprintf("Receipt #%d", b.ReceiptNumber),
				Amount: b.TotalAmount,
				Date:   b.PaidAt.String(),
			})
			if len(out) == 5 {
				return out, nil
			}
		}
		for _, a := range adjustments {
			out = append(out, Suggestion{
				Type:   audit.MorphFundAdjustment,
				ID:     a.ID,
				Label:  a.Description,
				Amount: a.Amount,
				Date:   a.RecordedAt.String(),
			})
			if len(out) == 5 {
				return out, nil
			}
		}
		return out, nil
	}

	expenses, err := model.Query[models.Expense]().
		WhereEq("family_id", tx.FamilyID).
		WhereEq("amount", tx.Amount).
		Where("spent_at", ">=", from).
		Where("spent_at", "<=", to).
		WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = expenses.id)", audit.MorphExpense).
		Limit(5).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	adjustments, err := model.Query[models.FundAdjustment]().
		WhereEq("family_id", tx.FamilyID).
		WhereEq("amount", -tx.Amount).
		Where("recorded_at", ">=", from).
		Where("recorded_at", "<=", to).
		WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = fund_adjustments.id)", audit.MorphFundAdjustment).
		Limit(5).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]Suggestion, 0, 5)
	for _, e := range expenses {
		out = append(out, Suggestion{
			Type:   audit.MorphExpense,
			ID:     e.ID,
			Label:  e.Description,
			Amount: e.Amount,
			Date:   e.SpentAt.String(),
		})
		if len(out) == 5 {
			return out, nil
		}
	}
	for _, a := range adjustments {
		out = append(out, Suggestion{
			Type:   audit.MorphFundAdjustment,
			ID:     a.ID,
			Label:  a.Description,
			Amount: -a.Amount,
			Date:   a.RecordedAt.String(),
		})
		if len(out) == 5 {
			return out, nil
		}
	}
	return out, nil
}

// SuggestionsFor returns candidate suggestions keyed by bank transaction ID.
func SuggestionsFor(ctx context.Context, transactions []models.BankTransaction) (map[int64][]Suggestion, error) {
	result := make(map[int64][]Suggestion, len(transactions))
	for i := range transactions {
		tx := &transactions[i]
		if tx.Status == enums.ReconciliationStatusMatched {
			continue
		}
		items, err := Suggestions(ctx, tx)
		if err != nil {
			return nil, err
		}
		result[tx.ID] = items
	}
	return result, nil
}
