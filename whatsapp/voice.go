package whatsapp

import (
	"context"
	"encoding/binary"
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
	duration, err := voiceNoteDuration(data)
	if err != nil {
		if err == errMedia {
			slog.WarnContext(ctx, "WhatsApp voice note failed validation", "stage", "ogg")
		}
		return nil, 0, err
	}
	return data, duration, nil
}

// Opus timestamps use a 48 kHz clock regardless of the original sampling rate.
// Read page boundaries so a second logical stream or a truncated clip cannot pass as a short note.
func voiceNoteDuration(data []byte) (time.Duration, error) {
	if len(data) < 47 || len(data) > maxVoiceBytes || data[5] != 2 || data[26] != 1 || data[27] != 19 ||
		string(data[28:36]) != "OpusHead" || data[36] != 1 || data[37] != 1 || data[46] != 0 {
		return 0, errMedia
	}
	le := binary.LittleEndian
	serial := le.Uint32(data[14:])
	preSkip := uint64(le.Uint16(data[38:]))
	for sequence := uint32(0); len(data) >= 27; sequence++ {
		if string(data[:5]) != "OggS\x00" || le.Uint32(data[14:]) != serial || le.Uint32(data[18:]) != sequence {
			return 0, errMedia
		}
		size := 27 + int(data[26])
		if size > len(data) {
			return 0, errMedia
		}
		for _, n := range data[27:size] {
			size += int(n)
		}
		if size > len(data) {
			return 0, errMedia
		}
		granule := le.Uint64(data[6:])
		if granule != ^uint64(0) && granule > preSkip+60*48000 {
			return 0, ErrMediaLimit
		}
		if data[5]&4 != 0 {
			if size != len(data) || sequence < 2 || granule <= preSkip || granule == ^uint64(0) {
				return 0, errMedia
			}
			return time.Duration(granule-preSkip) * time.Second / 48000, nil
		}
		data = data[size:]
	}
	return 0, errMedia
}

func refuseRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

func (c *Client) UploadVoiceNote(ctx context.Context, data []byte) (string, error) {
	if _, err := voiceNoteDuration(data); err != nil || c.cfg.AccessToken == "" || c.cfg.PhoneNumberID == "" {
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
