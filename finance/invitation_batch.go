package finance

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
	"app/plans"
	"app/whatsapp"
)

const MaxInvitationBatch = 20

type InvitationBatch struct {
	Base            CreateInvitationInput
	Contacts        []string
	LinkID, GrantID int64
}

type InvitationQueued struct {
	ID            int64
	Authorization string
}

type InvitationAuthorization struct {
	ID, FamilyID, MembershipID, ActorID int64
	LinkID, GrantID                     int64
	Role                                enums.Role
	CategoryID                          *int64
	Contact, FamilyName, Token          string
	Deadline                            time.Time
}

func (b InvitationBatch) Check(ctx context.Context, client *whatsapp.Client) error {
	_, _, err := b.prepare(ctx, client)
	return err
}

func (b InvitationBatch) prepare(ctx context.Context, client *whatsapp.Client) ([]CreateInvitationInput, int64, error) {
	if len(b.Contacts) < 2 || len(b.Contacts) > MaxInvitationBatch {
		return nil, 0, &InvitationError{"contacts", fmt.Sprintf("Choose between 2 and %d contacts for a group of invitations.", MaxInvitationBatch)}
	}
	actorID, err := checkInvitationScope(ctx, &b.Base, len(b.Contacts))
	if err != nil {
		return nil, 0, err
	}
	inputs := make([]CreateInvitationInput, 0, len(b.Contacts))
	seen := make(map[string]int, len(b.Contacts))
	phones := 0
	for index, raw := range b.Contacts {
		in := b.Base
		if strings.Contains(raw, "@") {
			in.DeliveryMethod, in.Email = enums.InvitationDeliveryMethodEmail, &raw
		} else {
			in.DeliveryMethod, in.WhatsappPhone = enums.InvitationDeliveryMethodWhatsApp, &raw
			phones++
		}
		in, err = checkInvitationContact(ctx, in, 0)
		field := fmt.Sprintf("contacts.%d", index)
		if invalid, ok := errors.AsType[*InvitationError](err); ok {
			return nil, 0, &InvitationError{field, fmt.Sprintf("Contact %d. %s", index+1, invalid.Message)}
		}
		if err != nil {
			return nil, 0, err
		}
		var destination string
		if in.Email != nil {
			destination = *in.Email
		} else {
			destination = *in.WhatsappPhone
		}
		if previous, ok := seen[destination]; ok {
			return nil, 0, &InvitationError{field, fmt.Sprintf("Contact %d repeats contact %d. Choose each destination once.", index+1, previous+1)}
		}
		seen[destination] = index
		inputs = append(inputs, in)
	}
	if phones > 0 {
		if err := checkInvitationWhatsApp(ctx, b.Base.Family, client, phones); err != nil {
			return nil, 0, err
		}
	}
	return inputs, actorID, nil
}

func checkInvitationWhatsApp(ctx context.Context, family *models.Family, client *whatsapp.Client, count int) error {
	cfg := client.Config()
	if cfg.Invitation.Name == "" || cfg.PhoneNumberID == "" || cfg.AccessToken == "" {
		return &InvitationError{"contacts", "WhatsApp invitations are unavailable. Use email or try again later."}
	}
	return checkInvitationWhatsAppQuota(ctx, family, count)
}

func checkInvitationWhatsAppQuota(ctx context.Context, family *models.Family, count int) error {
	allowed, err := plans.WhatsAppCapacity(ctx, family, count)
	if err != nil {
		return err
	}
	if !allowed {
		return &InvitationError{"contacts", "There aren’t enough WhatsApp messages left this month for these invitations."}
	}
	return nil
}

