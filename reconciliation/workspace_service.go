package reconciliation

import (
	"context"
	"net/url"
	"strings"

	"go.laravel.com/model"
	"go.laravel.com/pagination"

	"app/enums"
	"app/models"
)

// WorkspaceFilters filters the bank reconciliation workspace list.
type WorkspaceFilters struct {
	Status    string `json:"status,omitempty"`
	Direction string `json:"direction,omitempty"`
	Search    string `json:"search,omitempty"`
}

// WorkspaceLinkItem describes a reconciliation link attached to a bank transaction.
type WorkspaceLinkItem struct {
	ID       int64  `json:"id"`
	Type     string `json:"type"`
	TargetID int64  `json:"target_id"`
	Label    string `json:"label"`
	Amount   int64  `json:"amount"`
}

// WorkspaceTransaction is a view row for the reconciliation workspace.
type WorkspaceTransaction struct {
	ID              int64               `json:"id"`
	Date            string              `json:"date"`
	Direction       string              `json:"direction"`
	DirectionLabel  string              `json:"direction_label"`
	Amount          int64               `json:"amount"`
	Reference       *string             `json:"reference"`
	Description     *string             `json:"description"`
	SourceAccount   *string             `json:"source_account"`
	Status          string              `json:"status"`
	StatusLabel     string              `json:"status_label"`
	LinkedAmount    int64               `json:"linked_amount"`
	RemainingAmount int64               `json:"remaining_amount"`
	IgnoredReason   *string             `json:"ignored_reason"`
	DisputedReason  *string             `json:"disputed_reason"`
	Suggestions     []Suggestion        `json:"suggestions"`
	Links           []WorkspaceLinkItem `json:"links"`
}

// WorkspaceData aggregates the reconciliation workspace payload.
type WorkspaceData struct {
	Filters      WorkspaceFilters                            `json:"filters"`
	Transactions *pagination.Paginator[WorkspaceTransaction] `json:"transactions"`
	Total        int64                                       `json:"total"`
	Summary      map[string]int                              `json:"summary"`
	Imports      []models.ReconciliationImport               `json:"imports"`
	Periods      []models.ReconciliationPeriod               `json:"periods"`
}

// LoadWorkspace queries paginated bank transactions, summary counts, suggestions, imports, and periods for a family.
func LoadWorkspace(ctx context.Context, family *models.Family, filters WorkspaceFilters, page pagination.Page) (WorkspaceData, error) {
	q := model.Query[models.BankTransaction]().
		WhereEq("family_id", family.ID).
		With("links")

	if filters.Status != "" {
		q = q.WhereEq("status", filters.Status)
	}
	if filters.Direction != "" {
		q = q.WhereEq("direction", filters.Direction)
	}
	if s := strings.TrimSpace(filters.Search); s != "" {
		pattern := "%" + strings.ToLower(s) + "%"
		q = q.WhereRaw("(LOWER(COALESCE(reference, '')) LIKE ? OR LOWER(COALESCE(description, '')) LIKE ?)", pattern, pattern)
	}

	paged, err := q.OrderByDesc("transacted_at").OrderByDesc("id").Paginate(ctx, page)
	if err != nil {
		return WorkspaceData{}, err
	}

	suggestionsByTx, err := SuggestionsFor(ctx, paged.Items())
	if err != nil {
		return WorkspaceData{}, err
	}

	transactions := paged.Appends(url.Values{
		"status":    {filters.Status},
		"direction": {filters.Direction},
		"search":    {strings.TrimSpace(filters.Search)},
	}).Map(func(bt models.BankTransaction) WorkspaceTransaction {
		var linked int64
		links := make([]WorkspaceLinkItem, 0, len(bt.Links))
		for _, l := range bt.Links {
			linked += l.Amount
			label := l.ReconcilableType
			if target, err := FindTarget(ctx, l.ReconcilableType, l.ReconcilableID, family.ID, false); err == nil {
				label = target.Label
			}
			links = append(links, WorkspaceLinkItem{
				ID:       l.ID,
				Type:     l.ReconcilableType,
				TargetID: l.ReconcilableID,
				Label:    label,
				Amount:   l.Amount,
			})
		}
		rem := bt.Amount - linked
		if rem < 0 {
			rem = 0
		}

		return WorkspaceTransaction{
			ID:              bt.ID,
			Date:            bt.TransactedAt.String(),
			Direction:       string(bt.Direction),
			DirectionLabel:  bt.Direction.Label(),
			Amount:          bt.Amount,
			Reference:       bt.Reference,
			Description:     bt.Description,
			SourceAccount:   bt.SourceAccount,
			Status:          string(bt.Status),
			StatusLabel:     bt.Status.Label(),
			LinkedAmount:    linked,
			RemainingAmount: rem,
			IgnoredReason:   bt.IgnoredReason,
			DisputedReason:  bt.DisputedReason,
			Suggestions:     suggestionsByTx[bt.ID],
			Links:           links,
		}
	})

	summary := make(map[string]int, len(enums.AllReconciliationStatuses()))
	for _, st := range enums.AllReconciliationStatuses() {
		count, err := model.Query[models.BankTransaction]().
			WhereEq("family_id", family.ID).
			WhereEq("status", st).
			Count(ctx)
		if err != nil {
			return WorkspaceData{}, err
		}
		summary[string(st)] = count
	}

	imports, err := model.Query[models.ReconciliationImport]().
		WhereEq("family_id", family.ID).
		OrderByDesc("id").
		Limit(10).
		Get(ctx)
	if err != nil {
		return WorkspaceData{}, err
	}

	periods, err := model.Query[models.ReconciliationPeriod]().
		WhereEq("family_id", family.ID).
		OrderByDesc("starts_at").
		Limit(12).
		Get(ctx)
	if err != nil {
		return WorkspaceData{}, err
	}

	return WorkspaceData{
		Filters:      filters,
		Transactions: transactions,
		Total:        int64(paged.Total()),
		Summary:      summary,
		Imports:      imports,
		Periods:      periods,
	}, nil
}
