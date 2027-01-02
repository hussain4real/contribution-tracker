package agents

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"uuid"

	laravel "go.laravel.com"
	"go.laravel.com/ai"
	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/models"
)

const (
	ModelsDevURL       = "https://models.dev/api.json"
	modelsDevCacheKey  = "ai-usage:models-dev:v1"
	UsagePageSize      = 25
	aiUsageEventsTable = "ai_usage_events"
)

var datedModelSuffixPattern = regexp.MustCompile(`-\d{4}-\d{2}-\d{2}$`)

type usageActorKey struct{}
type voiceNoteKey struct{}

// WithWhatsAppVoiceNote reuses the opaque speech event key even when the reply is text only.
func WithWhatsAppVoiceNote(ctx context.Context, messageID string) context.Context {
	if messageID == "" {
		return ctx
	}
	return context.WithValue(ctx, voiceNoteKey{}, WhatsAppSpeechEventID(messageID))
}

type usageActor struct {
	Channel  string
	UserID   int64
	FamilyID *int64
}

// WithWhatsAppUsage binds usage to the linked family, independent of the active web session.
func WithWhatsAppUsage(ctx context.Context, member *WhatsAppMember) context.Context {
	return context.WithValue(ctx, usageActorKey{}, usageActor{
		UserID: member.UserID, FamilyID: &member.FamilyID, Channel: "whatsapp",
	})
}

func resolveUsageActor(ctx context.Context) (actor usageActor, ok bool) {
	if a, found := ctx.Value(usageActorKey{}).(usageActor); found && a.UserID > 0 {
		return a, true
	}
	defer func() {
		if recover() != nil {
			actor = usageActor{}
			ok = false
		}
	}()
	user := models.CurrentUser(ctx)
	if user == nil {
		return usageActor{}, false
	}
	var fid *int64
	if id, found := user.CurrentFamilyIDOrDefault(); found {
		fid = &id
	}
	return usageActor{UserID: user.ID, FamilyID: fid, Channel: "app"}, true
}

// LogPromptsMiddleware returns an ai.Middleware that logs prompt and response
// metadata around each model step, matching App\Ai\Middleware\LogPrompts.
func LogPromptsMiddleware(agentName string) ai.Middleware {
	return ai.Middleware{
		Step: func(ctx context.Context, step *ai.PendingStep, next ai.NextStep) (ai.StepOutcome, error) {
			var prompt string
			for i := len(step.Messages) - 1; i >= 0; i-- {
				if step.Messages[i].Role == ai.RoleUser {
					prompt = step.Messages[i].Text()
					break
				}
			}

			slog.InfoContext(ctx, "AI Agent prompted",
				"agent", agentName,
				"prompt", prompt,
				"step", step.StepNumber,
			)

			outcome, err := next(ctx, step)
			if err != nil {
				return outcome, err
			}

			slog.InfoContext(ctx, "AI Agent responded",
				"agent", agentName,
				"provider", outcome.Step.Provider,
				"model", outcome.Step.Model,
				"response_length", len([]rune(outcome.Step.Text)),
				"input_tokens", outcome.Step.Usage.InputTokens,
				"output_tokens", outcome.Step.Usage.OutputTokens,
				"step", step.StepNumber,
			)

			return outcome, nil
		},
	}
}

// ModelsDevPricing estimates AI call cost in nanodollars (1 USD = 1e9
// nanodollars) from the models.dev pricing catalog.
type ModelsDevPricing struct {
	HTTPClient      *http.Client
	CatalogOverride map[string]map[string]map[string]any

	mu          sync.Mutex
	inMemCached map[string]map[string]map[string]any
}

// NewModelsDevPricing returns a default ModelsDevPricing estimator.
func NewModelsDevPricing() *ModelsDevPricing {
	return &ModelsDevPricing{
		HTTPClient: &http.Client{Timeout: 4 * time.Second},
	}
}

