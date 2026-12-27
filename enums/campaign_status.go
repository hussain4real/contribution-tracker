package enums

type CampaignStatus string

const (
	CampaignStatusDraft     CampaignStatus = "draft"
	CampaignStatusActive    CampaignStatus = "active"
	CampaignStatusClosed    CampaignStatus = "closed"
	CampaignStatusCancelled CampaignStatus = "cancelled"
)

func AllCampaignStatuses() []CampaignStatus {
	return []CampaignStatus{
		CampaignStatusDraft,
		CampaignStatusActive,
		CampaignStatusClosed,
		CampaignStatusCancelled,
	}
}

func (s CampaignStatus) Valid() bool {
	switch s {
	case CampaignStatusDraft, CampaignStatusActive, CampaignStatusClosed, CampaignStatusCancelled:
		return true
	default:
		return false
	}
}

func (s CampaignStatus) String() string {
	return string(s)
}

func (s CampaignStatus) Label() string {
	switch s {
	case CampaignStatusDraft:
		return "Draft"
	case CampaignStatusActive:
		return "Active"
	case CampaignStatusClosed:
		return "Closed"
	case CampaignStatusCancelled:
		return "Cancelled"
	default:
		return string(s)
	}
}

func (s CampaignStatus) IsMutable() bool {
	return s == CampaignStatusDraft || s == CampaignStatusActive
}
