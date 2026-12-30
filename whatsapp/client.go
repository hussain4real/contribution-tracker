package whatsapp

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"

	"app/models"
)

const (
	DefaultBaseURL            = "https://graph.facebook.com"
	DefaultAPIVersion         = "v25.0"
	DefaultRateLimitPerMinute = 60
)

var nonDigitPattern = regexp.MustCompile(`\D+`)

type TemplateConfig struct {
	Name     string
	Language string
}

type Config struct {
	BaseURL            string
	APIVersion         string
	PhoneNumberID      string
	DisplayPhone       string
	BusinessAccountID  string
	AccessToken        string
	WebhookVerifyToken string
	AppSecret          string
	RateLimitPerMinute int
	PaymentReceipt     TemplateConfig
	Invitation         TemplateConfig
	Onboarding         TemplateConfig
}

func ConfigFromEnv() Config {
	baseURL := strings.TrimSpace(os.Getenv("WHATSAPP_BASE_URL"))
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	apiVersion := strings.TrimSpace(os.Getenv("WHATSAPP_API_VERSION"))
	if apiVersion == "" {
		apiVersion = DefaultAPIVersion
	}
	rateLimit := DefaultRateLimitPerMinute
	if raw := strings.TrimSpace(os.Getenv("WHATSAPP_RATE_LIMIT_PER_MINUTE")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			rateLimit = n
		}
	}

	return Config{
		BaseURL:            strings.TrimRight(baseURL, "/"),
		APIVersion:         apiVersion,
		PhoneNumberID:      os.Getenv("WHATSAPP_PHONE_NUMBER_ID"),
		DisplayPhone:       os.Getenv("WHATSAPP_DISPLAY_PHONE"),
		BusinessAccountID:  os.Getenv("WHATSAPP_BUSINESS_ACCOUNT_ID"),
		AccessToken:        os.Getenv("WHATSAPP_ACCESS_TOKEN"),
		WebhookVerifyToken: os.Getenv("WHATSAPP_WEBHOOK_VERIFY_TOKEN"),
		AppSecret:          os.Getenv("WHATSAPP_APP_SECRET"),
		RateLimitPerMinute: rateLimit,
		PaymentReceipt: TemplateConfig{
			Name:     envOr("WHATSAPP_PAYMENT_RECEIPT_TEMPLATE_NAME", "payment_receipt"),
			Language: envOr("WHATSAPP_PAYMENT_RECEIPT_TEMPLATE_LANGUAGE", "en"),
		},
		Invitation: TemplateConfig{
			Name:     strings.TrimSpace(os.Getenv("WHATSAPP_INVITATION_TEMPLATE_NAME")),
			Language: envOr("WHATSAPP_INVITATION_TEMPLATE_LANGUAGE", "en"),
		},
		Onboarding: TemplateConfig{
			Name:     strings.TrimSpace(os.Getenv("WHATSAPP_ONBOARDING_TEMPLATE_NAME")),
			Language: envOr("WHATSAPP_ONBOARDING_TEMPLATE_LANGUAGE", "en"),
		},
	}
}

type SendResult struct {
	Success     bool
	WAMessageID string
	Error       string
	ErrorCode   string
}

type Client struct {
	cfg Config
}

func NewClient(cfg ...Config) *Client {
	c := ConfigFromEnv()
	if len(cfg) > 0 {
		c = cfg[0]
		if c.BaseURL == "" {
			c.BaseURL = DefaultBaseURL
		}
		c.BaseURL = strings.TrimRight(c.BaseURL, "/")
		if c.APIVersion == "" {
			c.APIVersion = DefaultAPIVersion
		}
		if c.RateLimitPerMinute <= 0 {
			c.RateLimitPerMinute = DefaultRateLimitPerMinute
		}
	}

	return &Client{cfg: c}
}

func (c *Client) Config() Config {
	return c.cfg
}

func NormalisePhone(phone string) string {
	return nonDigitPattern.ReplaceAllString(phone, "")
}