// Queue validates the whole selection under the family lock. Listeners run after commit.
func (b InvitationBatch) Queue(ctx context.Context, client *whatsapp.Client) error {
	if b.Base.Family == nil {
		return ErrCannotInvite
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		family, err := model.Query[models.Family]().WhereEq("id", b.Base.Family.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if family.Name != b.Base.Family.Name {
			return &InvitationError{"contacts", "Your family name changed. Review the invitations again."}
		}
		b.Base.Family = &family
		inputs, actorID, err := b.prepare(ctx, client)
		if err != nil {
			return err
		}
		deadline := date.Now(ctx).UTC().Add(models.InvitationQueueLifetime)
		for _, in := range inputs {
			status := "queued"
			inv, err := insertInvitation(ctx, in, &status)
			if err != nil {
				return err
			}
			sealed, err := crypt.Encrypt(ctx, InvitationAuthorization{
				ID: inv.ID, FamilyID: family.ID, ActorID: in.InvitedBy.ID, MembershipID: actorID,
				LinkID: b.LinkID, GrantID: b.GrantID, Role: inv.Role, CategoryID: inv.FamilyCategoryID,
				Contact: inv.Contact(), FamilyName: family.Name, Token: inv.Token, Deadline: deadline,
			})
			if err != nil {
				return err
			}
			if err := event.Dispatch(ctx, InvitationQueued{ID: inv.ID, Authorization: sealed}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (a InvitationAuthorization) canSend(ctx context.Context, family *models.Family, inv *models.FamilyInvitation, client *whatsapp.Client) error {
	now := date.Now(ctx).UTC()
	if !a.Deadline.After(now) || !inv.IsPending(now) || inv.InvitedBy == nil || *inv.InvitedBy != a.ActorID || inv.Contact() != a.Contact ||
		inv.Token != a.Token || inv.Role != a.Role || family.Name != a.FamilyName || (inv.FamilyCategoryID == nil) != (a.CategoryID == nil) ||
		(a.CategoryID != nil && *a.CategoryID != *inv.FamilyCategoryID) {
		return ErrCannotInvite
	}
	actor, err := model.Query[models.User]().WhereEq("id", a.ActorID).First(ctx)
	if db.IsNotFound(err) {
		return ErrCannotInvite
	}
	if err != nil {
		return err
	}
	in := CreateInvitationInput{Family: family, InvitedBy: &actor, DeliveryMethod: inv.DeliveryMethod, Email: inv.Email, WhatsappPhone: inv.WhatsappPhone, Role: inv.Role, FamilyCategoryID: inv.FamilyCategoryID}
	id, err := checkInvitationScope(ctx, &in, 0)
	if err != nil {
		return err
	}
	if id != a.MembershipID {
		return ErrCannotInvite
	}
	if _, err := checkInvitationContact(ctx, in, inv.ID); err != nil {
		return err
	}
	if inv.DeliveryMethod == enums.InvitationDeliveryMethodWhatsApp {
		return checkInvitationWhatsApp(ctx, family, client, 0)
	}
	return nil
}

func SkipQueuedInvitation(ctx context.Context, id int64) error {
	now := date.Now(ctx).UTC()
	_, err := db.Table("family_invitations").WhereEq("id", id).WhereEq("delivery_status", "queued").WhereNull("accepted_at").
		Update(ctx, db.Values{"delivery_status": "not_sent", "expires_at": now, "updated_at": now})
	return err
}

func (a InvitationAuthorization) Send(ctx context.Context, client *whatsapp.Client) error {
	var family models.Family
	var inv models.FamilyInvitation
	claimed := false
	err := db.Transaction(ctx, func(ctx context.Context) error {
		var err error
		family, err = model.Query[models.Family]().WhereEq("id", a.FamilyID).LockForUpdate().First(ctx)
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		inv, err = model.Query[models.FamilyInvitation]().WhereEq("family_id", a.FamilyID).WhereEq("id", a.ID).
			WhereEq("delivery_status", "queued").LockForUpdate().First(ctx)
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if err = a.canSend(ctx, &family, &inv, client); err != nil {
			if _, invalid := errors.AsType[*InvitationError](err); invalid || errors.Is(err, ErrCannotInvite) {
				return SkipQueuedInvitation(ctx, a.ID)
			}
			return err
		}
		n, err := db.Table("family_invitations").WhereEq("id", a.ID).WhereEq("delivery_status", "queued").
			Update(ctx, db.Values{"delivery_status": "sending", "updated_at": date.Now(ctx).UTC()})
		claimed = n == 1
		return err
	})
	if err != nil || !claimed {
		return err
	}
	// Once a provider call starts a timeout could mean acceptance. Never retry a claimed send.
	return DeliverInvitation(ctx, &family, &inv, client)
}

func finishQueuedInvitation(ctx context.Context, inv *models.FamilyInvitation, confirmed bool) error {
	status := "unconfirmed"
	if confirmed {
		status = "submitted"
	}
	_, err := db.Table("family_invitations").WhereEq("id", inv.ID).WhereEq("family_id", inv.FamilyID).WhereEq("delivery_status", "sending").
		Update(ctx, db.Values{"delivery_status": status, "updated_at": date.Now(ctx).UTC()})
	return err
}

// Replace the reservation with the outbound message atomically under the same lock as quota checks.
func finishWhatsAppInvitation(ctx context.Context, inv *models.FamilyInvitation, row *models.WhatsAppMessage) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := model.Query[models.Family]().WhereEq("id", inv.FamilyID).LockForUpdate().First(ctx); err != nil {
			return err
		}
		if row != nil {
			if err := model.Create(ctx, row); err != nil {
				return err
			}
		}
		return finishQueuedInvitation(ctx, inv, row != nil && row.WAMessageID != nil)
	})
}
