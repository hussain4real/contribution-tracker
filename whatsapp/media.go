package whatsapp

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/httpclient"
)

type Media struct {
	ID       string `json:"id"`
	MimeType string `json:"mime_type"`
	SHA256   string `json:"sha256"`
}

var mediaID = regexp.MustCompile(`^[0-9]{1,32}$`)
var errMedia = errors.New("could not verify the WhatsApp attachment")
var ErrMediaUnavailable = errors.New("could not download the WhatsApp attachment")
var ErrMediaLimit = errors.New("WhatsApp attachment exceeds the size or duration limit")

func (m Media) Valid() bool {
	return mediaID.MatchString(m.ID) && (m.MimeType == "application/pdf" || m.MimeType == "image/jpeg" || m.MimeType == "image/png")
}

func (m Media) matches(data []byte) bool {
	sum := sha256.Sum256(data)
	return strings.EqualFold(m.SHA256, hex.EncodeToString(sum[:])) || m.SHA256 == base64.StdEncoding.EncodeToString(sum[:])
}

func (c *Client) Download(ctx context.Context, attachment Media, limit int64) ([]byte, error) {
	if !attachment.Valid() {
		return nil, errMedia
	}
	return c.download(ctx, attachment, limit)
}

func mediaUnavailable(ctx context.Context, stage string, status int) error {
	// URLs, response bodies and transport errors can identify private attachments.
	slog.WarnContext(ctx, "WhatsApp media unavailable", "stage", stage, "status", status)
	return ErrMediaUnavailable
}

func (c *Client) readMedia(ctx context.Context, stage, address string, max int64) ([]byte, error) {
	res, err := httpclient.Token(c.cfg.AccessToken).CheckRedirect(refuseRedirect).Stream(ctx, http.MethodGet, address)
	if err != nil {
		return nil, mediaUnavailable(ctx, stage, 0)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, mediaUnavailable(ctx, stage, res.StatusCode)
	}
	if res.ContentLength > max {
		return nil, mediaUnavailable(ctx, stage+"_size", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, max+1))
	if err != nil || len(data) == 0 {
		return nil, mediaUnavailable(ctx, stage, res.StatusCode)
	}
	if int64(len(data)) > max {
		return nil, mediaUnavailable(ctx, stage+"_size", res.StatusCode)
	}
	return data, nil
}

// Never forward the access token to a redirect. Check the metadata and the downloaded bytes independently.
func (c *Client) download(ctx context.Context, attachment Media, limit int64) ([]byte, error) {
	if c.cfg.AccessToken == "" || c.cfg.PhoneNumberID == "" {
		return nil, mediaUnavailable(ctx, "configuration", 0)
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	target := c.cfg.BaseURL + "/" + c.cfg.APIVersion + "/" + attachment.ID + "?phone_number_id=" + url.QueryEscape(c.cfg.PhoneNumberID)
	raw, err := c.readMedia(ctx, "metadata", target, 32<<10)
	if err != nil {
		return nil, err
	}
	var info struct {
		Media
		URL  string      `json:"url"`
		Size json.Number `json:"file_size"`
	}
	if json.Unmarshal(raw, &info) != nil || info.ID != attachment.ID {
		return nil, mediaUnavailable(ctx, "metadata_format", http.StatusOK)
	}
	if !c.mediaURL(info.URL) {
		return nil, mediaUnavailable(ctx, "metadata_url", http.StatusOK)
	}
	// Meta returns file_size as either a decimal string or a JSON number.
	size, err := info.Size.Int64()
	if err != nil || size < 1 {
		return nil, mediaUnavailable(ctx, "metadata_size", http.StatusOK)
	}
	if size > limit {
		return nil, ErrMediaLimit
	}
	if attachment.MimeType == "audio/ogg" && opusMime(info.MimeType) {
		info.MimeType = "audio/ogg"
	}
	if info.MimeType != attachment.MimeType {
		return nil, mediaUnavailable(ctx, "metadata_type", http.StatusOK)
	}
	data, err := c.readMedia(ctx, "download", info.URL, limit)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != size {
		return nil, mediaUnavailable(ctx, "download_size", http.StatusOK)
	}
	if !info.matches(data) || (attachment.SHA256 != "" && !attachment.matches(data)) {
		return nil, mediaUnavailable(ctx, "download_digest", http.StatusOK)
	}
	if info.MimeType != "audio/ogg" && http.DetectContentType(data) != info.MimeType {
		return nil, errMedia
	}
	return data, nil
}

func (c *Client) mediaURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Host == "" || u.Fragment != "" {
		return false
	}
	if u.Scheme == "https" && u.Host == "lookaside.fbsbx.com" {
		return true
	}
	base, err := url.Parse(c.cfg.BaseURL)
	return err == nil && u.Scheme == base.Scheme && u.Host == base.Host &&
		(u.Scheme == "https" || (u.Scheme == "http" && u.Hostname() == "127.0.0.1"))
}
