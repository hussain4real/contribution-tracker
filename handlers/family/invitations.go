package family

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/enums"
	"app/finance"
	"app/models"
	"app/plans"
	"app/services"
)

type InvitationIndexQuery struct {
	Invite bool `json:"invite"`
}

type StoreInvitationForm struct {
	Contacts         []string `json:"contacts"`
	Email            *string  `json:"email" transform:"lowercase"`
	DeliveryMethod   string   `json:"delivery_method"`
	WhatsappPhone    *string  `json:"whatsapp_phone"`
	Role             string   `json:"role"`
	FamilyCategoryID *int64   `json:"family_category_id"`
}

func (f *StoreInvitationForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Contacts, rule.Max(finance.MaxInvitationBatch), rule.Each(rule.Required, rule.Max(255))),
		rule.Field(&f.Email, rule.Email, rule.Max(255)),
		rule.Field(&f.WhatsappPhone, rule.Max(32)),
		rule.Field(&f.Role, rule.Max(32)),
	)
}

// InvitationIndex lists invitations and options to invite new members.
func InvitationIndex(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil || !user.CanAddMembers() {
		return web.Abort(http.StatusForbidden)
	}
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}

	query, err := r.Query[InvitationIndexQuery]()
	if err != nil {
		return web.Fail(err)
	}

	invs, err := model.Query[models.FamilyInvitation]().
		WhereEq("family_id", family.ID).
		With("inviter").
		With("family_category").
		OrderByDesc("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	now := date.Now(r).UTC()
	items := make([]map[string]any, 0, len(invs))
	for _, inv := range invs {
		status := inv.DeliveryStatus
		if status != nil && !inv.CreatedAt.Add(models.InvitationQueueLifetime).After(now) {
			if *status == "sending" {
				s := "unconfirmed"
				status = &s
			}
			if *status == "queued" {
				s := "not_sent"
				status = &s
			}
		}
		var catLabel *string
		if inv.FamilyCategory != nil {
			n := inv.FamilyCategory.Name
			catLabel = &n
		}
		var inviterName *string
		if inv.Inviter != nil {
			n := inv.Inviter.Name
			inviterName = &n
		}
		items = append(items, map[string]any{
			"id":                    inv.ID,
			"email":                 inv.Email,
			"delivery_method":       string(inv.DeliveryMethod),
			"delivery_method_label": inv.DeliveryMethod.Label(),
			"delivery_status":       status,
			"whatsapp_phone":        inv.WhatsappPhone,
			"contact":               inv.Contact(),
			"role":                  string(inv.Role),
			"role_label":            inv.Role.Label(),
			"family_category_id":    inv.FamilyCategoryID,
			"category_label":        catLabel,
			"invited_by":            inviterName,
			"is_accepted":           inv.IsAccepted(),
			"is_expired":            inv.IsExpired(now),
			"is_pending":            inv.IsPending(now),
			"can_cancel":            user.CanManageRoles() || inv.Role == enums.RoleMember,
			"expires_at":            inv.ExpiresAt.UTC().Format("2006-01-02"),
			"created_at":            inv.CreatedAt.UTC().Format("2006-01-02"),
		})
	}

	options, err := finance.InvitationOptionsFor(r, user.MembershipForFamilyID(family.ID), family, user)
	if err != nil {
		return web.Fail(err)
	}
	if options == nil {
		return web.Abort(http.StatusForbidden)
	}

	return inertia.Render("Family/Invitations", inertia.Props{
		"invitations":      items,
		"family_name":      family.Name,
		"open_invite_form": query.Invite,
		"roles":            options.Roles,
		"defaultCountry":   options.DefaultCountry,
		"categories":       options.Categories,
	})
}

