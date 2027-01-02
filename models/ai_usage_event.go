package models

import (
	"time"

	"go.laravel.com/model"
)

type AiUsageEvent struct {
	model.Model

	ID                    string    `json:"id" db:"id"`
	VoiceNoteID           *string   `json:"-" db:"voice_note_id"`
	UserID                *int64    `json:"user_id" db:"user_id"`
	FamilyID              *int64    `json:"family_id" db:"family_id"`
	OccurredAt            time.Time `json:"occurred_at" db:"occurred_at"`
	Channel               string    `json:"channel" db:"channel,default"`
	Kind                  string    `json:"kind" db:"kind"`
	Failed                bool      `json:"failed" db:"failed,default"`
	Provider              *string   `json:"provider" db:"provider"`
	ModelName             *string   `json:"model" db:"model"`
	Tool                  *string   `json:"tool" db:"tool"`
	InputTokens           int64     `json:"input_tokens" db:"input_tokens,default"`
	OutputTokens          int64     `json:"output_tokens" db:"output_tokens,default"`
	CacheReadInputTokens  *int64    `json:"cache_read_input_tokens" db:"cache_read_input_tokens"`
	CacheWriteInputTokens *int64    `json:"cache_write_input_tokens" db:"cache_write_input_tokens"`
	ReasoningTokens       *int64    `json:"reasoning_tokens" db:"reasoning_tokens"`
	AudioMilliseconds     *int64    `json:"audio_milliseconds" db:"audio_milliseconds"`
	LatencyMilliseconds   *int64    `json:"latency_milliseconds" db:"latency_milliseconds"`
	EstimatedNanoUSD      *int64    `json:"estimated_nano_usd" db:"estimated_nano_usd"`
}

func (AiUsageEvent) TableName() string {
	return "ai_usage_events"
}
