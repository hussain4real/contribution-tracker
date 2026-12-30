package finance

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	netmail "net/mail"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"app/enums"
	"app/mails"
	"app/models"
	"app/plans"
	"app/whatsapp"
)

type InvitationOptions struct {
	Roles      []map[string]string  `json:"roles"`
	Categories []InvitationCategory `json:"categories"`
}

type InvitationCategory struct {
	ID            int64  `json:"id" db:"id"`
	Name          string `json:"name" db:"name"`
	Slug          string `json:"slug" db:"slug"`
	MonthlyAmount int64  `json:"monthly_amount" db:"monthly_amount"`
}

func InvitationOptionsFor(ctx context.Context, member *models.FamilyMembership) (*InvitationOptions, error) {
	if !member.CanInvite(enums.RoleMember) {
		return nil, nil
	}
	opts := &InvitationOptions{}
	for _, role := range []enums.Role{enums.RoleMember, enums.RoleFinancialSecretary, enums.RoleAdmin} {
		if member.CanInvite(role) {
			opts.Roles = append(opts.Roles, map[string]string{"value": string(role), "label": role.Label()})
		}
	}
	cats, err := db.Table("family_categories").WhereEq("family_id", member.FamilyID).
		Select("id", "name", "slug", "monthly_amount").OrderBy("sort_order").OrderBy("name").Get[InvitationCategory](ctx)
	if err != nil {
		return nil, err
	}
	opts.Categories = cats
	return opts, nil
}

type CreateInvitationInput struct {
	Family           *models.Family
	InvitedBy        *models.User
	DeliveryMethod   enums.InvitationDeliveryMethod
	Email            *string
	WhatsappPhone    *string
	Role             enums.Role
	FamilyCategoryID *int64
}

type InvitationError struct {
	Field   string
	Message string
}

func (e *InvitationError) Error() string { return e.Message }

var ErrCannotInvite = errors.New("you don’t have permission to send this invitation")

var (
	phoneSeparators = regexp.MustCompile(`[\s().\p{Zs}-]`)
	invitationPhone = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)
)

func InvitationPhone(raw string) string {
	phone := phoneSeparators.ReplaceAllString(strings.TrimSpace(raw), "")
	if strings.HasPrefix(phone, "00") {
		phone = "+" + phone[2:]
	}
	if !invitationPhone.MatchString(phone) {
		return ""
	}
	return phone
}

func invitationEmail(raw string) string {
	email := strings.ToLower(strings.TrimSpace(raw))
	parsed, err := netmail.ParseAddress(email)
	_, domain, _ := strings.Cut(email, "@")
	if err != nil || parsed.Address != email || len(email) > 255 || !strings.Contains(domain, ".") ||
		strings.ContainsAny(email, " \t\r\n,;<>") {
		return ""
	}
	return email
}

