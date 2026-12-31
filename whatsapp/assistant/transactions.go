package assistant

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/agents"
	"app/audit"
	"app/expenses"
	"app/finance"
	"app/models"
	"app/reconciliation"
	"app/whatsapp"
)

const (
	draftTTL         = 10 * time.Minute
	maxPreviewLength = 3600
	restricted       = "🔒 *Access restricted*\n\nThat action isn’t available for your role or plan in this family. Send *HELP* for your commands."
	noDraft          = "⌛ *No matching confirmation*\n\nCheck the code in your latest preview. If it expired or was already used, check your records before starting again."
	changed          = "🔄 *Please review again*\n\nThe details or permissions changed. Nothing was posted. Start again for an updated preview."
	invalidInput     = "✏️ *Check the details*\n\nUse one whole amount and a single action. Try “Record 4000 from Ada Okafor in cash today” or send *TRANSACTIONS* for more examples."
	fileHint         = "📎 *Attach your payment proof*\n\nSend a JPG, PNG or PDF up to 10 MB with a caption like *PROOF 4000*. For a transfer photo, use *SCAN* to preview the amount and date. Only send your own receipt."
)

type refusal string

func (e refusal) Error() string { return string(e) }

type transactionGuard struct {
	Access               agents.WhatsAppTransactions
	Branches             []int64
	AllBranches          bool
	Preview              string
	AwaitingConfirmation bool
	CampaignProofID      int64
	Invitation           *pendingInvitation
}

func scope(m *agents.WhatsAppMember) transactionGuard {
	return transactionGuard{Access: m.Transactions, Branches: m.BranchIDs(), AllBranches: m.BranchIDs() == nil}
}

func (g transactionGuard) matches(m *agents.WhatsAppMember) bool {
	return g.Access == m.Transactions && g.AllBranches == (m.BranchIDs() == nil) && slices.Equal(g.Branches, m.BranchIDs())
}

func (g transactionGuard) valid(ctx context.Context, member *agents.WhatsAppMember, linkID int64) (bool, error) {
	if !g.matches(member) {
		return false, nil
	}
	if g.CampaignProofID > 0 {
		if !member.CanViewCampaigns {
			return false, nil
		}
		return (pendingReply{ProofScope: "campaign"}).personalProofs(member).WhereEq("id", g.CampaignProofID).Exists(ctx)
	}
	if g.Preview == "" {
		return true, nil
	}
	link, err := model.Query[models.WhatsAppAssistantLink]().WhereEq("id", linkID).First(ctx)
	if db.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	d, err := draftFor(ctx, &link, member)
	if err != nil || d == nil || d.ID != g.Preview {
		return false, err
	}
	return d.campaignUnchanged(ctx, member)
}

type review struct {
	Body        string
	Target      int64
	BranchID    *int64
	Allocations []finance.AllocationLine
	Required    int
	Version     string
	Reminders   []reviewedReminder
}

func (r review) same(other review) bool {
	return r.Body == other.Body && r.Target == other.Target && r.Required == other.Required &&
		r.Version == other.Version && slices.Equal(r.Reminders, other.Reminders) && slices.Equal(r.Allocations, other.Allocations) &&
		((r.BranchID == nil && other.BranchID == nil) || (r.BranchID != nil && other.BranchID != nil && *r.BranchID == *other.BranchID))
}

type draft struct {
	ID, Code                       string
	FamilyID, MembershipID, LinkID int64
	Created, Expires               time.Time
	Scope                          transactionGuard
	Input                          transactionInput
	Review                         review
}

func draftFor(ctx context.Context, link *models.WhatsAppAssistantLink, member *agents.WhatsAppMember) (*draft, error) {
	now := date.Now(ctx).UTC()
	if link.PendingTransaction == nil || link.TransactionExpiresAt == nil || !link.TransactionExpiresAt.After(now) {
		return nil, nil
	}
	d, err := crypt.Decrypt[draft](ctx, *link.PendingTransaction)
	if err != nil {
		return nil, err
	}
	if d.LinkID != link.ID || d.FamilyID != member.FamilyID || d.MembershipID != member.ID ||
		!d.Expires.After(now) || !d.Scope.matches(member) {
		return nil, nil
	}
	return &d, nil
}

