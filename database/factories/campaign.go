package factories

import (
	"go.laravel.com/date"
	"go.laravel.com/factory"

	"app/enums"
	"app/models"
)

var Campaign = factory.New(func(fake *factory.Faker) models.Campaign {
	target := int64(50000)
	desc := fake.Sentence()
	today := date.Of(fake.Now())

	return models.Campaign{
		Name:                fake.Words(3),
		Description:         &desc,
		Status:              enums.CampaignStatusDraft,
		ScheduleType:        enums.CampaignScheduleTypeOneTime,
		TargetAmount:        &target,
		AmountPerObligation: 5000,
		InstallmentCount:    1,
		StartsOn:            today,
		DueDate:             today.AddMonths(1),
		AssignmentScope:     enums.CampaignAssignmentScopeAllMembers,
		IdempotencyKey:      fake.UUID(),
	}
})
