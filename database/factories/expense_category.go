package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var ExpenseCategory = factory.New(func(fake *factory.Faker) models.ExpenseCategory {
	return models.ExpenseCategory{
		Name: fake.Unique().Word(),
	}
})
