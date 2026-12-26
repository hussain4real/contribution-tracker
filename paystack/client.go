package paystack

import (
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/httpclient"
)

const DefaultBaseURL = "https://api.paystack.co"

var (
	timestampPartPattern = regexp.MustCompile(`^t=([0-9]{10})$`)
	versionedSigPattern  = regexp.MustCompile(`^v1=whk_[a-zA-Z0-9_-]+:([a-fA-F0-9]{128})$`)
)

type Config struct {
	BaseURL              string
	SecretKey            string
	PublicKey            string
	WebhookSecret        string
	WebhookSigningSecret string
}

func ConfigFromEnv() Config {
	baseURL := strings.TrimSpace(os.Getenv("PAYSTACK_BASE_URL"))
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}

	return Config{
		BaseURL:              strings.TrimRight(baseURL, "/"),
		SecretKey:            os.Getenv("PAYSTACK_SECRET_KEY"),
		PublicKey:            os.Getenv("PAYSTACK_PUBLIC_KEY"),
		WebhookSecret:        os.Getenv("PAYSTACK_WEBHOOK_SECRET"),
		WebhookSigningSecret: os.Getenv("PAYSTACK_WEBHOOK_SIGNING_SECRET"),
	}
}

type Client struct {
	cfg Config
}

func NewClient(cfg ...Config) *Client {
	c := ConfigFromEnv()
	if len(cfg) > 0 {
		c = cfg[0]
		if strings.TrimSpace(c.BaseURL) == "" {
			c.BaseURL = DefaultBaseURL
		}
		c.BaseURL = strings.TrimRight(c.BaseURL, "/")
	}

	return &Client{cfg: c}
}

func (c *Client) IsConfigured() bool {
	return strings.TrimSpace(c.cfg.PublicKey) != "" && strings.TrimSpace(c.cfg.SecretKey) != ""
}

func (c *Client) PublicKey() string {
	return c.cfg.PublicKey
}

func (c *Client) InitializeTransaction(ctx context.Context, data map[string]any) (map[string]any, error) {
	return c.post(ctx, "/transaction/initialize", data)
}

func (c *Client) ChargeAuthorization(ctx context.Context, data map[string]any) (map[string]any, error) {
	return c.post(ctx, "/transaction/charge_authorization", data)
}

func (c *Client) VerifyTransaction(ctx context.Context, reference string) (map[string]any, error) {
	return c.get(ctx, "/transaction/verify/"+url.PathEscape(reference), nil)
}

func (c *Client) CreateSubaccount(ctx context.Context, data map[string]any) (map[string]any, error) {
	return c.post(ctx, "/subaccount", data)
}

func (c *Client) UpdateSubaccount(ctx context.Context, subaccountCode string, data map[string]any) (map[string]any, error) {
	return c.put(ctx, "/subaccount/"+url.PathEscape(subaccountCode), data)
}

func (c *Client) ListBanks(ctx context.Context, currency string) (map[string]any, error) {
	if currency == "" {
		currency = "NGN"
	}
	q := url.Values{}
	q.Set("currency", currency)
	q.Set("perPage", "100")

	return c.get(ctx, "/bank", q)
}

func (c *Client) ResolveAccountNumber(ctx context.Context, accountNumber, bankCode string) (map[string]any, error) {
	q := url.Values{}
	q.Set("account_number", accountNumber)
	q.Set("bank_code", bankCode)

	return c.get(ctx, "/bank/resolve", q)
}

func (c *Client) CreatePlan(ctx context.Context, data map[string]any) (map[string]any, error) {
	return c.post(ctx, "/plan", data)
}

func (c *Client) CreateSubscription(ctx context.Context, data map[string]any) (map[string]any, error) {
	return c.post(ctx, "/subscription", data)
}

func (c *Client) DisableSubscription(ctx context.Context, data map[string]any) (map[string]any, error) {
	return c.post(ctx, "/subscription/disable", data)
}

func (c *Client) CreateCustomer(ctx context.Context, data map[string]any) (map[string]any, error) {
	return c.post(ctx, "/customer", data)
}

