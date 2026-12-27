package models

import (
	"time"

	"go.laravel.com/model"
)

type ExpenseCategory struct {
	model.Model

	ID        int64     `json:"id" db:"id"`
	FamilyID  int64     `json:"family_id" db:"family_id"`
	Name      string    `json:"name" db:"name"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
	UpdatedAt time.Time `json:"updated_at" db:"updated_at"`
}

func (ExpenseCategory) TableName() string {
	return "expense_categories"
}