func VerifyWebhookSignature(payload []byte, header, appSecret string) bool {
	if appSecret == "" || header == "" {
		return false
	}
	sig, ok := strings.CutPrefix(strings.TrimSpace(header), "sha256=")
	if !ok || sig == "" {
		return false
	}

	mac := hmac.New(sha256.New, []byte(appSecret))
	mac.Write(payload)
	computed := hex.EncodeToString(mac.Sum(nil))

	return hmac.Equal([]byte(computed), []byte(strings.ToLower(sig)))
}

func (c *Client) VerifySignature(payload []byte, header string) bool {
	return VerifyWebhookSignature(payload, header, c.cfg.AppSecret)
}

func (c *Client) Send(ctx context.Context, to string, message Message, familyID, userID *int64) SendResult {
	if message.FamilyID == nil && familyID != nil {
		message.FamilyID = familyID
	}
	if message.UserID == nil && userID != nil {
		message.UserID = userID
	}

	result, row := c.PostMessage(ctx, to, message)
	if err := model.Create(ctx, row); err != nil {
		slog.WarnContext(ctx, "Failed to record outbound WhatsApp message", "error", err)
	}
	return result
}

// PostMessage returns an unsaved delivery record when a caller needs to settle a reservation.
// Use Send for messages without a reservation.
func (c *Client) PostMessage(ctx context.Context, to string, message Message) (SendResult, *models.WhatsAppMessage) {
	payload := message.ToPayload(to)
	res := c.post(ctx, "messages", payload, message.private)

	var waMessageID string
	if res.Success {
		if msgs, ok := res.Data["messages"].([]any); ok && len(msgs) > 0 {
			if first, ok := msgs[0].(map[string]any); ok {
				if id, ok := first["id"].(string); ok {
					waMessageID = id
				}
			}
		}
	}

	return SendResult{
		Success:     res.Success,
		WAMessageID: waMessageID,
		Error:       res.Error,
		ErrorCode:   res.ErrorCode,
	}, c.outboundMessage(ctx, to, message, payload, waMessageID, res)
}

// RecordReserved replaces a pending send with its usage under the same family lock as quota checks.
func RecordReserved(ctx context.Context, row *models.WhatsAppMessage, settle func(context.Context) error) error {
	if row == nil || row.FamilyID == nil {
		return fmt.Errorf("reserved WhatsApp delivery requires a family")
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := model.Query[models.Family]().WhereEq("id", *row.FamilyID).LockForUpdate().First(ctx); err != nil {
			return err
		}
		if err := model.Create(ctx, row); err != nil {
			return err
		}
		return settle(ctx)
	})
}

func (c *Client) SendTemplate(ctx context.Context, to, templateName string, bodyParams []string, languageCode string, familyID, userID *int64) SendResult {
	return c.Send(ctx, to, NewTemplateMessage(templateName, languageCode, bodyParams...), familyID, userID)
}

func (c *Client) SendText(ctx context.Context, to, body string) SendResult {
	return c.Send(ctx, to, NewTextMessage(body), nil, nil)
}

// Retain only delivery and quota metadata for private replies and verification codes.
func (c *Client) SendPrivateText(ctx context.Context, to, body string, familyID *int64) SendResult {
	message := NewTextMessage(body)
	message.private = true
	return c.Send(ctx, to, message, familyID, nil)
}

// PostInvitation returns the private delivery record for the caller to save with its quota reservation.
func (c *Client) PostInvitation(ctx context.Context, familyID int64, to, familyName, roleLabel, acceptURL string) *models.WhatsAppMessage {
	if c.cfg.Invitation.Name == "" {
		slog.WarnContext(ctx, "WhatsApp invitation template is not configured")
		return nil
	}

	message := NewTemplateMessage(c.cfg.Invitation.Name, c.cfg.Invitation.Language, familyName, roleLabel, acceptURL)
	// Invitation URLs are private. Count the send without copying the token into the family inbox.
	message.private = true
	message.FamilyID = &familyID
	_, row := c.PostMessage(ctx, NormalisePhone(to), message)
	return row
}

