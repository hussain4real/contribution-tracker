package assistant

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/urls"

	"app/agents"
	"app/audit"
	"app/enums"
	"app/finance"
	"app/models"
	"app/policies"
	"app/services"
	"app/whatsapp"
)

type proofFile struct {
	draftID string
	row     models.PaymentProof
}

const campaignProofHint = "🎯 *Submit a campaign transfer*\n\nSend *CAMPAIGNS* for item numbers. Attach your JPG, PNG or PDF with *PROOF CAMPAIGN #42 4000* using your item number and amount. Add the transfer date as YYYY-MM-DD if needed. For a photo, use *SCAN CAMPAIGN #42*. Track submissions with *CAMPAIGN PROOFS*."

func proofPreview(ctx context.Context, m *agents.WhatsAppMember, in transactionInput, day date.Date) (review, error) {
	r := review{}
	title, target := "Your contribution proof", ""
	if in.ObligationID != 0 {
		if !m.CanViewCampaigns {
			return review{}, refusal(restricted)
		}
		item, err := m.CampaignPayer.Installment(ctx, in.ObligationID)
		if err != nil {
			return review{}, err
		}
		if item == nil || item.RemainingAmount <= 0 {
			return review{}, refusal(campaignUnavailable)
		}
		if in.Amount > item.RemainingAmount {
			return review{}, refusal(fmt.Sprintf("📎 *Check the amount*\n\nThe remaining balance for item #%d is %s. Ask a family officer about a larger transfer.", item.ID, m.Money(item.RemainingAmount)))
		}
		title = "Your campaign proof"
		target = fmt.Sprintf("%s\nRemaining · %s\n\n", installmentLabel(item.CampaignName, item.ID, item.InstallmentNumber, item.SubjectType == "household"), m.Money(item.RemainingAmount))
		r.Target = item.ID
		r.Version = fmt.Sprintf("%d/%d/%d/%d/%d", item.CampaignID, item.HouseholdID, item.ExpectedAmount, item.PaidAmount, item.WaivedAmount)
	}
	if in.Kind == "scan" {
		r.Body = target + scanConsent
		return r, nil
	}
	body := fmt.Sprintf("📎 *%s*\n\n%s%s · *%s*\nPaid · %s · %s",
		title, target, agents.WhatsAppLabel(m.DisplayName()), m.Money(in.Amount), day.Format("2 Jan 2006"), in.Method.Label())
	if in.Scanned {
		caption := "PROOF"
		if in.ObligationID > 0 {
			caption = fmt.Sprintf("PROOF CAMPAIGN #%d", in.ObligationID)
		}
		body += "\n\n🔎 Check the scanned amount and date against your receipt. If either is wrong, send *CANCEL* and attach it again with *" + caption + "* and the correct details."
	}
	if in.Media.ID != "" {
		body += "\n\nShare the attached receipt with your family’s reviewing officers? This submits a proof for review and does not record a payment."
	}
	r.Body = body
	return r, nil
}

// Recheck before reading media or resending a preview. Confirmation also rechecks under the family lock.
func (d *draft) campaignUnchanged(ctx context.Context, m *agents.WhatsAppMember) (bool, error) {
	if d.Input.ObligationID == 0 {
		return true, nil
	}
	check, err := prepare(ctx, m, d.Input)
	if _, refused := errors.AsType[refusal](err); refused {
		return false, nil
	}
	return err == nil && check.same(d.Review), err
}

