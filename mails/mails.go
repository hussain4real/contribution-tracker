package mails

import (
	"context"
	"fmt"

	"go.laravel.com/mail"

	"app/models"
)

type FamilyInvitationMail struct {
	Invitation models.FamilyInvitation
	FamilyName string
	RoleLabel  string
	ExpiresAt  string
	AcceptURL  string
}

func (m FamilyInvitationMail) Build(ctx context.Context) mail.Message {
	familyName := m.FamilyName
	if familyName == "" && m.Invitation.Family != nil {
		familyName = m.Invitation.Family.Name
	}
	if familyName == "" {
		familyName = "your family"
	}
	m.FamilyName = familyName
	if m.RoleLabel == "" {
		m.RoleLabel = m.Invitation.Role.Label()
	}
	if m.ExpiresAt == "" {
		m.ExpiresAt = m.Invitation.ExpiresAt.Format("Jan 2, 2006")
	}

	return mail.Message{
		Subject: fmt.Sprintf("You've been invited to join %s", familyName),
		View:    "mails.family-invitation",
		Data:    m,
	}
}

type NgoOnboardingCredentialsMail struct {
	User              models.User
	Family            models.Family
	RoleLabel         string
	TemporaryPassword string
	LoginURL          string
}

func (m NgoOnboardingCredentialsMail) Build(ctx context.Context) mail.Message {
	if m.RoleLabel == "" {
		m.RoleLabel = m.User.Role.Label()
	}

	return mail.Message{
		Subject: fmt.Sprintf("Your %s login details", m.Family.Name),
		View:    "mails.ngo-onboarding-credentials",
		Data:    m,
	}
}

type PaymentReceiptMail struct {
	Batch        models.PaymentBatch
	FamilyName   string
	Amount       string
	PaidAt       string
	MethodLabel  string
	ArtifactDisk string
	ArtifactPath string
	ArtifactName string
	ArtifactMime string
	ReceiptURL   string
}

func (m PaymentReceiptMail) Build(ctx context.Context) mail.Message {
	familyName := m.FamilyName
	if familyName == "" && m.Batch.Family != nil {
		familyName = m.Batch.Family.Name
	}
	m.FamilyName = familyName
	if m.PaidAt == "" {
		m.PaidAt = m.Batch.PaidAt.String()
	}
	if m.MethodLabel == "" {
		m.MethodLabel = m.Batch.Method.Label()
	}

	var attachments []mail.Attachment
	if m.ArtifactDisk != "" && m.ArtifactPath != "" {
		att := mail.AttachDisk(m.ArtifactDisk, m.ArtifactPath)
		if m.ArtifactName != "" {
			att = att.As(m.ArtifactName)
		}
		if m.ArtifactMime != "" {
			att = att.WithMime(m.ArtifactMime)
		}
		attachments = append(attachments, att)
	}

	return mail.Message{
		Subject:     fmt.Sprintf("Payment receipt #%d — %s", m.Batch.ReceiptNumber, familyName),
		View:        "mails.payment-receipt",
		Data:        m,
		Attachments: attachments,
	}
}

type ScheduledReportMail struct {
	Artifact    models.ReportArtifact
	ReportLabel string
	FamilyName  string
	DownloadURL string
}

func (m ScheduledReportMail) Build(ctx context.Context) mail.Message {
	if m.ReportLabel == "" {
		m.ReportLabel = m.Artifact.Type.Label()
	}
	var attachments []mail.Attachment
	if m.Artifact.Disk != "" && m.Artifact.Path != "" {
		att := mail.AttachDisk(m.Artifact.Disk, m.Artifact.Path).
			As(m.Artifact.Filename).
			WithMime(m.Artifact.MimeType)
		attachments = append(attachments, att)
	}

	return mail.Message{
		Subject:     fmt.Sprintf("%s — %s", m.ReportLabel, m.FamilyName),
		View:        "mails.scheduled-report",
		Data:        m,
		Attachments: attachments,
	}
}

type TwoFactorRecoveryCodesMail struct {
	User          models.User
	RecoveryCodes []string
}

func (m TwoFactorRecoveryCodesMail) Build(ctx context.Context) mail.Message {
	return mail.Message{
		Subject: "Your Two-Factor Recovery Codes",
		View:    "mails.two-factor-recovery-codes",
		Data:    m,
	}
}

type ContributionReminderMail struct {
	UserName         string
	FamilyName       string
	PeriodLabel      string
	DueDate          string
	ExpectedAmount   string
	AmountPaid       string
	PeriodBalance    string
	PreviousBalance  string
	RemainingBalance string
	ContributionsURL string
	IsFollowUp       bool
}

func (m ContributionReminderMail) Build(ctx context.Context) mail.Message {
	subject := fmt.Sprintf("Payment Reminder: %s Contribution (%s)", m.PeriodLabel, m.FamilyName)
	if m.IsFollowUp {
		subject = fmt.Sprintf("Payment Follow-up: %s Contribution (%s)", m.PeriodLabel, m.FamilyName)
	}

	return mail.Message{
		Subject: subject,
		View:    "mails.contribution-reminder",
		Data:    m,
	}
}
