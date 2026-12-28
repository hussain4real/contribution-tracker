package enums

type CampaignAssignmentScope string

const (
	CampaignAssignmentScopeAllMembers         CampaignAssignmentScope = "all_members"
	CampaignAssignmentScopeSelectedCategories CampaignAssignmentScope = "selected_categories"
	CampaignAssignmentScopeSelectedMembers    CampaignAssignmentScope = "selected_members"
	CampaignAssignmentScopeHouseholds         CampaignAssignmentScope = "households"
)

func AllCampaignAssignmentScopes() []CampaignAssignmentScope {
	return []CampaignAssignmentScope{
		CampaignAssignmentScopeAllMembers,
		CampaignAssignmentScopeSelectedCategories,
		CampaignAssignmentScopeSelectedMembers,
		CampaignAssignmentScopeHouseholds,
	}
}

func (s CampaignAssignmentScope) Valid() bool {
	switch s {
	case CampaignAssignmentScopeAllMembers,
		CampaignAssignmentScopeSelectedCategories,
		CampaignAssignmentScopeSelectedMembers,
		CampaignAssignmentScopeHouseholds:
		return true
	default:
		return false
	}
}

func (s CampaignAssignmentScope) String() string {
	return string(s)
}

func (s CampaignAssignmentScope) Label() string {
	switch s {
	case CampaignAssignmentScopeAllMembers:
		return "All active members"
	case CampaignAssignmentScopeSelectedCategories:
		return "Selected categories"
	case CampaignAssignmentScopeSelectedMembers:
		return "Selected members"
	case CampaignAssignmentScopeHouseholds:
		return "Households"
	default:
		return string(s)
	}
}
