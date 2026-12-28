package enums

type CampaignScheduleType string

const (
	CampaignScheduleTypeOneTime     CampaignScheduleType = "one_time"
	CampaignScheduleTypeInstallment CampaignScheduleType = "installment"
)

func AllCampaignScheduleTypes() []CampaignScheduleType {
	return []CampaignScheduleType{
		CampaignScheduleTypeOneTime,
		CampaignScheduleTypeInstallment,
	}
}

func (t CampaignScheduleType) Valid() bool {
	switch t {
	case CampaignScheduleTypeOneTime, CampaignScheduleTypeInstallment:
		return true
	default:
		return false
	}
}

func (t CampaignScheduleType) String() string {
	return string(t)
}

func (t CampaignScheduleType) Label() string {
	switch t {
	case CampaignScheduleTypeOneTime:
		return "One-time"
	case CampaignScheduleTypeInstallment:
		return "Installments"
	default:
		return string(t)
	}
}
