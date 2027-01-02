package migrations

import (
	"context"
	"math"

	"go.laravel.com/db"
)

func backfillGptTranscribeCostEstimates(ctx context.Context) error {
	// Freeze the historical $0.0045/minute rate even if live pricing changes.
	const nanoUSDPerMS = 4_500_000 / 60_000
	_, err := db.Table("ai_usage_events").
		WhereEq("kind", "transcription").WhereEq("failed", false).
		WhereEq("provider", "openai").WhereEq("model", "gpt-transcribe").
		WhereEq("input_tokens", 0).WhereEq("output_tokens", 0).
		WhereGt("audio_milliseconds", 0).WhereLe("audio_milliseconds", math.MaxInt64/nanoUSDPerMS).
		WhereNull("estimated_nano_usd").
		Update(ctx, db.Values{"estimated_nano_usd": db.Raw("audio_milliseconds * ?", nanoUSDPerMS)})
	return err
}
