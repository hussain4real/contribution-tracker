package factories

import (
	"go.laravel.com/date"
	"go.laravel.com/factory"

	"app/models"
)

var Expense = factory.New(func(fake *factory.Faker) models.Expense {
	return models.Expense{
		Amount:      int64(fake.Number(1000, 50000)),
		Description: fake.Sentence(),
		SpentAt:     date.Of(fake.Now()),
	}
})