// EstimateNanoUSD calculates the estimated cost in nanodollars for usage on
// provider/model. Returns nil when pricing is unavailable or usage is zero.
func (p *ModelsDevPricing) EstimateNanoUSD(ctx context.Context, provider, modelName, requestedModel string, usage ai.Usage, isAudio bool) *int64 {
	if usage.TotalTokens() == 0 {
		return nil
	}

	normProvider := provider
	if normProvider == "gemini" {
		normProvider = "google"
	}
	normModel := strings.TrimPrefix(modelName, "models/")
	normRequested := strings.TrimPrefix(requestedModel, "models/")

	catalog := p.catalog(ctx)
	rates := lookupModelRates(catalog, normProvider, normModel)
	if rates == nil && datedModelSuffixPattern.MatchString(normModel) &&
		normRequested != "" && strings.HasPrefix(normModel, normRequested+"-") {
		rates = lookupModelRates(catalog, normProvider, normRequested)
	}
	if rates == nil {
		return nil
	}

	rates = p.forContext(rates, int64(usage.InputTokens))

	inputKey := "input"
	if isAudio {
		if _, hasAudio := rates["input_audio"]; hasAudio {
			inputKey = "input_audio"
		}
	}
	inputRate, hasInputRate := parsePricingRate(rates[inputKey])
	outputRate, hasOutputRate := parsePricingRate(rates["output"])

	if (usage.InputTokens > 0 && !hasInputRate) || (usage.OutputTokens > 0 && !hasOutputRate) {
		return nil
	}

	cacheReadRate, ok := parsePricingRate(rates["cache_read"])
	if !ok {
		cacheReadRate = inputRate
	}
	cacheWriteRate, ok := parsePricingRate(rates["cache_write"])
	if !ok {
		cacheWriteRate = inputRate
	}
	reasoningRate, ok := parsePricingRate(rates["reasoning"])
	if !ok {
		reasoningRate = outputRate
	}

	uncached := usage.UncachedInputTokens()
	cached := usage.CacheReadTokens
	written := usage.CacheWriteTokens
	reasoning := usage.ReasoningTokens
	var plainOutput uint64
	if usage.OutputTokens > reasoning {
		plainOutput = usage.OutputTokens - reasoning
	}

	totalUSDPerMillion := float64(uncached)*inputRate +
		float64(cached)*cacheReadRate +
		float64(written)*cacheWriteRate +
		float64(plainOutput)*outputRate +
		float64(reasoning)*reasoningRate

	// Models.dev publishes USD per million tokens. One USD is one billion nanodollars.
	nano := int64(math.Round(totalUSDPerMillion * 1000))
	return &nano
}

func lookupModelRates(catalog map[string]map[string]map[string]any, provider, modelName string) map[string]any {
	if catalog == nil {
		return nil
	}
	modelsMap, ok := catalog[provider]
	if !ok {
		return nil
	}
	return modelsMap[modelName]
}

func (p *ModelsDevPricing) catalog(ctx context.Context) map[string]map[string]map[string]any {
	if p == nil {
		return nil
	}
	if p.CatalogOverride != nil {
		return p.CatalogOverride
	}

	p.mu.Lock()
	if p.inMemCached != nil {
		cached := p.inMemCached
		p.mu.Unlock()
		return cached
	}
	p.mu.Unlock()

	if cached, ok, err := cache.Get[map[string]map[string]map[string]any](ctx, modelsDevCacheKey); err == nil && ok {
		p.mu.Lock()
		p.inMemCached = cached
		p.mu.Unlock()
		return cached
	}

	fetched := p.fetchCatalog(ctx)
	ttl := 12 * time.Hour
	if len(fetched) == 0 {
		ttl = 5 * time.Minute
	}
	_ = cache.Put(ctx, modelsDevCacheKey, fetched, ttl)

	p.mu.Lock()
	p.inMemCached = fetched
	p.mu.Unlock()
	return fetched
}

