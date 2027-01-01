package assistant

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/agents"
	"app/plans"
	"app/services"
	"app/whatsapp"
)

const (
	typeInvitation           = "⌨️ *Type your invitation*\n\nType “Please invite” with a number or email in this chat, or share up to 20 contact cards together. Check each destination before confirming."
	voiceUnclear             = "🎙️ *I couldn’t hear a question*\n\nPlease try again in a quieter place or type your question."
	voiceDownloadFailed      = "🎙️ *I couldn’t download your voice note*\n\nPlease try again in a moment or type your question here."
	voiceTranscriptionFailed = "💬 *I couldn’t transcribe that note*\n\nPlease type your question or send *BALANCE* to check what you owe."
	typedAction              = "⌨️ *Please type that action*\n\nFor your privacy, type account commands, approvals and the exact confirmation shown in your preview. A voice note can’t confirm a transaction."
)

var typedOnly = regexp.MustCompile(`(?i)\b(?:confirm(?:ation)?|approve|reject|post|cancel|unlink|switch|human|scan|read sc[ -]|tx[ -])\b|^/?(?:link|families)\b`)

func (p *pendingReply) interpretVoice(ctx context.Context, member *agents.WhatsAppMember, msg whatsapp.Inbound) error {
	quota, err := plans.AIQuotaError(ctx, member.Family)
	if err != nil {
		return err
	}
	if quota != nil {
		p.Question = &agents.WhatsAppQuestion{Intent: "quota"}
		return nil
	}
	data, duration, err := services.From(ctx).WhatsApp.DownloadVoiceNote(ctx, msg)
	if err != nil {
		switch {
		case errors.Is(err, whatsapp.ErrMediaUnavailable):
			p.Notice = voiceDownloadFailed
		case errors.Is(err, whatsapp.ErrMediaLimit):
			p.Notice = "🎙️ *Please record a short voice note*\n\nKeep it within 60 seconds and 2 MB. You can also type your question here."
		default:
			p.Notice = "🎙️ *I couldn’t read that recording*\n\nTry recording a new voice note with the WhatsApp microphone or type your question here."
		}
		return nil
	}
	fresh, err := p.currentMember(ctx, msg.From)
	if err != nil || fresh == nil || !member.SameAccess(fresh) {
		return err
	}
	result, err := agents.TranscribeAudio(agents.WithWhatsAppUsage(ctx, member),
		data, "voice.ogg", "audio/ogg", agents.WithAudioDuration(duration), agents.WithTranscriptionTimeout(18*time.Second))
	if errors.Is(err, agents.ErrAudioTooSmall) || errors.Is(err, agents.ErrNoSpeechRecognized) {
		p.Notice = voiceUnclear
		return nil
	}
	if err != nil {
		p.Notice = voiceTranscriptionFailed
		return nil
	}
	text := strings.TrimSpace(strings.TrimRight(result.Text, ".?!"))
	switch {
	case text == "":
		p.Notice = voiceUnclear
		return nil
	case utf8.RuneCountInString(text) > 600:
		p.Notice = "🎙️ *Please ask one question at a time*\n\nTry splitting your question into shorter voice notes or type it here."
		return nil
	case typedOnly.MatchString(text) || confirmationMention.MatchString(text):
		p.Notice = typedAction
		return nil
	case invitationMention.MatchString(text):
		p.Notice = typeInvitation
		return nil
	case agents.SensitiveWhatsAppInput(text):
		p.Question = &agents.WhatsAppQuestion{Intent: "privacy"}
		return nil
	case strings.EqualFold(text, "pending"):
		p.VoiceDraft = &transactionInput{Kind: "pending"}
		return nil
	case strings.EqualFold(text, "transactions"):
		p.VoiceDraft = &transactionInput{Kind: "transactions"}
		return nil
	}
	fresh, err = p.currentMember(ctx, msg.From)
	if err != nil || fresh == nil || !member.SameAccess(fresh) {
		return err
	}
	msg.Text = text
	q, err := p.interpret(ctx, member, msg)
	if err != nil {
		return err
	}
	// Only the validated suggestion survives a retry. Never replay speech as a typed command.
	if draft, ok := suggestedAction(q, msg, member.Family.Currency); ok {
		p.VoiceDraft = &draft
	} else {
		q.Amount, q.Description = "", ""
		if q.Intent != "member" && q.Intent != "remind" {
			q.Member = ""
		}
		p.Question = &q
	}
	return nil
}

func speechAvailable(ctx context.Context) bool {
	dir := services.From(ctx).Config.WhatsAppVoiceDirectory
	if !filepath.IsAbs(dir) {
		return false
	}
	if _, err := exec.LookPath(filepath.Join(dir, "bin/python")); err != nil {
		return false
	}
	script, err := os.Stat(filepath.Join(dir, "speak.py"))
	return err == nil && script.Mode().IsRegular()
}

type spokenReply struct {
	pending *pendingReply
	member  *agents.WhatsAppMember
	summary string
	skipped string
}

