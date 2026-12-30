package mails

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode"

	"go.laravel.com/mail"
	"go.laravel.com/urls"

	"app/plans"
)

type TrialWelcome struct {
	FamilyName, TrialEnd                        string
	Logo, Setup, Settings, Invitations, Profile string
	Members                                     int64
	AIRequests, WhatsAppMessages                int
}

func NewTrialWelcome(ctx context.Context, name, slug string, ends time.Time) (TrialWelcome, error) {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return ' '
		}
		return r
	}, name)
	m := TrialWelcome{
		FamilyName: strings.Join(strings.Fields(name), " "), TrialEnd: ends.UTC().Format("2 January 2006"),
		Logo:    urls.To(ctx, "/apple-touch-icon.png"),
		Members: plans.FamilyMemberLimit, AIRequests: *plans.MonthlyAIRequestLimit(plans.Family), WhatsAppMessages: *plans.MonthlyWhatsAppMessageLimit(plans.Family),
	}
	var err error
	if m.Setup, err = urls.Route(ctx, "family.onboarding", "current_family", slug); err != nil {
		return TrialWelcome{}, err
	}
	if m.Settings, err = urls.Route(ctx, "family.settings", "current_family", slug); err != nil {
		return TrialWelcome{}, err
	}
	if m.Invitations, err = urls.Route(ctx, "family.invitations", "current_family", slug); err != nil {
		return TrialWelcome{}, err
	}
	if m.Profile, err = urls.Route(ctx, "profile.edit"); err != nil {
		return TrialWelcome{}, err
	}
	for _, link := range []string{m.Logo, m.Setup, m.Settings, m.Invitations, m.Profile} {
		u, err := url.Parse(link)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
			return TrialWelcome{}, errors.New("trial welcome requires an absolute application URL")
		}
	}
	return m, nil
}

func (m TrialWelcome) Build(context.Context) mail.Message {
	return mail.Message{
		Subject: "Your six-month Family plan upgrade is active",
		View:    "mails.trial-welcome", TextView: "mails.trial-welcome", Data: m,
	}
}