func (d *draft) confirmed(in transactionInput, sent time.Time) bool {
	return d != nil && d.Input.Kind != "scan" && d.Code != "" && d.Code == in.Code && in.Kind == "confirm" &&
		sent.Unix() >= d.Created.Unix() && sent.Before(d.Expires)
}

func (p *pendingReply) transaction(ctx context.Context, member *agents.WhatsAppMember, msg whatsapp.Inbound, in transactionInput) (string, error) {
	if (in.Kind == "confirm" || in.Kind == "read") && msg.Type != "text" {
		return typedAction, nil
	}
	switch in.Kind {
	case "invite_help":
		return invitationHelp(ctx, member, in.Invitation.InvalidContact), nil
	case "expense_details":
		if !member.Transactions.Expense {
			return restricted, nil
		}
		if !member.Transactions.Enabled() {
			return transactionHelp(ctx, member), nil
		}
		return "🧾 *What did you spend and what was it for?*\n\nInclude one whole amount, the purpose and, if needed, the date. Try “We spent 1500 on transport yesterday. Please log it.” I’ll show you what happens before you confirm.", nil
	case "payment_details":
		if !member.Transactions.Payment {
			return restricted, nil
		}
		if !member.Transactions.Enabled() {
			return transactionHelp(ctx, member), nil
		}
		return "💳 *Who paid and how much?*\n\nPlease put the full name and one whole amount in the same message. Try “Record 4000 from Ada Okafor in cash today.” I’ll show the allocation for review.", nil
	case "invalid":
		return invalidInput, nil
	case "campaign_proof_help":
		if !member.Transactions.Proof || !member.CanViewCampaigns {
			return restricted, nil
		}
		return campaignProofHint, nil
	case "scan_help":
		if !member.Transactions.Proof {
			return restricted, nil
		}
		return scanHelp, nil
	case "read":
		if err := p.readReceipt(ctx, member, msg, &in); err != nil {
			return "", err
		}
	case "bad_file":
		return fileHint, nil
	case "transactions":
		return transactionHelp(ctx, member), nil
	case "pending", "pending_proofs", "pending_expenses", "campaign_review":
		return pendingReviews(ctx, member, in.Kind)
	}
	// Download outside row locks. Recheck the exact draft after reacquiring the link.
	file, err := p.uploadProof(ctx, member, msg, in)
	if err != nil {
		return "", err
	}
	if file != nil {
		defer file.cleanup(ctx)
	}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		row, err := model.Query[models.WhatsAppMessage]().WhereEq("wa_message_id", msg.ID).LockForUpdate().First(ctx)
		if err != nil || row.PendingReply == nil {
			return err
		}
		saved, err := crypt.Decrypt[pendingReply](ctx, *row.PendingReply)
		if err != nil {
			return err
		}
		if saved.Notice != "" {
			*p = saved
			return nil
		}
		if _, err = model.Query[models.User]().WhereEq("id", p.UserID).LockForUpdate().First(ctx); err != nil {
			return err
		}
		link, err := model.Query[models.WhatsAppAssistantLink]().WhereEq("id", p.LinkID).WhereEq("family_id", p.FamilyID).
			WhereNotNull("linked_at").LockForUpdate().First(ctx)
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if msg.SentAt.Unix() < link.UpdatedAt.Unix() || !msg.SentAt.After(date.Now(ctx).Add(-24*time.Hour)) {
			return nil
		}
		if in.Kind == "confirm" {
			if err := lockTransaction(ctx, &link, member, in, msg.SentAt); err != nil {
				return err
			}
		}
		fresh, err := p.currentMember(ctx, msg.From)
		if err != nil || fresh == nil || !member.SameAccess(fresh) {
			return err
		}
		guard := scope(fresh)
		body, err := handleTransaction(ctx, &link, fresh, in, msg, file, &guard)
		if err != nil {
			return err
		}
		// A failed outbound send retries only this encrypted response, never the financial operation.
		p.Notice, p.Question, p.VoiceDraft, p.Guard = body, nil, nil, &guard
		return p.save(ctx, msg.ID)
	})
	if err != nil {
		return "", err
	}
	return p.Notice, nil
}