// InvitationStore creates a pending invitation via email or WhatsApp.
func InvitationStore(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil || !user.CanAddMembers() {
		return web.Abort(http.StatusForbidden)
	}
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}

	form, err := r.Validate[StoreInvitationForm]()
	if err != nil {
		return web.Fail(err)
	}

	method := enums.InvitationDeliveryMethod(strings.TrimSpace(form.DeliveryMethod))
	if method == "" {
		method = enums.InvitationDeliveryMethodEmail
	}
	role := enums.Role(strings.TrimSpace(form.Role))
	if role == "" {
		role = enums.RoleMember
	}
	if !role.Valid() {
		return web.Invalid("role", "Select a valid role.")
	}
	if !user.CanManageRoles() && role != enums.RoleMember {
		return web.Abort(http.StatusForbidden)
	}

	if len(form.Contacts) > 0 {
		if form.Email != nil || form.WhatsappPhone != nil || form.DeliveryMethod != "" {
			return web.Invalid("contacts", "Choose a list of contacts or a single destination.")
		}
		contacts := form.Contacts
		country := finance.InvitationCountry(family, user)
		for index, contact := range contacts {
			if !strings.Contains(contact, "@") {
				contacts[index] = finance.LocalInvitationPhone(contact, country)
			}
		}
		batch := finance.InvitationBatch{
			Base:     finance.CreateInvitationInput{Family: family, InvitedBy: user, Role: role, FamilyCategoryID: form.FamilyCategoryID},
			Contacts: contacts,
		}
		if err := batch.Queue(r, services.From(r).WhatsApp); err != nil {
			return invitationFailure(err)
		}
		return web.Back().With("success", fmt.Sprintf("%d invitations queued. Track sending in Family Invitations.", len(contacts)))
	}
	if method == enums.InvitationDeliveryMethodWhatsApp && form.WhatsappPhone != nil {
		number := finance.LocalInvitationPhone(*form.WhatsappPhone, finance.InvitationCountry(family, user))
		form.WhatsappPhone = &number
	}
	inv, err := finance.CreateInvitation(r, finance.CreateInvitationInput{
		Family:           family,
		InvitedBy:        user,
		DeliveryMethod:   method,
		Email:            form.Email,
		WhatsappPhone:    form.WhatsappPhone,
		Role:             role,
		FamilyCategoryID: form.FamilyCategoryID,
	})
	if err != nil {
		return invitationFailure(err)
	}

	if err := finance.DeliverInvitation(r, family, inv, services.From(r).WhatsApp); err != nil {
		return web.Back().With("error", "Invitation created, but delivery couldn’t be confirmed. Check Family Invitations before trying again.")
	}
	return web.Back().With("success", fmt.Sprintf("Invitation sent to %s via %s.", inv.Contact(), inv.DeliveryMethod.Label()))
}

func invitationFailure(err error) *web.Response {
	if errors.Is(err, finance.ErrCannotInvite) {
		return web.Abort(http.StatusForbidden)
	}
	if invalid, ok := errors.AsType[*finance.InvitationError](err); ok {
		return web.Invalid(invalid.Field, invalid.Message)
	}
	return web.Fail(err)
}

// InvitationDestroy cancels a pending family invitation.
func InvitationDestroy(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil || !user.CanAddMembers() {
		return web.Abort(http.StatusForbidden)
	}
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}

	inv, err := model.FromRoute[models.FamilyInvitation](r, "invitation")
	if err != nil {
		return web.Fail(err)
	}
	if inv.FamilyID != family.ID {
		return web.Abort(http.StatusNotFound)
	}
	if !user.CanManageRoles() && inv.Role != enums.RoleMember {
		return web.Abort(http.StatusForbidden)
	}

	if err := model.Delete(r, &inv); err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", "Invitation cancelled.")
}

