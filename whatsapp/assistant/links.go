package assistant

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/agents"
	"app/models"
	"app/plans"
	"app/services"
	"app/whatsapp"
)

const (
	codeTTL     = 10 * time.Minute
	maxAttempts = 5
)

var phoneDigits = regexp.MustCompile(`^[1-9][0-9]{6,14}$`)

type Status struct {
	UserID              int64      `json:"userId"`
	BusinessPhone       string     `json:"businessPhone,omitempty"`
	Family              string     `json:"family,omitempty"`
	Linked              bool       `json:"linked"`
	Treasurer           bool       `json:"treasurer"`
	LinkID              int64      `json:"linkId,omitempty"`
	FamilyID            int64      `json:"familyId,omitempty"`
	CanSubmitProof      bool       `json:"canSubmitProof"`
	CanPayOnline        bool       `json:"canPayOnline"`
	CanCheckPayments    bool       `json:"canCheckPayments"`
	CanViewCampaigns    bool       `json:"canViewCampaigns"`
	CanRemind           bool       `json:"canRemind"`
	CanInvite           bool       `json:"canInvite"`
	CanRecordPayment    bool       `json:"canRecordPayment"`
	CanRecordExpense    bool       `json:"canRecordExpense"`
	CanApproveExpense   bool       `json:"canApproveExpense"`
	CanReviewProof      bool       `json:"canReviewProof"`
	CanTransact         bool       `json:"canTransact"`
	TransactionsEnabled bool       `json:"transactionsEnabled"`
	SpokenReplies       bool       `json:"spokenReplies"`
	SpeechAvailable     bool       `json:"speechAvailable"`
	Expired             bool       `json:"expired,omitempty"`
	ExpiresAt           *time.Time `json:"expiresAt,omitempty"`
	Unavailable         string     `json:"unavailable,omitempty"`
	Code                string     `json:"code,omitempty"`
	familyID            int64
}

func Profile(ctx context.Context, user *models.User) (Status, error) {
	cfg := services.From(ctx).WhatsApp.Config()
	state := Status{UserID: user.ID}
	link, err := model.Query[models.WhatsAppAssistantLink]().WhereEq("user_id", user.ID).First(ctx)
	if err != nil && !db.IsNotFound(err) {
		return state, err
	}
	familyID, _ := user.CurrentFamilyIDOrDefault()
	if link.ID != 0 && matches(&link, user) {
		state.Linked = link.LinkedAt != nil
		state.Expired = codeExpired(&link, date.Now(ctx))
		if !state.Expired {
			if !state.Linked {
				state.ExpiresAt = link.ExpiresAt
			}
			familyID = link.FamilyID
		}
	}
	if state.Linked {
		state.LinkID, state.FamilyID = link.ID, familyID
		state.SpeechAvailable = speechAvailable(ctx)
		state.SpokenReplies, err = db.Table("whatsapp_spoken_replies").WhereEq("link_id", link.ID).
			WhereRaw("membership_id IN (SELECT id FROM family_members WHERE user_id = ? AND family_id = ?)", user.ID, familyID).Exists(ctx)
		if err != nil {
			return state, err
		}
	}
	if cfg.PhoneNumberID == "" || cfg.AccessToken == "" || cfg.AppSecret == "" {
		state.Unavailable = "WhatsApp Assistant is unavailable in this environment."
		return state, nil
	}
	if number := whatsapp.NormalisePhone(cfg.DisplayPhone); phoneDigits.MatchString(number) {
		state.BusinessPhone = number
	}
	if !user.HasVerifiedEmail() || !user.HasVerifiedWhatsApp() || user.IsArchived() || user.MustChangePassword() {
		state.Unavailable = "Verify your email and WhatsApp number before linking."
		return state, nil
	}
	owner, err := verifiedOwner(ctx, whatsapp.NormalisePhone(*user.WhatsappPhone))
	if err != nil {
		return state, err
	}
	if owner == nil || owner.ID != user.ID {
		state.Unavailable = "Use a WhatsApp number verified on only one FamilyFund account."
		return state, nil
	}
	member, err := access(ctx, owner, familyID)
	if err != nil {
		return state, err
	}
	if member == nil {
		state.Unavailable = "This family needs access to both AI Assistant and WhatsApp messaging."
		return state, nil
	}
	state.Family = member.Family.Name
	state.Treasurer = member.CanReport()
	state.CanSubmitProof = member.Transactions.Proof
	state.CanCheckPayments = member.CanCheckPayments
	state.CanPayOnline, state.CanViewCampaigns = member.CanPayOnline, member.CanViewCampaigns
	if state.Linked {
		state.CanTransact = member.Transactions.Eligible()
		state.CanRemind = member.Transactions.Remind
		state.CanInvite = member.Transactions.Invite
		state.CanRecordPayment = member.Transactions.Payment
		state.CanRecordExpense = member.Transactions.Expense
		state.CanApproveExpense = member.Transactions.Decide
		state.CanReviewProof = member.Transactions.ReviewProof
		state.TransactionsEnabled = member.Transactions.GrantID > 0
	}
	state.familyID = member.FamilyID
	quota, err := plans.WhatsAppQuotaError(ctx, member.Family)
	if err != nil {
		return state, err
	}
	if quota != nil {
		state.Unavailable = *quota
	}
	return state, nil
}

