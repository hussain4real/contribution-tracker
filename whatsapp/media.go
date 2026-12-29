package whatsapp

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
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

// Never forward the access token to a redirect. Check the metadata and the downloaded bytes independently.
func (c *Client) download(ctx context.Context, attachment Media, limit int64) ([]byte, error) {
	if c.cfg.AccessToken == "" || c.cfg.PhoneNumberID == "" {
		return nil, errMedia
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	target := c.cfg.BaseURL + "/" + c.cfg.APIVersion + "/" + attachment.ID + "?phone_number_id=" + url.QueryEscape(c.cfg.PhoneNumberID)
	get := func(address string, max int64) ([]byte, error) {
		res, err := httpclient.Token(c.cfg.AccessToken).CheckRedirect(refuseRedirect).Stream(ctx, http.MethodGet, address)
		if err != nil {
			return nil, errMedia
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK || res.ContentLength > max {
			return nil, errMedia
		}
		data, err := io.ReadAll(io.LimitReader(res.Body, max+1))
		if err != nil || len(data) == 0 || int64(len(data)) > max {
			return nil, errMedia
		}
		return data, nil
	}
	raw, err := get(target, 32<<10)
	if err != nil {
		return nil, err
	}
	var info struct {
		Media
		URL  string `json:"url"`
		Size int64  `json:"file_size"`
	}
	if json.Unmarshal(raw, &info) != nil || info.ID != attachment.ID ||
		info.Size < 1 || info.Size > limit || !c.mediaURL(info.URL) {
		return nil, errMedia
	}
	if attachment.MimeType == "audio/ogg" && opusMime(info.MimeType) {
		info.MimeType = "audio/ogg"
	}
	if info.MimeType != attachment.MimeType {
		return nil, errMedia
	}
	data, err := get(info.URL, limit)
	if err != nil || int64(len(data)) != info.Size ||
		!info.matches(data) || (attachment.SHA256 != "" && !attachment.matches(data)) {
		return nil, errMedia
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
