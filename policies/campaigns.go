package policies

import (
	"context"

	"go.laravel.com/auth"

	"app/enums"
	"app/models"
)

// CampaignPolicy mirrors App\Policies\CampaignPolicy.
func ViewAnyCampaign() auth.Ability[models.User] {
	return ViewAnyHousehold()
}

func ViewCampaign(c *models.Campaign) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		fid, ok := activeFamilyID(user)
		if !ok || fid != c.FamilyID {
			return auth.Allow(false)
		}
		inFamily, err := belongsToFamily(ctx, user, c.FamilyID)
		return allowOrErr(inFamily, err)
	}
}

func CreateCampaign() auth.Ability[models.User] {
	return CreatePayment()
}

func UpdateCampaign(c *models.Campaign) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		fid, ok := activeFamilyID(user)
		if !ok || fid != c.FamilyID {
			return auth.Allow(false)
		}
		m, err := membershipForFamily(ctx, user, c.FamilyID)
		return allowOrErr(m != nil && m.Role.CanRecordPayments(), err)
	}
}

func ActivateCampaign(c *models.Campaign) auth.Ability[models.User] {
	return UpdateCampaign(c)
}

func RecordCampaignPayment(c *models.Campaign) auth.Ability[models.User] {
	return UpdateCampaign(c)
}

func WaiveCampaign(c *models.Campaign) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		fid, ok := activeFamilyID(user)
		if !ok || fid != c.FamilyID {
			return auth.Allow(false)
		}
		m, err := membershipForFamily(ctx, user, c.FamilyID)
		return allowOrErr(m != nil && m.Role == enums.RoleAdmin, err)
	}
}

func CloseCampaign(c *models.Campaign) auth.Ability[models.User] {
	return WaiveCampaign(c)
}

func CancelCampaign(c *models.Campaign) auth.Ability[models.User] {
	return WaiveCampaign(c)
}
