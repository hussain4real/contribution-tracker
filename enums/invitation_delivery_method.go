package enums

type InvitationDeliveryMethod string

const (
	InvitationDeliveryMethodEmail    InvitationDeliveryMethod = "email"
	InvitationDeliveryMethodWhatsApp InvitationDeliveryMethod = "whatsapp"
)

func AllInvitationDeliveryMethods() []InvitationDeliveryMethod {
	return []InvitationDeliveryMethod{
		InvitationDeliveryMethodEmail,
		InvitationDeliveryMethodWhatsApp,
	}
}

func (m InvitationDeliveryMethod) Valid() bool {
	switch m {
	case InvitationDeliveryMethodEmail, InvitationDeliveryMethodWhatsApp:
		return true
	default:
		return false
	}
}

func (m InvitationDeliveryMethod) String() string {
	return string(m)
}

func (m InvitationDeliveryMethod) Label() string {
	switch m {
	case InvitationDeliveryMethodEmail:
		return "Email"
	case InvitationDeliveryMethodWhatsApp:
		return "WhatsApp"
	default:
		return string(m)
	}
}