func (c *Client) VerifyWebhookSignature(payload []byte, signature, timestampedSignature string, authenticatedRelay bool, now time.Time) bool {
	if c.cfg.WebhookSigningSecret != "" {
		if timestampedSignature != "" {
			return verifyTimestampedSignature(payload, timestampedSignature, c.cfg.WebhookSigningSecret, authenticatedRelay, now)
		}
		if !authenticatedRelay {
			return false
		}
	}

	if c.cfg.WebhookSecret == "" {
		slog.Warn("Paystack webhook secret not configured")
		return false
	}

	mac := hmac.New(sha512.New, []byte(c.cfg.WebhookSecret))
	mac.Write(payload)
	computed := hex.EncodeToString(mac.Sum(nil))

	return hmac.Equal([]byte(computed), []byte(strings.ToLower(strings.TrimSpace(signature))))
}

func verifyTimestampedSignature(payload []byte, header, signingSecret string, authenticatedRelay bool, now time.Time) bool {
	if len(header) > 4096 {
		return false
	}

	var timestamp string
	var digests []string
	for _, value := range strings.Split(header, ",") {
		part := strings.TrimSpace(value)
		if strings.HasPrefix(part, "t=") {
			m := timestampPartPattern.FindStringSubmatch(part)
			if timestamp != "" || m == nil {
				return false
			}
			timestamp = m[1]
		} else if m := versionedSigPattern.FindStringSubmatch(part); m != nil {
			digests = append(digests, strings.ToLower(m[1]))
		}
	}

	if timestamp == "" || len(digests) == 0 {
		return false
	}
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return false
	}
	if now.IsZero() {
		now = time.Now()
	}
	if !authenticatedRelay {
		diff := now.Unix() - ts
		if diff < 0 {
			diff = -diff
		}
		if diff > 300 {
			return false
		}
	}

	mac := hmac.New(sha512.New, []byte(signingSecret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(payload)
	computed := hex.EncodeToString(mac.Sum(nil))

	for _, digest := range digests {
		if hmac.Equal([]byte(computed), []byte(digest)) {
			return true
		}
	}

	return false
}

func (c *Client) httpClient() *httpclient.Client {
	return httpclient.Token(c.cfg.SecretKey).
		AcceptJSON().
		ConnectTimeout(10*time.Second).
		Timeout(30*time.Second).
		Retry(3, 100*time.Millisecond)
}

func (c *Client) get(ctx context.Context, endpoint string, query url.Values) (map[string]any, error) {
	req := c.httpClient()
	if len(query) > 0 {
		req = req.Query(query)
	}
	res, err := req.Get(ctx, c.cfg.BaseURL+endpoint)
	if err != nil {
		return nil, err
	}

	return c.handleResponse(ctx, res, endpoint)
}

func (c *Client) post(ctx context.Context, endpoint string, data map[string]any) (map[string]any, error) {
	res, err := c.httpClient().JSON(data).Post(ctx, c.cfg.BaseURL+endpoint)
	if err != nil {
		return nil, err
	}

	return c.handleResponse(ctx, res, endpoint)
}

func (c *Client) put(ctx context.Context, endpoint string, data map[string]any) (map[string]any, error) {
	res, err := c.httpClient().JSON(data).Put(ctx, c.cfg.BaseURL+endpoint)
	if err != nil {
		return nil, err
	}

	return c.handleResponse(ctx, res, endpoint)
}

type APIError struct {
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("Paystack API error: %s", e.Message)
}

func (c *Client) handleResponse(ctx context.Context, res *httpclient.Response, endpoint string) (map[string]any, error) {
	body, _ := res.JSON[map[string]any]()

	if res.Status >= 400 {
		msg := "Unknown Paystack API error"
		if raw, ok := body["message"].(string); ok && raw != "" {
			msg = raw
		}
		slog.ErrorContext(ctx, "Paystack API error",
			"endpoint", endpoint,
			"status", res.Status,
			"message", msg,
		)
		return nil, &APIError{StatusCode: res.Status, Message: msg}
	}

	return body, nil
}
