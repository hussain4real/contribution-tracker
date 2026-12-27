package factories

import (
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/factory"

	"app/models"
)

var ExpenseRequest = factory.New(func(fake *factory.Faker) models.ExpenseRequest {
	return models.ExpenseRequest{
		Amount:            1000,
		Description:       fake.Sentence(),
		SpentAt:           date.Of(fake.Now()),
		Status:            "submitted",
		RequiredApprovals: 1,
		IdempotencyKey:    uuid.MustParse(fake.UUID()),
	}
})
