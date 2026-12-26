package factories

import (
	"go.laravel.com/factory"

	"app/enums"
	"app/models"
)

var PaystackTransaction = factory.New(func(fake *factory.Faker) models.PaystackTransaction {
	now := fake.Now()
	gross := int64(100000)
	fee := int64(1500)
	settled := int64(98500)

	return models.PaystackTransaction{
		Reference:         "PSK-" + fake.Unique().Alphanumeric(8),
		Type:              enums.TransactionTypeContribution,
		Amount:            1000,
		GrossAmountKobo:   &gross,
		EstimatedFeeKobo:  &fee,
		ActualFeeKobo:     &fee,
		SettledAmountKobo: &settled,
		FeePolicy:         "family_absorbs",
		Status:            enums.TransactionStatusAllocated,
		VerifiedAt:        &now,
		AllocatedAt:       &now,
	}
})
