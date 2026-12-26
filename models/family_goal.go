package models

import (
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/enums"
)

type FamilyGoal struct {
	model.Model

	ID             int64             `json:"id" db:"id"`
	FamilyID       int64             `json:"family_id" db:"family_id"`
	CreatedBy      *int64            `json:"created_by" db:"created_by"`
	Name           string            `json:"name" db:"name"`
	Measure        enums.GoalMeasure `json:"measure" db:"measure,default"`
	TargetAmount   int64             `json:"target_amount" db:"target_amount"`
	StartsOn       date.Date         `json:"starts_on" db:"starts_on"`
	Deadline       date.Date         `json:"deadline" db:"deadline"`
	ArchivedAt     *time.Time        `json:"archived_at" db:"archived_at"`
	IdempotencyKey uuid.UUID         `json:"idempotency_key" db:"idempotency_key"`
	CreatedAt      time.Time         `json:"created_at" db:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at" db:"updated_at"`

	Family  *Family `json:"family,omitzero" model:"belongs_to,foreign_key=family_id"`
	Creator *User   `json:"creator,omitzero" model:"belongs_to,foreign_key=created_by"`
}

func (FamilyGoal) TableName() string {
	return "family_goals"
}

func (g FamilyGoal) IsArchived() bool {
	return g.ArchivedAt != nil
}
