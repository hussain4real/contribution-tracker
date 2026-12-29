package agents

import (
	"context"
	"log/slog"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/config"
)

var spokenBrand = regexp.MustCompile(`\bFamily Fund\b`)

const (
	MinTranscriptionAudioBytes  = 4096
	MinTranscriptionAudioLevel  = 0.01
	DefaultTranscriptionTimeout = 30 * time.Second
)

var (
	ErrAudioTooSmall      = newStatusError(http.StatusUnprocessableEntity, "No microphone audio was captured. Check your microphone and try again.")
	ErrNoSpeechRecognized = newStatusError(http.StatusUnprocessableEntity, "No speech was recognized. Check your microphone and try again.")
)

// TranscriptionResult holds the normalized result of a voice transcription.
type TranscriptionResult struct {
	Text     string                `json:"text"`
	Provider string                `json:"provider"`
	Model    string                `json:"model"`
	Usage    ai.TranscriptionUsage `json:"usage"`
}

type transcribeConfig struct {
	language   string
	audioLevel *float64
	duration   time.Duration
	timeout    time.Duration
	provider   *ai.ProviderTarget
	model      string
}

// TranscribeOption customizes TranscribeAudio behavior.
type TranscribeOption func(*transcribeConfig)

// WithTranscriptionLanguage hints the ISO-639-1 language code (e.g. "en").
func WithTranscriptionLanguage(lang string) TranscribeOption {
	return func(c *transcribeConfig) { c.language = strings.TrimSpace(lang) }
}

// WithAudioLevel supplies the client-measured microphone audio level so very
// short non-silent clips are not mistakenly rejected.
func WithAudioLevel(level float64) TranscribeOption {
	return func(c *transcribeConfig) { c.audioLevel = &level }
}

// WithAudioDuration supplies the duration read from a validated audio container.
// A short Opus question can be smaller than a browser's microphone startup data.
func WithAudioDuration(d time.Duration) TranscribeOption {
	return func(c *transcribeConfig) { c.duration = d }
}

// WithTranscriptionTimeout overrides the default 30-second transcription timeout.
func WithTranscriptionTimeout(d time.Duration) TranscribeOption {
	return func(c *transcribeConfig) {
		if d > 0 {
			c.timeout = d
		}
	}
}

// WithTranscriptionProvider overrides the default transcription provider or failover chain.
func WithTranscriptionProvider(target ai.ProviderTarget) TranscribeOption {
	return func(c *transcribeConfig) { c.provider = &target }
}

// WithTranscriptionModel overrides the transcription model ID.
func WithTranscriptionModel(model string) TranscribeOption {
	return func(c *transcribeConfig) { c.model = strings.TrimSpace(model) }
}

// NormalizeAudioMimeType normalizes browser/client audio MIME types and falls
// back to the file extension when the MIME type is empty or octet-stream.
func NormalizeAudioMimeType(mimeType, filename string) string {
	base := strings.TrimSpace(mimeType)
	if idx := strings.IndexByte(base, ';'); idx >= 0 {
		base = strings.TrimSpace(base[:idx])
	}
	base = strings.ToLower(base)

	switch base {
	case "audio/webm", "video/webm":
		return "audio/webm"
	case "audio/mp4", "audio/m4a", "audio/x-m4a", "video/mp4", "application/mp4":
		return "audio/mp4"
	case "audio/mp3", "audio/mpeg", "audio/mpga":
		return "audio/mpeg"
	case "application/octet-stream", "":
		return audioMimeFromExtension(filename)
	default:
		return base
	}
}

func audioMimeFromExtension(filename string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), "."))
	switch ext {
	case "webm":
		return "audio/webm"
	case "mp4", "m4a":
		return "audio/mp4"
	case "mp3", "mpeg", "mpga":
		return "audio/mpeg"
	case "ogg", "oga":
		return "audio/ogg"
	case "wav", "wave":
		return "audio/wav"
	case "flac":
		return "audio/flac"
	default:
		return "audio/webm"
	}
}

// TranscribeAudio transcribes raw audio bytes using go.laravel.com/ai's native
// transcription API, preserving the silence/size guardrails from FamilyFund.
func TranscribeAudio(ctx context.Context, data []byte, filename, mimeType string, opts ...TranscribeOption) (*TranscriptionResult, error) {
	cfg := transcribeConfig{
		timeout: DefaultTranscriptionTimeout,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	normalizedMime := NormalizeAudioMimeType(mimeType, filename)

	var audioLevel float64
	if cfg.audioLevel != nil {
		audioLevel = *cfg.audioLevel
	}
	if len(data) < MinTranscriptionAudioBytes && audioLevel < MinTranscriptionAudioLevel && cfg.duration < 250*time.Millisecond {
		slog.WarnContext(ctx, "AI Transcription skipped because uploaded audio was too small",
			"file_size", len(data),
			"mime_type", normalizedMime,
			"audio_level", audioLevel,
		)
		return nil, ErrAudioTooSmall
	}

	attachment := ai.FromBytes(data, normalizedMime)
	if strings.TrimSpace(filename) != "" {
		attachment = attachment.Name(filename)
	}

	req := ai.Transcribe(attachment).Timeout(cfg.timeout)
	if cfg.language != "" {
		req = req.Language(cfg.language)
	}
	if cfg.provider != nil {
		req = req.Provider(*cfg.provider)
	}
	if cfg.model != "" {
		req = req.Model(cfg.model)
	}
	model := cfg.model
	if model == "" {
		model = config.From(ctx).AI.OpenAI.TranscriptionModel
	}
	if strings.HasPrefix(model, "gpt-transcribe") {
		req = req.ProviderOption("openai", "prompt", "A voice message for FamilyFund, an app for tracking family contributions and expenses.").
			ProviderOption("openai", "keywords[]", "FamilyFund")
	}

	res, err := req.Run(ctx)
	if err != nil {
		return nil, err
	}

	text := spokenBrand.ReplaceAllString(strings.TrimSpace(res.Text), "FamilyFund")
	slog.InfoContext(ctx, "AI Transcription completed",
		"provider", res.Provider,
		"model", res.Model,
		"file_size", len(data),
		"mime_type", normalizedMime,
		"text_length", len([]rune(res.Text)),
	)

	if text == "" {
		slog.WarnContext(ctx, "AI Transcription completed without recognized speech",
			"provider", res.Provider,
			"model", res.Model,
			"file_size", len(data),
		)
		return nil, ErrNoSpeechRecognized
	}

	return &TranscriptionResult{
		Text:     text,
		Provider: res.Provider,
		Model:    res.Model,
		Usage:    res.Usage,
	}, nil
}