func (c *Client) SendOnboardingNotice(ctx context.Context, to, name, familyName, roleLabel, email, loginURL string) SendResult {
	if c.cfg.Onboarding.Name == "" {
		slog.WarnContext(ctx, "WhatsApp onboarding notice template is not configured")
		return SendResult{Error: "WhatsApp onboarding notice template is not configured."}
	}

	return c.SendTemplate(ctx, NormalisePhone(to), c.cfg.Onboarding.Name, []string{name, familyName, roleLabel, email, loginURL}, c.cfg.Onboarding.Language, nil, nil)
}

type apiResponse struct {
	Success   bool
	Data      map[string]any
	Error     string
	ErrorCode string
}

func (c *Client) post(ctx context.Context, endpoint string, payload map[string]any, private bool) apiResponse {
	targetURL := fmt.Sprintf("%s/%s/%s/%s", c.cfg.BaseURL, c.cfg.APIVersion, c.cfg.PhoneNumberID, endpoint)
	resp, err := httpclient.Token(c.cfg.AccessToken).
		CheckRedirect(refuseRedirect).
		AcceptJSON().
		JSON(payload).
		Timeout(15*time.Second).
		Post(ctx, targetURL)
	if err != nil {
		if private {
			slog.WarnContext(ctx, "Private WhatsApp request failed", "endpoint", endpoint)
			return apiResponse{Error: "Private WhatsApp request failed"}
		}
		slog.ErrorContext(ctx, "WhatsApp request failed", "endpoint", endpoint, "error", err)
		return apiResponse{Error: err.Error()}
	}

	data, _ := resp.JSON[map[string]any]()

	if resp.Status < 200 || resp.Status >= 300 {
		errMsg := "WhatsApp API request failed"
		errCode := ""
		if errData, ok := data["error"].(map[string]any); ok {
			if m, ok := errData["message"].(string); !private && ok && m != "" {
				errMsg = m
			}
			switch code := errData["code"].(type) {
			case string:
				errCode = code
			case float64:
				errCode = strconv.FormatInt(int64(code), 10)
			}
		}
		slog.WarnContext(ctx, "WhatsApp API returned an error",
			"endpoint", endpoint,
			"status", resp.Status,
			"error", errMsg,
			"error_code", errCode,
		)
		return apiResponse{Data: data, Error: errMsg, ErrorCode: errCode}
	}

	return apiResponse{Success: true, Data: data}
}

func (c *Client) outboundMessage(ctx context.Context, to string, message Message, payload map[string]any, waMessageID string, res apiResponse) *models.WhatsAppMessage {
	status := "sent"
	if !res.Success {
		status = "failed"
	}
	now := date.Now(ctx).UTC()
	fromStr := c.cfg.PhoneNumberID
	toStr := to
	row := models.WhatsAppMessage{
		Direction:   models.WhatsAppDirectionOutbound,
		From:        &fromStr,
		To:          &toStr,
		Type:        message.Kind,
		Payload:     &db.JSON[map[string]any]{V: payload},
		Status:      status,
		FamilyID:    message.FamilyID,
		UserID:      message.UserID,
		WATimestamp: &now,
	}
	if waMessageID != "" {
		row.WAMessageID = &waMessageID
	}
	if message.Kind == "text" {
		row.Body = &message.TextBody
	} else if message.Kind == "template" {
		row.TemplateName = &message.TemplateName
	}
	if res.ErrorCode != "" {
		row.ErrorCode = &res.ErrorCode
	}
	if res.Error != "" {
		row.ErrorMessage = &res.Error
	}

	if message.private {
		row.Type = models.WhatsAppPrivate
		row.From, row.To, row.Body, row.Payload, row.ErrorMessage = nil, nil, nil, nil, nil
	}
	return &row
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}

	return fallback
}
