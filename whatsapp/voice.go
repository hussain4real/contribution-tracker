package whatsapp

import (
	"context"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/httpclient"
)

const maxVoiceBytes = 2 << 20

func opusMime(value string) bool {
	kind, params, err := mime.ParseMediaType(value)
	return err == nil && kind == "audio/ogg" && (params["codecs"] == "" || strings.EqualFold(params["codecs"], "opus"))
}

func (c *Client) DownloadVoiceNote(ctx context.Context, message Inbound) ([]byte, time.Duration, error) {
	m := message.Media
	if message.Type != "audio" || !message.VoiceNote || !opusMime(m.MimeType) {
		slog.WarnContext(ctx, "WhatsApp voice note failed validation", "stage", "audio_type")
		return nil, 0, errMedia
	}
	if !mediaID.MatchString(m.ID) {
		return nil, 0, mediaUnavailable(ctx, "attachment_id", 0)
	}
	m.MimeType = "audio/ogg"
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	data, err := c.download(ctx, m, maxVoiceBytes)
	if err != nil {
		return nil, 0, err
	}
	data, duration, err := prepareVoiceNote(data)
	if err != nil {
		if err != ErrMediaLimit {
			slog.WarnContext(ctx, "WhatsApp voice note failed validation", "stage", "ogg", "reason", err)
		}
		return nil, 0, err
	}
	return data, duration, nil
}

func refuseRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

func (c *Client) UploadVoiceNote(ctx context.Context, data []byte) (string, error) {
	data, _, err := prepareVoiceNote(data)
	if err != nil || c.cfg.AccessToken == "" || c.cfg.PhoneNumberID == "" {
		return "", errMedia
	}
	target := c.cfg.BaseURL + "/" + c.cfg.APIVersion + "/" + c.cfg.PhoneNumberID + "/media"
	res, err := httpclient.Token(c.cfg.AccessToken).CheckRedirect(refuseRedirect).
		Attach("file", httpclient.AttachData(data, "reply.ogg").WithMime("audio/ogg")).
		Form(url.Values{"messaging_product": {"whatsapp"}, "type": {"audio/ogg"}}).
		Timeout(6*time.Second).Post(ctx, target)
	if err != nil || res.Status < 200 || res.Status >= 300 {
		return "", errMedia
	}
	upload, err := res.JSON[struct {
		ID string `json:"id"`
	}]()
	if err != nil || !mediaID.MatchString(upload.ID) {
		return "", errMedia
	}
	return upload.ID, nil
}

func (c *Client) SendPrivateVoice(ctx context.Context, to, id string, familyID int64) SendResult {
	if !mediaID.MatchString(id) {
		return SendResult{Error: errMedia.Error()}
	}
	return c.Send(ctx, to, Message{Kind: "audio", private: true, voiceID: id}, &familyID, nil)
}