func lockTransaction(ctx context.Context, link *models.WhatsAppAssistantLink, m *agents.WhatsAppMember, in transactionInput, sent time.Time) error {
	d, err := draftFor(ctx, link, m)
	if err != nil || !d.confirmed(in, sent) {
		return err
	}
	// Match the proof service's lock order before taking the family-wide ledger lock.
	if d.Input.Kind == "approve_proof" || d.Input.Kind == "reject_proof" {
		_, err = model.Query[models.PaymentProof]().WhereEq("family_id", m.FamilyID).WhereEq("id", d.Input.Record).LockForUpdate().First(ctx)
		if err != nil && !db.IsNotFound(err) {
			return err
		}
	}
	if _, err = model.Query[models.Family]().WhereEq("id", m.FamilyID).LockForUpdate().First(ctx); err != nil {
		return err
	}
	actor, err := model.Query[models.FamilyMembership]().WhereEq("id", m.ID).LockForUpdate().First(ctx)
	if err != nil {
		return err
	}
	if actor.FamilyRoleID != nil {
		_, err = model.Query[models.FamilyRole]().WhereEq("family_id", m.FamilyID).WhereEq("id", *actor.FamilyRoleID).LockForUpdate().First(ctx)
	}
	return err
}

func handleTransaction(ctx context.Context, link *models.WhatsAppAssistantLink, m *agents.WhatsAppMember, in transactionInput, msg whatsapp.Inbound, file *proofFile, g *transactionGuard) (string, error) {
	sent := msg.SentAt
	current, err := draftFor(ctx, link, m)
	if err != nil {
		return "", err
	}
	if in.Kind == "confirm" {
		if !current.confirmed(in, sent) {
			if current == nil {
				return noDraft, clearDraft(ctx, link.ID)
			}
			return noDraft, nil
		}
		if err := clearDraft(ctx, link.ID); err != nil {
			return "", err
		}
		// Keep failures isolated from the consumed confirmation and its response.
		var body string
		err := db.Transaction(ctx, func(ctx context.Context) error {
			check, err := prepare(ctx, m, current.Input)
			if err != nil {
				return err
			}
			if !check.same(current.Review) || !current.Expires.After(date.Now(ctx).UTC()) {
				if current.Input.Kind == "remind" {
					return refusal(remindersChanged)
				}
				return refusal(changed)
			}
			key, err := uuid.Parse(current.ID)
			if err != nil {
				return err
			}
			body, err = current.apply(audit.WithRequestID(ctx, key), m, file, key, g)
			return err
		})
		if err != nil {
			return actionFailure(err)
		}
		if current.Input.ObligationID > 0 && file != nil {
			g.CampaignProofID = file.row.ID
		}
		return body, nil
	}
	if in.Kind == "read" {
		if !current.mayRead(in, sent) || in.Media.ID != current.Input.Media.ID {
			return noScan, nil
		}
		if err := clearDraft(ctx, link.ID); err != nil {
			return "", err
		}
		if !in.Scanned {
			if current.Input.ObligationID != 0 {
				return "📎 *Receipt not read*\n\n" + campaignProofHint, nil
			}
			return unreadableReceipt, nil
		}
		in.Kind, in.Code, in.ObligationID = "proof", "", current.Input.ObligationID
	}
	if in.Kind == "attachment" {
		if current == nil || current.Input.Kind != "proof" || current.Input.Media.ID != "" || sent.Unix() < current.Created.Unix() {
			return fileHint, nil
		}
		media := in.Media
		in = current.Input
		in.Media = media
	}
	if current != nil && sent.Unix() < current.Created.Unix() {
		return noDraft, nil
	}
	r, err := prepare(ctx, m, in)
	if err != nil {
		return actionFailure(err)
	}
	if in.Kind == "invite" {
		if err := in.Invitation.allowance(ctx, m, 2); err != nil {
			return actionFailure(err)
		}
	}
	if in.Kind == "remind" {
		// Budget for both the preview and the officer's confirmation reply.
		if err := checkReminderQuota(ctx, m.Family, len(r.Reminders)+2); err != nil {
			return actionFailure(err)
		}
	}
	now := date.Now(ctx).UTC()
	d := draft{ID: uuid.New().String(), LinkID: link.ID, FamilyID: m.FamilyID, MembershipID: m.ID, Scope: *g, Input: in,
		Created: now, Expires: now.Add(draftTTL), Review: r}
	body := r.Body
	if in.Kind == "scan" {
		d.Code = "SC-" + strings.ToUpper(rand.Text()[:8])
		body += fmt.Sprintf("\n\nType *READ %s* within 10 minutes to allow this scan or *CANCEL*.", d.Code)
	} else if in.Kind == "proof" && in.Media.ID == "" {
		body += "\n\n📎 Send the receipt as a JPG, PNG or PDF (up to 10 MB) within 10 minutes. You’ll review it before submission. Send *CANCEL* to discard."
	} else {
		d.Code = "TX-" + strings.ToUpper(rand.Text()[:8])
		if in.Kind == "invite" && len(in.Invitation.Contacts) > 1 {
			prompt := fmt.Sprintf("\n\nType *CONFIRM %s* within 10 minutes to queue all %d invitations, or *CANCEL*.\n_No invitations sent yet._", d.Code, len(in.Invitation.Contacts))
			// Only the reply includes the card labels. Keep the draft and authorization bound to destinations.
			if len(msg.Contacts) > 1 {
				space := maxPreviewLength - utf8.RuneCountInString(body+prompt)
				body = in.Invitation.batchReview(msg.Contacts, min(48, space/len(msg.Contacts)-len("**\n   ")))
			}
			body += prompt
		} else if in.Kind == "invite" {
			body += fmt.Sprintf("\n\nType *CONFIRM %s* within 10 minutes to send this invitation, or *CANCEL*.\n_No invitation sent yet._", d.Code)
		} else if in.Kind == "remind" {
			body += fmt.Sprintf("\n\nType *CONFIRM %s* within 10 minutes to queue these WhatsApp messages or *CANCEL*.\n_No reminders sent yet._", d.Code)
		} else {
			body += fmt.Sprintf("\n\nReply *CONFIRM %s* within 10 minutes or *CANCEL*.\n_Nothing has been submitted yet._", d.Code)
		}
	}
	if utf8.RuneCountInString(body) > maxPreviewLength {
		return "Open FamilyFund to review this item in full. No draft was created.", nil
	}
	sealed, err := crypt.Encrypt(ctx, d)
	if err != nil {
		return "", err
	}
	_, err = db.Table("whatsapp_assistant_links").WhereEq("id", link.ID).
		Update(ctx, db.Values{"pending_transaction": sealed, "transaction_expires_at": d.Expires})
	g.Preview = d.ID
	g.AwaitingConfirmation = strings.HasPrefix(d.Code, "TX-")
	return body, err
}

func actionFailure(err error) (string, error) {
	if reason, ok := errors.AsType[refusal](err); ok {
		return string(reason), nil
	}
	if errors.Is(err, reconciliation.ErrClosedFinancialPeriod) {
		return "🔒 *Closed period*\n\nThis date is in a closed financial period. No changes were made.", nil
	}
	if errors.Is(err, finance.ErrBranchForbidden) || errors.Is(err, expenses.ErrForbidden) {
		return restricted, nil
	}
	return "", err
}