func (p *ModelsDevPricing) fetchCatalog(ctx context.Context) map[string]map[string]map[string]any {
	out := map[string]map[string]map[string]any{}
	client := p.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 4 * time.Second}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ModelsDevURL, nil)
	if err != nil {
		return out
	}
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return out
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return out
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return out
	}

	var data map[string]any
	if err := json.Unmarshal(body, &data); err != nil {
		return out
	}

	providers := []string{"openai", "anthropic", "google", "xai", "elevenlabs", "laravel-cloud"}
	for _, prov := range providers {
		def, ok := data[prov].(map[string]any)
		if !ok {
			continue
		}
		modelsMap, ok := def["models"].(map[string]any)
		if !ok {
			continue
		}
		for modelID, meta := range modelsMap {
			metaMap, ok := meta.(map[string]any)
			if !ok {
				continue
			}
			costMap, ok := metaMap["cost"].(map[string]any)
			if !ok {
				continue
			}
			if out[prov] == nil {
				out[prov] = map[string]map[string]any{}
			}
			out[prov][modelID] = costMap
		}
	}

	return out
}

func (p *ModelsDevPricing) forContext(rates map[string]any, tokens int64) map[string]any {
	merged := make(map[string]any, len(rates))
	for k, v := range rates {
		merged[k] = v
	}

	var match map[string]any
	var threshold int64 = -1

	if tiers, ok := rates["tiers"].([]any); ok {
		for _, item := range tiers {
			tierMap, ok := item.(map[string]any)
			if !ok {
				continue
			}
			tierSpec, ok := tierMap["tier"].(map[string]any)
			if !ok {
				continue
			}
			tierType, _ := tierSpec["type"].(string)
			size, okSize := toInt64(tierSpec["size"])
			if tierType == "context" && okSize && tokens > size && size > threshold {
				threshold = size
				match = tierMap
			}
		}
	} else if tokens > 200_000 {
		if over, ok := rates["context_over_200k"].(map[string]any); ok {
			match = over
		}
	}

	for _, field := range []string{"input", "output", "cache_read", "cache_write", "reasoning", "input_audio"} {
		if val, exists := match[field]; exists {
			merged[field] = val
		}
	}
	return merged
}

func parsePricingRate(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		if n >= 0 {
			return n, true
		}
	case int:
		if n >= 0 {
			return float64(n), true
		}
	case int64:
		if n >= 0 {
			return float64(n), true
		}
	}
	return 0, false
}

// AiUsage records AI usage events into ai_usage_events and builds usage reports.
type AiUsage struct{}

// NewAiUsage returns a default AiUsage service.
func NewAiUsage() *AiUsage {
	return &AiUsage{}
}

// Record inserts an AI usage event idempotently (ignoring duplicate event IDs).
func (u *AiUsage) Record(ctx context.Context, event models.AiUsageEvent) error {
	if event.ID == "" {
		return nil
	}
	if event.Channel == "" {
		event.Channel = "unknown"
	}
	if key, ok := ctx.Value(voiceNoteKey{}).(string); ok && event.Channel == "whatsapp" {
		event.VoiceNoteID = &key
	}
	if event.OccurredAt.IsZero() {
		event.OccurredAt = date.Now(ctx).UTC()
	}

	_, err := db.Table(aiUsageEventsTable).InsertOrIgnore(ctx, db.Values{
		"id":                       event.ID,
		"voice_note_id":            event.VoiceNoteID,
		"user_id":                  event.UserID,
		"family_id":                event.FamilyID,
		"occurred_at":              event.OccurredAt,
		"kind":                     event.Kind,
		"channel":                  event.Channel,
		"failed":                   event.Failed,
		"provider":                 event.Provider,
		"model":                    event.ModelName,
		"tool":                     event.Tool,
		"input_tokens":             event.InputTokens,
		"output_tokens":            event.OutputTokens,
		"cache_read_input_tokens":  event.CacheReadInputTokens,
		"cache_write_input_tokens": event.CacheWriteInputTokens,
		"reasoning_tokens":         event.ReasoningTokens,
		"audio_milliseconds":       event.AudioMilliseconds,
		"latency_milliseconds":     event.LatencyMilliseconds,
		"estimated_nano_usd":       event.EstimatedNanoUSD,
	})
	return err
}

// Default pricing and usage instances used by the exported event listeners.
var (
	DefaultPricing = NewModelsDevPricing()
	DefaultUsage   = NewAiUsage()
)

func usageEventHash(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, ":")))
	return hex.EncodeToString(sum[:])
}