// Only fixed reason codes and the opaque usage key belong in logs. Provider
// errors can contain private message data.
func logSpeechSkip(ctx context.Context, msg whatsapp.Inbound, reason string) {
	if msg.Type != "audio" || reason == "" {
		return
	}
	level := slog.LevelInfo
	switch reason {
	case "configuration_unavailable", "download_failed", "transcription_failed", "ai_unavailable",
		"access_check_failed", "preference_check_failed", "renderer_unavailable", "renderer_busy",
		"insufficient_time", "speech_timeout", "render_timeout", "render_failed", "empty_render", "upload_failed", "send_failed":
		level = slog.LevelWarn
	}
	slog.Log(ctx, level, "WhatsApp spoken reply skipped", "reason", reason, "speech_event_id", agents.WhatsAppSpeechEventID(msg.ID))
}

func (p pendingReply) textOnlyReason(ctx context.Context, msg whatsapp.Inbound) string {
	switch {
	case !msg.VoiceNote:
		return "not_voice_note"
	case p.MembershipID == 0:
		return "assistant_paused"
	case p.Notice == typedAction || p.Notice == typeInvitation:
		return "typing_required"
	case p.Notice == voiceUnclear:
		return "no_speech"
	case p.Notice == voiceDownloadFailed:
		return "download_failed"
	case p.Notice == voiceTranscriptionFailed:
		return "transcription_failed"
	case p.Notice != "":
		return "voice_input_rejected"
	case p.VoiceDraft != nil || p.Guard != nil:
		return "transaction"
	}
	if p.Question != nil {
		switch p.Question.Intent {
		case "privacy", "unsafe_chat":
			return "privacy"
		case "typed_action", "confirmation_help", "invite":
			return "typing_required"
		case "quota":
			return "ai_quota"
		case "unavailable":
			return "ai_unavailable"
		case "member":
			return "member_lookup"
		case "chat":
			if p.SpeechID > 0 {
				return "chat_text_only"
			}
		}
	}
	if p.SpeechID == 0 {
		if !speechAvailable(ctx) {
			return "renderer_unavailable"
		}
		return "not_enabled"
	}
	return "no_spoken_summary"
}

func (r spokenReply) skipReason(ctx context.Context, msg whatsapp.Inbound) string {
	if ctx.Err() != nil {
		return "speech_timeout"
	}
	if !msg.SentAt.After(date.Now(ctx).Add(-24 * time.Hour)) {
		return "window_closed"
	}
	fresh, reason, err := r.pending.checkMember(ctx, msg.From)
	if err != nil {
		return "access_check_failed"
	}
	if fresh == nil {
		return reason
	}
	if !r.member.SameAccess(fresh) {
		return "access_changed"
	}
	enabled, err := db.Table("whatsapp_spoken_replies").WhereEq("id", r.pending.SpeechID).
		WhereEq("link_id", r.pending.LinkID).WhereEq("membership_id", fresh.ID).Exists(ctx)
	if err != nil {
		return "preference_check_failed"
	}
	if !enabled {
		return "consent_revoked"
	}
	return ""
}

func (r spokenReply) send(ctx context.Context, msg whatsapp.Inbound) string {
	if r.skipped != "" {
		return r.skipped
	}
	if !speechAvailable(ctx) {
		return "renderer_unavailable"
	}
	if reason := r.skipReason(ctx, msg); reason != "" {
		return reason
	}
	// Avoid holding the webhook job past its deadline for an optional extra message.
	limit := 24 * time.Second
	if end, ok := ctx.Deadline(); ok {
		limit = min(limit, time.Until(end)-2*time.Second)
	}
	if limit < 5*time.Second {
		return "insufficient_time"
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	data, reason := r.renderSpeech(ctx, msg.ID)
	if reason != "" {
		return reason
	}
	if reason := r.skipReason(ctx, msg); reason != "" {
		return reason
	}
	client := services.From(ctx).WhatsApp
	id, err := client.UploadVoiceNote(ctx, data)
	if err != nil {
		return "upload_failed"
	}
	if reason := r.skipReason(ctx, msg); reason != "" {
		return reason
	}
	if result := client.SendPrivateVoice(ctx, msg.From, id, r.member.FamilyID); !result.Success {
		return "send_failed"
	}
	return ""
}

func (r spokenReply) renderSpeech(ctx context.Context, messageID string) ([]byte, string) {
	// One offline voice model fits the worker memory cap. Never pass app secrets or financial text in argv.
	var data []byte
	acquired, err := cache.Lock("wa-offline-speech", 20*time.Second).Run(ctx, func(ctx context.Context) error {
		dir := services.From(ctx).Config.WhatsAppVoiceDirectory
		renderCtx, cancel := context.WithTimeout(ctx, 14*time.Second)
		defer cancel()
		cmd := exec.CommandContext(renderCtx, filepath.Join(dir, "bin/python"), "-I", "-B", "speak.py")
		cmd.Dir = dir
		cmd.Env = []string{"OPENBLAS_NUM_THREADS=1"}
		cmd.Stdin = strings.NewReader(r.summary)
		cmd.WaitDelay = time.Second
		var err error
		voiceModel, _ := os.ReadFile(filepath.Join(dir, "model.txt"))
		started := time.Now()
		data, err = cmd.Output()
		agents.RecordWhatsAppSpeech(ctx, r.member, messageID, strings.TrimSpace(string(voiceModel)), time.Since(started), err != nil || len(data) == 0)
		if err != nil && renderCtx.Err() != nil {
			return renderCtx.Err()
		}
		return err
	})
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return nil, "render_timeout"
	case err != nil:
		return nil, "render_failed"
	case !acquired:
		return nil, "renderer_busy"
	case len(data) == 0:
		return nil, "empty_render"
	}
	return data, ""
}