func (p pendingReply) uploadProof(ctx context.Context, m *agents.WhatsAppMember, msg whatsapp.Inbound, in transactionInput) (*proofFile, error) {
	if in.Kind != "confirm" || in.Code == "" || !m.Transactions.Proof {
		return nil, nil
	}
	link, err := model.Query[models.WhatsAppAssistantLink]().WhereEq("id", p.LinkID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	d, err := draftFor(ctx, &link, m)
	if err != nil || !d.confirmed(in, msg.SentAt) || d.Input.Kind != "proof" || !d.Input.Media.Valid() {
		return nil, err
	}
	ok, err := auth.Allows(ctx, m.User, policies.CreatePaymentProof())
	if err != nil || !ok {
		return nil, err
	}
	if ok, err := d.campaignUnchanged(ctx, m); err != nil || !ok {
		return nil, err
	}
	data, err := services.From(ctx).WhatsApp.Download(ctx, d.Input.Media, 10<<20)
	if err != nil {
		return nil, nil
	}
	ext := map[string]string{"application/pdf": "pdf", "image/png": "png", "image/jpeg": "jpg"}[d.Input.Media.MimeType]
	f := &proofFile{draftID: d.ID, row: models.PaymentProof{
		FamilyID: m.FamilyID, FamilyMembershipID: m.ID, SubmittedBy: m.UserID, TargetType: "contribution",
		Amount: d.Input.Amount, Method: d.Input.Method, Disk: "local", Path: fmt.Sprintf("payment-proofs/%d/%s.%s", m.FamilyID, uuid.New(), ext),
		Filename: "receipt." + ext, MimeType: d.Input.Media.MimeType, Size: int64(len(data)), SHA256: fmt.Sprintf("%x", sha256.Sum256(data)),
		IdempotencyKey: d.ID, Ready: true, Status: enums.PaymentProofStatusPending,
	}}
	if d.Input.ObligationID > 0 {
		f.row.TargetType, f.row.CampaignObligationID = "campaign_obligation", &d.Input.ObligationID
	}
	f.row.PaidAt, err = date.Parse(d.Input.Day)
	if err != nil {
		return nil, err
	}
	if err := storage.Use(f.row.Disk).Put(ctx, f.row.Path, data); err != nil {
		return nil, nil
	}
	return f, nil
}

// A cancelled, superseded or rolled-back submission must not leave a private file behind.
func (f *proofFile) cleanup(ctx context.Context) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	used, err := model.Query[models.PaymentProof]().WhereEq("family_id", f.row.FamilyID).WhereEq("path", f.row.Path).Exists(ctx)
	if err != nil || (!used && storage.Use(f.row.Disk).Delete(ctx, f.row.Path) != nil) {
		slog.WarnContext(ctx, "Could not verify cleanup of a WhatsApp proof upload")
	}
}

func (d *draft) submitProof(ctx context.Context, m *agents.WhatsAppMember, file *proofFile) (string, error) {
	if file == nil || file.draftID != d.ID {
		if d.Input.ObligationID > 0 {
			return "", refusal("⚠️ *Receipt not submitted*\n\nI couldn’t verify or save the file.\n\n" + campaignProofHint)
		}
		return "", refusal("⚠️ *Receipt not submitted*\n\nI couldn’t verify or save the file. Please send it again with a *PROOF* caption or upload it in FamilyFund.")
	}
	row := &file.row
	duplicate, err := model.Query[models.PaymentProof]().WhereEq("family_id", m.FamilyID).WhereEq("sha256", row.SHA256).
		WhereIn("status", []string{"pending", "approved"}).Exists(ctx)
	if err != nil {
		return "", err
	}
	if duplicate {
		return "", refusal("📎 *Proof already submitted*\n\nSend *PROOFS* or check Payment Proofs in FamilyFund before trying again. No new proof was created.")
	}
	if err := model.Create(ctx, row); err != nil {
		return "", err
	}
	if _, err := audit.Record(ctx, audit.Entry{FamilyID: &m.FamilyID, ActorID: &m.UserID, Action: "payment_proof.submitted",
		AuditableType: models.PaymentProofMorphType, AuditableID: row.ID, Metadata: map[string]any{"channel": "whatsapp"}}); err != nil {
		return "", err
	}
	link, err := urls.Route(ctx, "payment-proofs.index", m.Family.Slug)
	if err != nil {
		return "", err
	}
	balance := "contribution"
	if row.CampaignObligationID != nil {
		balance = "campaign"
	}
	return fmt.Sprintf("📎 *Proof #%d submitted* · %s\n\nAwaiting officer review. Your %s balance hasn’t changed.\n\nSend *PROOF #%d* to check the status.\n\n🔗 *Check status*\n%s", row.ID, m.Money(row.Amount), balance, row.ID, link), nil
}