func optionalPositiveInt64(v uint64) *int64 {
	if v == 0 {
		return nil
	}
	n := int64(v)
	return &n
}

func transcriptionDurationCost(provider, model string, milliseconds int64) *int64 {
	// OpenAI lists GPT-Transcribe at $0.0045/minute. https://developers.openai.com/api/docs/models/gpt-transcribe
	const nanoUSDPerMS = 4_500_000 / 60_000
	if provider != "openai" || model != "gpt-transcribe" || milliseconds <= 0 || milliseconds > math.MaxInt64/nanoUSDPerMS {
		return nil
	}
	cost := milliseconds * nanoUSDPerMS
	return &cost
}

func recordModelUsageEvent(ctx context.Context, id, kind string, failed bool, provider, modelName string, usage *ai.Usage, audioSeconds *float64, latency time.Duration, pricing *ModelsDevPricing, store *AiUsage) {
	actor, ok := resolveUsageActor(ctx)
	if !ok {
		return
	}

	uid := actor.UserID
	var provPtr, modelPtr *string
	if provider != "" {
		provPtr = &provider
	}
	if modelName != "" {
		modelPtr = &modelName
	}

	ev := models.AiUsageEvent{
		Channel:    actor.Channel,
		ID:         id,
		UserID:     &uid,
		FamilyID:   actor.FamilyID,
		OccurredAt: date.Now(ctx).UTC(),
		Kind:       kind,
		Failed:     failed,
		Provider:   provPtr,
		ModelName:  modelPtr,
	}

	if latency > 0 {
		ms := latency.Milliseconds()
		ev.LatencyMilliseconds = &ms
	}
	if audioSeconds != nil {
		if ms := math.Round(*audioSeconds * 1000); ms > 0 && ms < math.MaxInt64 {
			ev.AudioMilliseconds = new(int64(ms))
		}
	}
	if usage != nil {
		ev.InputTokens = int64(usage.InputTokens)
		ev.OutputTokens = int64(usage.OutputTokens)
		ev.CacheReadInputTokens = optionalPositiveInt64(usage.CacheReadTokens)
		ev.CacheWriteInputTokens = optionalPositiveInt64(usage.CacheWriteTokens)
		ev.ReasoningTokens = optionalPositiveInt64(usage.ReasoningTokens)
		if kind == "transcription" && !failed && usage.TotalTokens() == 0 && ev.AudioMilliseconds != nil {
			ev.EstimatedNanoUSD = transcriptionDurationCost(provider, modelName, *ev.AudioMilliseconds)
		} else if pricing != nil {
			ev.EstimatedNanoUSD = pricing.EstimateNanoUSD(ctx, provider, modelName, modelName, *usage, kind == "transcription")
		}
	}

	if err := store.Record(ctx, ev); err != nil {
		slog.WarnContext(ctx, "Could not record AI usage", "error", err)
	}
}

func recordToolUsageEvent(ctx context.Context, invocationID, callID, toolName string, failed bool, latency time.Duration, store *AiUsage) {
	actor, ok := resolveUsageActor(ctx)
	if !ok {
		return
	}
	uid := actor.UserID
	ms := latency.Milliseconds()
	ev := models.AiUsageEvent{
		Channel:             actor.Channel,
		ID:                  usageEventHash(invocationID, "tool", callID),
		UserID:              &uid,
		FamilyID:            actor.FamilyID,
		OccurredAt:          date.Now(ctx).UTC(),
		Kind:                "tool",
		Failed:              failed,
		Tool:                &toolName,
		LatencyMilliseconds: &ms,
	}
	if err := store.Record(ctx, ev); err != nil {
		slog.WarnContext(ctx, "Could not record AI tool usage", "error", err)
	}
}

// RecordStepUsage records model token usage and latency after each FamilyFund
// agent step completes.
func RecordStepUsage(ctx context.Context, ev ai.StepFinished) error {
	if !IsFamilyAgent(ev.Agent) {
		return nil
	}
	u := ev.Usage
	recordModelUsageEvent(
		ctx,
		usageEventHash(ev.InvocationID, "model", fmt.Sprintf("%d", ev.StepNumber)),
		"model",
		false,
		ev.Provider,
		ev.Model,
		&u,
		nil,
		ev.Duration,
		DefaultPricing,
		DefaultUsage,
	)
	return nil
}

