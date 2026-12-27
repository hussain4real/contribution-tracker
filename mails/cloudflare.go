package mails

import (
	"context"
	"errors"
	"net/url"
	"slices"

	"go.laravel.com/httpclient"
	"go.laravel.com/mail"
)

type Cloudflare struct {
	AccountID string
	Token     string
}

func (c Cloudflare) Send(ctx context.Context, email *mail.Email) error {
	if c.AccountID == "" || c.Token == "" {
		return errors.New("Cloudflare email credentials are missing")
	}
	raw, err := email.MIME(ctx)
	if err != nil {
		return err
	}
	var recipients []string
	for _, list := range [][]mail.Address{email.To, email.CC, email.BCC} {
		for _, address := range list {
			if !slices.Contains(recipients, address.Email) {
				recipients = append(recipients, address.Email)
			}
		}
	}

	response, err := httpclient.Token(c.Token).JSON(map[string]any{
		"from":         email.From.Email,
		"recipients":   recipients,
		"mime_message": string(raw),
	}).EnsureSuccessful().Post(ctx, "https://api.cloudflare.com/client/v4/accounts/"+url.PathEscape(c.AccountID)+"/email/sending/send_raw")
	if err != nil {
		return err
	}
	outcome, err := response.JSON[struct {
		Success bool `json:"success"`
		Result  struct {
			Delivered []string `json:"delivered"`
			Queued    []string `json:"queued"`
		} `json:"result"`
	}]()
	if err != nil {
		return err
	}
	if !outcome.Success || len(outcome.Result.Delivered)+len(outcome.Result.Queued) == 0 {
		return errors.New("Cloudflare did not accept the email for delivery")
	}
	return nil
}