// Accept handles the public invitation acceptance link.
func Accept(r *web.Request) *web.Response {
	token := strings.TrimSpace(r.PathValue("token"))
	if token == "" {
		return redirectHome(r).With("error", "This invitation is no longer valid.")
	}

	inv, err := model.Query[models.FamilyInvitation]().
		WhereEq("token", token).
		With("family").
		First(r)
	if errors.Is(err, sql.ErrNoRows) || inv.IsAccepted() {
		return redirectHome(r).With("error", "This invitation is no longer valid.")
	}
	if err != nil {
		return web.Fail(err)
	}

	now := date.Now(r).UTC()
	if inv.IsExpired(now) {
		return redirectHome(r).With("error", "This invitation has expired.")
	}
	if inv.Family == nil {
		return web.Abort(http.StatusNotFound)
	}
	fam := inv.Family
	if fam.IsArchived() || fam.IsSuspended() {
		return redirectHome(r).With("error", "This family is currently unavailable.")
	}
	user := models.CurrentUser(r)

	if user != nil && invitationMatchesUser(&inv, user) {
		var limitMsg string
		err := db.Transaction(r, func(ctx context.Context) error {
			lockedFam, err := model.Query[models.Family]().WhereEq("id", fam.ID).LockForUpdate().First(ctx)
			if err != nil {
				return err
			}
			if lockedFam.IsArchived() || lockedFam.IsSuspended() {
				return errFamilyUnavailable
			}
			lockedInv, err := model.Query[models.FamilyInvitation]().
				WhereEq("id", inv.ID).
				WhereNull("accepted_at").
				LockForUpdate().
				First(ctx)
			if errors.Is(err, sql.ErrNoRows) {
				return errInvitationInvalid
			}
			if err != nil {
				return err
			}
			if lockedInv.IsExpired(now) {
				return errInvitationInvalid
			}

			existing, err := model.Query[models.FamilyMembership]().
				WhereEq("family_id", lockedFam.ID).
				WhereEq("user_id", user.ID).
				First(ctx)
			if errors.Is(err, sql.ErrNoRows) {
				if msg, err := plans.MemberLimitError(ctx, &lockedFam); err != nil {
					return err
				} else if msg != nil {
					limitMsg = *msg
					return errMemberLimit
				}
				mem := models.FamilyMembership{
					FamilyID:         lockedFam.ID,
					UserID:           user.ID,
					Role:             lockedInv.Role,
					FamilyCategoryID: lockedInv.FamilyCategoryID,
				}
				if err := model.Create(ctx, &mem); err != nil {
					return err
				}
			} else if err != nil {
				return err
			} else if existing.IsArchived() {
				if msg, err := plans.MemberLimitError(ctx, &lockedFam); err != nil {
					return err
				} else if msg != nil {
					limitMsg = *msg
					return errMemberLimit
				}
				if err := model.Update(ctx, &existing, db.Values{
					"archived_at": nil,
					"updated_at":  now,
				}); err != nil {
					return err
				}
			}

			if err := model.Update(ctx, user, db.Values{
				"current_family_id": lockedFam.ID,
				"family_id":         lockedFam.ID,
				"updated_at":        now,
			}); err != nil {
				return err
			}
			return model.Update(ctx, &lockedInv, db.Values{
				"accepted_at": now,
				"updated_at":  now,
			})
		})
		if errors.Is(err, errFamilyUnavailable) {
			return redirectHome(r).With("error", "This family is currently unavailable.")
		}
		if errors.Is(err, errInvitationInvalid) {
			return redirectHome(r).With("error", "This invitation is no longer valid.")
		}
		if errors.Is(err, errMemberLimit) {
			return redirectHome(r).With("error", limitMsg)
		}
		if err != nil {
			return web.Fail(err)
		}

		if urls.Has(r, "dashboard") {
			return web.RedirectRoute("dashboard", "current_family", fam.Slug).With("success", "You joined "+fam.Name+".")
		}
		return web.Redirect("/f/"+fam.Slug+"/dashboard").With("success", "You joined "+fam.Name+".")
	}

	if user == nil && r.HasSession() {
		acceptURL := "/invitations/" + token + "/accept"
		if urls.Has(r, "invitations.accept") {
			if u, err := urls.Route(r, "invitations.accept", "token", token); err == nil {
				acceptURL = u
			}
		}
		r.Session().Put("url.intended", acceptURL)
	}

	return inertia.Render("auth/AcceptInvitation", inertia.Props{
		"invitation": map[string]any{
			"token":           inv.Token,
			"email":           inv.Email,
			"delivery_method": string(inv.DeliveryMethod),
			"whatsapp_phone":  inv.WhatsappPhone,
			"family_name":     fam.Name,
			"role_label":      inv.Role.Label(),
		},
	})
}

func invitationMatchesUser(inv *models.FamilyInvitation, user *models.User) bool {
	if inv.Email != nil && strings.EqualFold(*inv.Email, user.Email) {
		return true
	}
	return inv.WhatsappPhone != nil && user.WhatsappPhone != nil && *inv.WhatsappPhone == *user.WhatsappPhone
}

func redirectHome(r *web.Request) *web.Response {
	if urls.Has(r, "home") {
		return web.RedirectRoute("home")
	}
	return web.Redirect("/")
}

var (
	errMemberLimit       = errors.New("member limit reached")
	errFamilyUnavailable = errors.New("family unavailable")
	errInvitationInvalid = errors.New("invitation no longer valid")
)
