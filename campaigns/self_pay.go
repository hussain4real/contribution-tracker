package campaigns

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/audit"
	"app/enums"
	"app/models"
)

// Self-pay is always personal, even for officers with access to family reports.
type Payer struct {
	familyID, membershipID, householdID int64
}

func PayerFor(ctx context.Context, m *models.FamilyMembership) (Payer, error) {
	if m == nil || !m.IsActive() {
		return Payer{}, nil
	}
	householdID, err := db.Table("household_memberships as hm").
		Join("households as h", "h.id", "=", "hm.household_id").
		WhereEq("hm.family_id", m.FamilyID).
		WhereEq("h.family_id", m.FamilyID).
		WhereEq("hm.family_membership_id", m.ID).
		WhereNull("h.archived_at").Value[int64](ctx, "h.id")
	if err != nil && !db.IsNotFound(err) {
		return Payer{}, err
	}
	return Payer{familyID: m.FamilyID, membershipID: m.ID, householdID: householdID}, nil
}

type Installment struct {
	ID                int64     `db:"id" json:"id"`
	CampaignID        int64     `db:"campaign_id" json:"campaign_id"`
	CampaignName      string    `db:"campaign_name" json:"campaign_name"`
	InstallmentNumber int       `db:"installment_number" json:"installment_number"`
	HouseholdID       int64     `db:"household_id" json:"-"`
	SubjectType       string    `db:"subject_type" json:"subject_type"`
	SubjectName       string    `db:"subject_name" json:"subject_name"`
	ExpectedAmount    int64     `db:"expected_amount" json:"expected_amount"`
	PaidAmount        int64     `db:"paid_amount" json:"paid_amount"`
	WaivedAmount      int64     `db:"waived_amount" json:"waived_amount"`
	RemainingAmount   int64     `db:"-" json:"remaining_amount"`
	DueDate           date.Date `db:"due_date" json:"due_date"`
}

func (p Payer) OpenInstallments(ctx context.Context) ([]Installment, error) {
	rows, err := p.installments(ctx, 0)
	if err != nil {
		return nil, err
	}
	open := make([]Installment, 0, len(rows))
	for _, row := range rows {
		if row.RemainingAmount > 0 {
			open = append(open, row)
		}
	}
	return open, nil
}

func (p Payer) Installment(ctx context.Context, id int64) (*Installment, error) {
	if id <= 0 {
		return nil, nil
	}
	rows, err := p.installments(ctx, id)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// Closed campaigns still have proof history. Only active installments are payable.
func (p Payer) owned() *db.Query {
	return db.Table("campaign_obligations as o").
		Join("campaigns as c", "c.id", "=", "o.campaign_id").
		WhereEq("o.family_id", p.familyID).WhereEq("c.family_id", p.familyID).
		WhereRaw(`((o.family_membership_id = ? AND o.household_id IS NULL)
			OR (o.household_id = ? AND o.household_id > 0 AND o.family_membership_id IS NULL))`, p.membershipID, p.householdID)
}

func (p Payer) OwnedInstallmentIDs() *db.Query {
	return p.owned().Select("o.id")
}

func (p Payer) installments(ctx context.Context, id int64) ([]Installment, error) {
	if p.membershipID == 0 || p.familyID == 0 {
		return nil, nil
	}
	var rows []Installment
	q := p.owned().WhereEq("c.status", string(enums.CampaignStatusActive))
	if id != 0 {
		q = q.WhereEq("o.id", id)
	}
	// Older personal items used a different subject label. Derive it from the owner.
	// Sum allocations and waivers independently to avoid counting either twice.
	err := q.SelectRaw(`o.id, o.campaign_id, c.name AS campaign_name, o.installment_number,
		CASE WHEN o.household_id IS NULL THEN 'member' ELSE 'household' END AS subject_type,
		COALESCE(o.household_id, 0) AS household_id, o.subject_name, o.expected_amount, o.due_date,
		(SELECT COALESCE(SUM(a.amount), 0) FROM campaign_payment_allocations a
			WHERE a.campaign_obligation_id = o.id AND a.family_id = o.family_id AND a.campaign_id = o.campaign_id
			AND NOT EXISTS (SELECT 1 FROM financial_reversals r WHERE r.reversible_type = ? AND r.reversible_id = a.payment_batch_id)) AS paid_amount,
		(SELECT COALESCE(SUM(w.amount), 0) FROM campaign_obligation_waivers w
			WHERE w.campaign_obligation_id = o.id AND w.family_id = o.family_id) AS waived_amount`, audit.MorphPaymentBatch).
		OrderBy("o.due_date").OrderBy("o.installment_number").OrderBy("o.id").GetInto(ctx, &rows)
	if err != nil {
		return nil, err
	}
	for i, row := range rows {
		rows[i].RemainingAmount = max(0, row.ExpectedAmount-row.PaidAmount-row.WaivedAmount)
	}
	return rows, nil
}