func openProofs(m *agents.WhatsAppMember) *model.Builder[models.PaymentProof] {
	q := model.Query[models.PaymentProof]().WhereEq("family_id", m.FamilyID).WhereEq("target_type", "contribution").
		WhereNull("campaign_obligation_id").WhereEq("ready", true).WhereEq("status", enums.PaymentProofStatusPending).
		Where("submitted_by", "!=", m.UserID).
		WhereRaw("EXISTS (SELECT 1 FROM family_members fm JOIN users u ON u.id = fm.user_id WHERE fm.id = payment_proofs.family_membership_id AND fm.user_id = payment_proofs.submitted_by AND fm.family_id = payment_proofs.family_id AND fm.archived_at IS NULL AND u.archived_at IS NULL)")
	if ids := m.BranchIDs(); ids != nil {
		q = q.WhereIn("family_membership_id", db.Table("family_members").Select("id").WhereEq("family_id", m.FamilyID).WhereIn("primary_branch_id", ids))
	}
	return q
}

func proofReview(ctx context.Context, m *agents.WhatsAppMember, in transactionInput) (review, error) {
	proof, err := openProofs(m).WhereEq("id", in.Record).First(ctx)
	if db.IsNotFound(err) {
		return review{}, refusal("That proof isn’t available for independent review. Send *PENDING* to check open items.")
	}
	if err != nil {
		return review{}, err
	}
	ok, err := auth.Allows(ctx, m.User, policies.ReviewPaymentProof(&proof))
	if err != nil {
		return review{}, err
	}
	if !ok {
		return review{}, refusal(restricted)
	}
	link, err := urls.Route(ctx, "payment-proofs.download", "current_family", m.Family.Slug, "payment_proof", proof.ID)
	if err != nil {
		return review{}, err
	}
	if in.Kind == "review_proof" {
		if err := model.Load(ctx, &proof, "membership.user"); err != nil {
			return review{}, err
		}
		if proof.Membership == nil {
			return review{}, refusal(restricted)
		}
		return review{Body: fmt.Sprintf("📎 *Payment proof #%d*\n\n%s · *%s*\nPaid · %s · %s\n\n🔗 *Sign in to check the receipt*\n%s\n\nNo payment has been recorded. After checking, type “Approve it” or “Decline it because …” to see a preview.",
			proof.ID, agents.WhatsAppLabel(proof.Membership.DisplayName()), m.Money(proof.Amount), proof.PaidAt.Format("2 Jan 2006"), proof.Method.Label(), link)}, nil
	}
	var r review
	if in.Kind == "approve_proof" {
		r, err = paymentPreview(ctx, m, proof.FamilyMembershipID, proof.Amount, proof.PaidAt, proof.Method)
		if err != nil {
			return review{}, err
		}
		r.Body = fmt.Sprintf("📎 *Approve proof #%d?*\n", proof.ID) + strings.TrimPrefix(r.Body, "💳 *Record contribution payment?*\n")
	} else {
		target, err := paymentMember(ctx, m, proof.FamilyMembershipID)
		if err != nil {
			return review{}, err
		}
		r.Target = target.ID
		r.Body = fmt.Sprintf("📎 *Reject proof #%d?*\n\n%s · %s · %s\nReason · %s", proof.ID,
			agents.WhatsAppLabel(target.DisplayName()), m.Money(proof.Amount), proof.PaidAt.Format("2 Jan 2006"), agents.WhatsAppLabel(in.Detail))
	}
	r.Version = fmt.Sprintf("%s/%d/%d", proof.SHA256, proof.SubmittedBy, proof.UpdatedAt.UnixNano())
	r.Body += "\n\n🔗 *Sign in and check the receipt before confirming*\n" + link
	return r, nil
}

func (d *draft) decideProof(ctx context.Context, m *agents.WhatsAppMember) (string, error) {
	proof, err := openProofs(m).WhereEq("id", d.Input.Record).First(ctx)
	if err != nil {
		return "", err
	}
	if d.Input.Kind == "reject_proof" {
		_, err = finance.RejectPaymentProof(ctx, &proof, m.User, d.Input.Detail)
		return fmt.Sprintf("✅ *Proof #%d rejected* · No payment recorded.", proof.ID), err
	}
	batch, err := finance.ApproveReviewedProof(ctx, &proof, m.User, d.Review.Allocations)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("✅ *Proof #%d approved* · Receipt #%d\n\n%s · %s", proof.ID, batch.ReceiptNumber, agents.WhatsAppLabel(batch.MemberName), m.Money(batch.TotalAmount)), nil
}