func codeExpired(link *models.WhatsAppAssistantLink, now time.Time) bool {
	return link.LinkedAt == nil && (link.ExpiresAt == nil || !link.ExpiresAt.After(now) || link.CodeHash == nil || link.Attempts >= maxAttempts)
}

func Issue(ctx context.Context, userID int64) (Status, error) {
	var state Status
	err := db.Transaction(ctx, func(ctx context.Context) error {
		user, err := model.Query[models.User]().WhereEq("id", userID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		state, err = Profile(ctx, &user)
		if err != nil || state.Unavailable != "" || state.Linked {
			return err
		}
		n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
		if err != nil {
			return err
		}
		code := fmt.Sprintf("%06d", n.Int64())
		digest, err := hash.Make(ctx, code)
		if err != nil {
			return err
		}
		if err := Disconnect(ctx, userID); err != nil {
			return err
		}
		expiresAt := date.Now(ctx).UTC().Add(codeTTL)
		link := models.WhatsAppAssistantLink{
			UserID: userID, FamilyID: state.familyID,
			Phone: whatsapp.NormalisePhone(*user.WhatsappPhone), VerifiedAt: *user.WhatsappVerifiedAt,
			CodeHash: &digest, ExpiresAt: &expiresAt,
		}
		if err := model.Create(ctx, &link); err != nil {
			return err
		}
		state.Expired = false
		state.Code = code
		state.ExpiresAt = link.ExpiresAt
		return nil
	})
	return state, err
}

func Disconnect(ctx context.Context, userID int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		link, err := model.Query[models.WhatsAppAssistantLink]().WhereEq("user_id", userID).LockForUpdate().First(ctx)
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		// A delayed webhook must keep the privacy of the chat at send time.
		_, err = db.Table("whatsapp_assistant_disconnects").Upsert(ctx,
			[]db.Values{{"phone_hash": phoneHash(link.Phone), "private_through": date.Now(ctx).Unix()}},
			[]string{"phone_hash"}, []string{"private_through"})
		if err != nil {
			return err
		}
		_, err = db.Table("whatsapp_assistant_links").WhereEq("id", link.ID).Delete(ctx)
		return err
	})
}

func phoneHash(phone string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(phone)))
}

func verifiedOwner(ctx context.Context, phone string) (*models.User, error) {
	if !phoneDigits.MatchString(phone) {
		return nil, nil
	}
	users, err := model.Query[models.User]().
		WhereIn("whatsapp_phone", []string{"+" + phone, phone}).
		WhereNotNull("whatsapp_verified_at").WhereNull("archived_at").Limit(2).Get(ctx)
	if err != nil || len(users) != 1 || !users[0].HasVerifiedEmail() || users[0].MustChangePassword() {
		return nil, err
	}
	return &users[0], nil
}

func matches(link *models.WhatsAppAssistantLink, user *models.User) bool {
	return user != nil && user.ID == link.UserID && user.HasVerifiedWhatsApp() &&
		whatsapp.NormalisePhone(*user.WhatsappPhone) == link.Phone && link.VerifiedAt.Equal(*user.WhatsappVerifiedAt)
}

// The chat's family is independent of the workspace selected in the browser.
func access(ctx context.Context, user *models.User, familyID int64) (*agents.WhatsAppMember, error) {
	if familyID == 0 {
		return nil, nil
	}
	scoped := *user
	scoped.CurrentFamilyID = &familyID
	family, member, err := agents.CheckAccess(ctx, &scoped)
	if err != nil {
		var denied *agents.StatusError
		if errors.As(err, &denied) && denied.StatusCode() == http.StatusForbidden {
			return nil, nil
		}
		return nil, err
	}
	ent, err := plans.ForFamily(ctx, family)
	if err != nil || !plans.AllowsStrict(ent, plans.WhatsappMessaging) || !plans.AllowsStrict(ent, plans.AiAssistant) {
		return nil, err
	}
	result, err := agents.NewWhatsAppMember(ctx, member, ent, services.From(ctx).Paystack.IsConfigured())
	if err != nil {
		return nil, err
	}
	id, err := db.Table("whatsapp_transaction_grants").
		Join("whatsapp_assistant_links", "whatsapp_assistant_links.id", "=", "whatsapp_transaction_grants.link_id").
		WhereEq("whatsapp_assistant_links.user_id", user.ID).
		WhereEq("whatsapp_assistant_links.family_id", familyID).
		WhereEq("whatsapp_transaction_grants.membership_id", member.ID).
		Value[int64](ctx, "whatsapp_transaction_grants.id")
	if err != nil && !db.IsNotFound(err) {
		return nil, err
	}
	result.Transactions.GrantID = id
	return result, nil
}
