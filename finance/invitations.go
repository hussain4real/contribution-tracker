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
	DefaultCountry string               `json:"defaultCountry"`
	Roles          []map[string]string  `json:"roles"`
	Categories     []InvitationCategory `json:"categories"`
}

type InvitationCategory struct {
	ID            int64  `json:"id" db:"id"`
	Name          string `json:"name" db:"name"`
	Slug          string `json:"slug" db:"slug"`
	MonthlyAmount int64  `json:"monthly_amount" db:"monthly_amount"`
}

func InvitationOptionsFor(ctx context.Context, member *models.FamilyMembership, family *models.Family, user *models.User) (*InvitationOptions, error) {
	if !member.CanInvite(enums.RoleMember) {
		return nil, nil
	}
	opts := &InvitationOptions{DefaultCountry: InvitationCountry(family, user)}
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
	if _, err := checkInvitationScope(ctx, &in, 1); err != nil {
		return in, err
	}
	checked, err := checkInvitationContact(ctx, in, 0)
	if err == nil && checked.DeliveryMethod == enums.InvitationDeliveryMethodWhatsApp {
		err = checkInvitationWhatsAppQuota(ctx, in.Family, 1)
	}
	return checked, err
}

func checkInvitationScope(ctx context.Context, in *CreateInvitationInput, count int) (int64, error) {
	if in.Role == "" {
		in.Role = enums.RoleMember
	}
	if !in.Role.Valid() {
		return 0, &InvitationError{"role", "Select a valid role."}
	}
	if in.Family == nil || in.InvitedBy == nil || in.InvitedBy.IsArchived() || in.Family.IsArchived() || in.Family.IsSuspended() {
		return 0, ErrCannotInvite
	}
	actor, err := model.Query[models.FamilyMembership]().WhereEq("family_id", in.Family.ID).
		WhereEq("user_id", in.InvitedBy.ID).WhereNull("archived_at").With("family_role").First(ctx)
	if db.IsNotFound(err) {
		return 0, ErrCannotInvite
	}
	if err != nil {
		return 0, err
	}
	if !actor.CanInvite(in.Role) {
		return 0, ErrCannotInvite
	}
	if err := checkInvitationCapacity(ctx, in.Family, count); err != nil {
		return 0, err
	}
	if in.FamilyCategoryID != nil {
		exists, err := db.Table("family_categories").WhereEq("family_id", in.Family.ID).WhereEq("id", *in.FamilyCategoryID).Exists(ctx)
		if err != nil {
			return 0, err
		}
		if !exists {
			return 0, &InvitationError{"family_category_id", "The selected category does not belong to this family."}
		}
	}

	return actor.ID, nil
}

func checkInvitationCapacity(ctx context.Context, family *models.Family, additional int) error {
	ent, err := plans.ForFamily(ctx, family)
	if err != nil {
		return err
	}
	if ent.Inactive {
		return ErrCannotInvite
	}
	limit := ent.MaxMembers
	if family.MaxMembers != nil && (limit == nil || *family.MaxMembers < *limit) {
		limit = family.MaxMembers
	}
	if limit == nil {
		return nil
	}
	members, err := db.Table("family_members").WhereEq("family_id", family.ID).WhereNull("archived_at").Count(ctx)
	if err != nil {
		return err
	}
	pending, err := model.Query[models.FamilyInvitation]().WhereEq("family_id", family.ID).WhereNull("accepted_at").WhereGt("expires_at", date.Now(ctx).UTC()).Count(ctx)
	if err != nil {
		return err
	}
	if int64(members+pending+additional) > *limit {
		return &InvitationError{"delivery_method", fmt.Sprintf("This family has room for %d more invitations. Pending invitations count toward the %d-member limit.", max(0, *limit-int64(members+pending)), *limit)}
	}
	return nil
}

func checkInvitationContact(ctx context.Context, in CreateInvitationInput, existingID int64) (CreateInvitationInput, error) {
	members := db.Table("family_members").Join("users", "users.id", "=", "family_members.user_id").
		WhereEq("family_members.family_id", in.Family.ID)
	pending := db.Table("family_invitations").WhereEq("family_id", in.Family.ID).
		WhereEq("delivery_method", in.DeliveryMethod).WhereNull("accepted_at").WhereGt("expires_at", date.Now(ctx).UTC())
	if existingID != 0 {
		pending = pending.Where("id", "!=", existingID)
	}
	var field, label string
	switch in.DeliveryMethod {
	case enums.InvitationDeliveryMethodEmail:
		field, label = "email", "email address"
		var email string
		if in.Email != nil {
			email = invitationEmail(*in.Email)
		}
		if email == "" {
			return in, &InvitationError{field, "Enter one valid email address."}
		}
		in.Email, in.WhatsappPhone = &email, nil
		members = members.WhereRaw("LOWER(users.email) = ?", email)
		pending = pending.WhereRaw("LOWER(email) = ?", email)
	case enums.InvitationDeliveryMethodWhatsApp:
		field, label = "whatsapp_phone", "WhatsApp number"
		var phone string
		if in.WhatsappPhone != nil {
			phone = InvitationPhone(*in.WhatsappPhone)
		}
		if phone == "" {
			return in, &InvitationError{field, "Include the country code, for example +2348012345678."}
		}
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
		return insertInvitation(ctx, in, nil)
	})
}

func insertInvitation(ctx context.Context, in CreateInvitationInput, status *string) (*models.FamilyInvitation, error) {
	var token [32]byte
	if _, err := rand.Read(token[:]); err != nil {
		return nil, err
	}
	inv := models.FamilyInvitation{
		DeliveryStatus: status, FamilyID: in.Family.ID, InvitedBy: &in.InvitedBy.ID, Email: in.Email, DeliveryMethod: in.DeliveryMethod,
		WhatsappPhone: in.WhatsappPhone, Role: in.Role, FamilyCategoryID: in.FamilyCategoryID,
		Token: hex.EncodeToString(token[:]), ExpiresAt: date.Now(ctx).UTC().Add(7 * 24 * time.Hour),
	}
	if err := model.Create(ctx, &inv); err != nil {
		return nil, err
	}
	return &inv, nil
}

func DeliverInvitation(ctx context.Context, family *models.Family, inv *models.FamilyInvitation, client *whatsapp.Client) error {
	acceptURL := urls.To(ctx, "/invitations/"+inv.Token+"/accept")
	if inv.DeliveryMethod == enums.InvitationDeliveryMethodWhatsApp {
		row := client.PostInvitation(ctx, family.ID, inv.Contact(), family.Name, inv.Role.Label(), acceptURL)
		if inv.DeliveryStatus != nil {
			if row == nil {
				return finishQueuedInvitation(ctx, inv, false)
			}
			return whatsapp.RecordReserved(ctx, row, func(ctx context.Context) error {
				return finishQueuedInvitation(ctx, inv, row.WAMessageID != nil)
			})
		}
		if row != nil {
			if err := model.Create(ctx, row); err != nil {
				return err
			}
		}
		if row == nil || row.WAMessageID == nil {
			return errors.New("WhatsApp invitation delivery could not be confirmed")
		}
		return nil
	}
	err := mail.To(mail.Addr(inv.Contact())).Send(ctx, mails.FamilyInvitationMail{
		Invitation: *inv, FamilyName: family.Name, RoleLabel: inv.Role.Label(),
		ExpiresAt: inv.ExpiresAt.Format("Jan 2, 2006"), AcceptURL: acceptURL,
	})
	if inv.DeliveryStatus != nil {
		return finishQueuedInvitation(ctx, inv, err == nil)
	}
	return err
}