// CheckInvitation runs the same checks for a preview and for the final, locked creation.
func CheckInvitation(ctx context.Context, in CreateInvitationInput) (CreateInvitationInput, error) {
	if in.Role == "" {
		in.Role = enums.RoleMember
	}
	if !in.Role.Valid() {
		return in, &InvitationError{"role", "Select a valid role."}
	}
	if in.Family == nil || in.InvitedBy == nil || in.Family.IsArchived() || in.Family.IsSuspended() {
		return in, ErrCannotInvite
	}
	actor, err := model.Query[models.FamilyMembership]().WhereEq("family_id", in.Family.ID).
		WhereEq("user_id", in.InvitedBy.ID).WhereNull("archived_at").With("family_role").First(ctx)
	if db.IsNotFound(err) {
		return in, ErrCannotInvite
	}
	if err != nil {
		return in, err
	}
	if !actor.CanInvite(in.Role) {
		return in, ErrCannotInvite
	}
	if msg, err := plans.MemberLimitError(ctx, in.Family); err != nil {
		return in, err
	} else if msg != nil {
		return in, &InvitationError{"delivery_method", *msg}
	}
	if limit := in.Family.MaxMembers; limit != nil {
		count, err := db.Table("family_members").WhereEq("family_id", in.Family.ID).WhereNull("archived_at").Count(ctx)
		if err != nil {
			return in, err
		}
		if int64(count) >= *limit {
			return in, &InvitationError{"delivery_method", fmt.Sprintf("This family has reached its active member limit of %d.", *limit)}
		}
	}
	if in.FamilyCategoryID != nil {
		exists, err := db.Table("family_categories").WhereEq("family_id", in.Family.ID).WhereEq("id", *in.FamilyCategoryID).Exists(ctx)
		if err != nil {
			return in, err
		}
		if !exists {
			return in, &InvitationError{"family_category_id", "The selected category does not belong to this family."}
		}
	}

	members := db.Table("family_members").Join("users", "users.id", "=", "family_members.user_id").
		WhereEq("family_members.family_id", in.Family.ID)
	pending := db.Table("family_invitations").WhereEq("family_id", in.Family.ID).
		WhereEq("delivery_method", in.DeliveryMethod).WhereNull("accepted_at").WhereGt("expires_at", date.Now(ctx).UTC())
	var field, label string
	switch in.DeliveryMethod {
	case enums.InvitationDeliveryMethodEmail:
		field, label = "email", "email address"
		if in.Email == nil || invitationEmail(*in.Email) == "" {
			return in, &InvitationError{field, "Enter one valid email address."}
		}
		email := invitationEmail(*in.Email)
		in.Email, in.WhatsappPhone = &email, nil
		members = members.WhereRaw("LOWER(users.email) = ?", email)
		pending = pending.WhereRaw("LOWER(email) = ?", email)
	case enums.InvitationDeliveryMethodWhatsApp:
		field, label = "whatsapp_phone", "WhatsApp number"
		if in.WhatsappPhone == nil || InvitationPhone(*in.WhatsappPhone) == "" {
			return in, &InvitationError{field, "Include the country code, for example +2348012345678."}
		}
		phone := InvitationPhone(*in.WhatsappPhone)
		in.Email, in.WhatsappPhone = nil, &phone
		numbers := []string{phone, phone[1:]}
		members = members.WhereIn("users.whatsapp_phone", numbers)
		pending = pending.WhereIn("whatsapp_phone", numbers)
	default:
		return in, &InvitationError{"delivery_method", "Select a valid delivery method."}
	}
	if exists, err := members.Exists(ctx); err != nil {
		return in, err
	} else if exists {
		return in, &InvitationError{field, "This " + label + " already belongs to a member of your family."}
	}
	if exists, err := pending.Exists(ctx); err != nil {
		return in, err
	} else if exists {
		return in, &InvitationError{field, "An invitation is already pending for this " + label + "."}
	}
	return in, nil
}

func CreateInvitation(ctx context.Context, input CreateInvitationInput) (*models.FamilyInvitation, error) {
	if input.Family == nil {
		return nil, ErrCannotInvite
	}
	return db.TransactionValue(ctx, func(ctx context.Context) (*models.FamilyInvitation, error) {
		// Serialize duplicate checks across the web form and both assistants.
		family, err := model.Query[models.Family]().WhereEq("id", input.Family.ID).LockForUpdate().First(ctx)
		if err != nil {
			return nil, err
		}
		input.Family = &family
		in, err := CheckInvitation(ctx, input)
		if err != nil {
			return nil, err
		}
		var token [32]byte
		if _, err := rand.Read(token[:]); err != nil {
			return nil, err
		}
		inv := models.FamilyInvitation{
			FamilyID: family.ID, InvitedBy: &in.InvitedBy.ID, Email: in.Email, DeliveryMethod: in.DeliveryMethod,
			WhatsappPhone: in.WhatsappPhone, Role: in.Role, FamilyCategoryID: in.FamilyCategoryID,
			Token: hex.EncodeToString(token[:]), ExpiresAt: date.Now(ctx).UTC().Add(7 * 24 * time.Hour),
		}
		if err := model.Create(ctx, &inv); err != nil {
			return nil, err
		}
		return &inv, nil
	})
}

func DeliverInvitation(ctx context.Context, family *models.Family, inv *models.FamilyInvitation, client *whatsapp.Client) error {
	acceptURL := urls.To(ctx, "/invitations/"+inv.Token+"/accept")
	if inv.DeliveryMethod == enums.InvitationDeliveryMethodWhatsApp {
		if res := client.SendInvitation(ctx, family.ID, inv.Contact(), family.Name, inv.Role.Label(), acceptURL); !res.Success || res.WAMessageID == "" {
			return errors.New("WhatsApp invitation delivery could not be confirmed")
		}
		return nil
	}
	return mail.To(mail.Addr(inv.Contact())).Send(ctx, mails.FamilyInvitationMail{
		Invitation: *inv, FamilyName: family.Name, RoleLabel: inv.Role.Label(),
		ExpiresAt: inv.ExpiresAt.Format("Jan 2, 2006"), AcceptURL: acceptURL,
	})
}