// RecordPromptFailureUsage records failed FamilyFund agent runs.
func RecordPromptFailureUsage(ctx context.Context, ev ai.PromptFailed) error {
	if !IsFamilyAgent(ev.Agent) {
		return nil
	}
	recordModelUsageEvent(
		ctx,
		usageEventHash(ev.InvocationID, "model", fmt.Sprintf("failed-%d", ev.Steps+1)),
		"model",
		true,
		ev.Provider,
		ev.Model,
		nil,
		nil,
		ev.Duration,
		DefaultPricing,
		DefaultUsage,
	)
	return nil
}

// RecordToolUsage records successful FamilyFund tool calls.
func RecordToolUsage(ctx context.Context, ev ai.ToolCalled) error {
	if !IsFamilyAgent(ev.Agent) {
		return nil
	}
	recordToolUsageEvent(ctx, ev.InvocationID, ev.CallID, ev.Tool, false, ev.Duration, DefaultUsage)
	return nil
}

// RecordToolFailureUsage records failed FamilyFund tool calls.
func RecordToolFailureUsage(ctx context.Context, ev ai.ToolFailed) error {
	if !IsFamilyAgent(ev.Agent) {
		return nil
	}
	recordToolUsageEvent(ctx, ev.InvocationID, ev.CallID, ev.Tool, true, ev.Duration, DefaultUsage)
	return nil
}

// RecordTranscriptionUsage records audio transcription usage and cost.
func RecordTranscriptionUsage(ctx context.Context, ev ai.TranscriptionGenerated) error {
	u := ev.Usage.Usage
	// Transcription events have no SDK invocation ID. Different recordings can share a timestamp.
	id := usageEventHash("transcription", uuid.New().String())
	recordModelUsageEvent(
		ctx,
		id,
		"transcription",
		false,
		ev.Provider,
		ev.Model,
		&u,
		ev.Usage.AudioSeconds,
		ev.Duration,
		DefaultPricing,
		DefaultUsage,
	)
	return nil
}

func RecordTranscriptionFailureUsage(ctx context.Context, ev ai.TranscriptionFailed) error {
	id := usageEventHash("transcription-failed", uuid.New().String())
	recordModelUsageEvent(ctx, id, "transcription", true, ev.Provider, ev.Model, nil, nil, ev.Duration, nil, DefaultUsage)
	return nil
}

// Correlate a voice decision with its usage event without logging the provider message ID.
func WhatsAppSpeechEventID(messageID string) string {
	return usageEventHash("whatsapp-speech", messageID)
}

// A local summary has no provider charge and does not use another plan request.
func RecordWhatsAppSpeech(ctx context.Context, member *WhatsAppMember, messageID, modelName string, elapsed time.Duration, failed bool) {
	provider := "local"
	cost, latency := int64(0), elapsed.Milliseconds()
	ev := models.AiUsageEvent{
		ID: WhatsAppSpeechEventID(messageID), Channel: "whatsapp", Kind: "speech",
		Provider: &provider, UserID: &member.UserID, FamilyID: &member.FamilyID,
		EstimatedNanoUSD: &cost, LatencyMilliseconds: &latency, Failed: failed,
	}
	if modelName != "" {
		ev.ModelName = &modelName
	}
	if err := DefaultUsage.Record(ctx, ev); err != nil {
		slog.WarnContext(ctx, "Could not record speech usage", "error", err)
	}
}

// UsageListeners returns the slice of laravel.Listener registrations to append
// to listeners.All in listeners/listeners.go.
func UsageListeners() []laravel.Listener {
	return []laravel.Listener{
		laravel.Listen(RecordStepUsage),
		laravel.Listen(RecordPromptFailureUsage),
		laravel.Listen(RecordToolUsage),
		laravel.Listen(RecordToolFailureUsage),
		laravel.Listen(RecordTranscriptionUsage),
		laravel.Listen(RecordTranscriptionFailureUsage),
	}
}
