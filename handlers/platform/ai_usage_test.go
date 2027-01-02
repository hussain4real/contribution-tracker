package platform_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/db"
	"go.laravel.com/webtest"

	"app/agents"
	"app/enums"
	"app/models"
)

func TestAiUsagePricesWhatsAppTranscriptionByAudioDuration(t *testing.T) {
	c := newPlatformClient(t)
	admin := seedUser(t, c, "Admin", "admin@example.test", enums.RoleAdmin, true)
	family := seedFamily(t, c, "Sample Family", "sample", &admin, nil)
	ctx := agents.WithWhatsAppUsage(c.Context(), &agents.WhatsAppMember{
		FamilyMembership: &models.FamilyMembership{UserID: admin.ID, FamilyID: family.ID},
	})
	for _, tc := range []struct {
		provider, model string
		seconds         *float64
	}{
		{"openai", "gpt-transcribe", new(5.0)},
		{"openai", "gpt-transcribe", new(1.2404)},
		{"openai", "gpt-transcribe", new(0.0)},
		{"openai", "gpt-transcribe", nil},
		{"openai", "gpt-4o-transcribe", new(5.0)},
		{"custom", "gpt-transcribe", new(5.0)},
	} {
		if err := agents.RecordTranscriptionUsage(ctx, ai.TranscriptionGenerated{
			Provider: tc.provider, Model: tc.model, Duration: 800 * time.Millisecond,
			Usage: ai.TranscriptionUsage{AudioSeconds: tc.seconds},
		}); err != nil {
			t.Fatal(err)
		}
	}

	browser := c.NewBrowser().ActingAs(&admin)
	base := "/platform/ai-usage?channel=whatsapp&kind=transcription&group=model&sort=cost"
	browser.Get(base + "&pricing=priced").AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Equals("totals.requests", 2).Equals("totals.total_tokens", 0).
			Equals("totals.audio_milliseconds", 6240).Equals("totals.unpriced_calls", 0).
			Equals("totals.estimated_usd", "$0.000468").Equals("report.groups.0.stats.estimated_nano_usd", 468_000).
			Equals("events.total", 2).Equals("events.data.0.audio_milliseconds", 5000).
			Equals("events.data.0.estimated_usd", "$0.000375").Equals("events.data.1.estimated_usd", "$0.000093").Etc()
	})
	browser.Get(base + "&pricing=unpriced").AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Equals("totals.unpriced_calls", 4).Equals("events.total", 4).Equals("events.data.0.estimated_usd", "—").Etc()
	})
}

func TestAiUsageFiltersApplyToEverySection(t *testing.T) {
	c := newPlatformClient(t)
	admin := seedUser(t, c, "Platform Admin", "platform@example.test", enums.RoleAdmin, true)
	user := seedUser(t, c, "Jamie Example", "jamie@example.test", enums.RoleAdmin, false)
	family := seedFamily(t, c, "Sample Family", "sample", &user, nil)
	c.NewBrowser().ActingAs(&user).Get("/platform/ai-usage").AssertForbidden()

	day := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	for i, channel := range []string{"whatsapp", "app", "whatsapp", "whatsapp", "whatsapp", "whatsapp", "whatsapp", "whatsapp", "whatsapp", ""} {
		row := db.Values{
			"id": fmt.Sprintf("event-%d", i), "user_id": user.ID, "family_id": family.ID,
			"occurred_at": day.Add(24*time.Hour - time.Second), "kind": "model", "provider": "openai", "model": "example-model",
			"input_tokens": 160, "output_tokens": 40, "reasoning_tokens": 20, "cache_read_input_tokens": 60, "cache_write_input_tokens": 25,
			"estimated_nano_usd": 500_000, "latency_milliseconds": 850,
		}
		if channel != "" {
			row["channel"] = channel
		}
		switch i {
		case 2:
			row["failed"], row["estimated_nano_usd"] = true, nil
		case 3:
			row["input_tokens"] = 161
		case 4:
			row["input_tokens"] = 159
		case 5:
			row["model"] = "other-model"
		case 6:
			row["occurred_at"] = day.Add(24 * time.Hour)
		case 7:
			row["user_id"] = admin.ID
		case 8:
			row["kind"], row["tool"], row["model"], row["provider"], row["estimated_nano_usd"] = "tool", "find_balance", nil, nil, nil
		}
		if err := db.Table("ai_usage_events").Insert(c.Context(), row); err != nil {
			t.Fatal(err)
		}
	}
	browser := c.NewBrowser().ActingAs(&admin)
	base := "/platform/ai-usage?since=2026-12-31&until=2026-12-31"
	filters := "&channel=whatsapp&person=jAmIe&family_name=sampLE&status=success&provider=openai&model=example-model&kind=model&min_tokens=200&max_tokens=200&pricing=priced"
	for group, label := range map[string]string{"channel": "whatsapp", "user": user.Name, "family": family.Name, "provider": "openai", "model": "example-model", "kind": "model"} {
		t.Run(group, func(t *testing.T) {
			browser.Get(base + filters + "&group=" + group + "&sort=cost").AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
				p.Equals("filters.channel", "whatsapp").Equals("filters.until", "2026-12-31").
					Equals("totals.requests", 1).Equals("totals.total_tokens", 200).
					Equals("totals.people", 1).Equals("totals.families", 1).
					Equals("totals.input_tokens", 160).Equals("totals.output_tokens", 40).Equals("totals.avg_latency_ms", 850).
					Equals("totals.reasoning_tokens", 20).Equals("totals.cache_read_tokens", 60).Equals("totals.cache_write_tokens", 25).
					Equals("totals.estimated_usd", "$0.000500").Equals("events.total", 1).Count("report.groups", 1).
					Equals("report.groups.0.label", label).Equals("report.groups.0.stats.total_tokens", 200).
					Equals("events.data.0.id", "event-0").Equals("events.data.0.user_name", user.Name).
					Equals("events.data.0.channel", "whatsapp").Equals("events.data.0.reasoning_tokens", 20).
					Missing("events.data.0.prompt").Missing("events.data.0.email").Missing("events.data.0.transcript").Etc()
			})
		})
	}
	for _, tc := range []struct{ query, id string }{
		{"&status=failed&pricing=unpriced&sort=latency", "event-2"},
		{"&group=tool&kind=tool&tool=find_balance", "event-8"},
		{"&channel=unknown", "event-9"},
		{"&channel=app", "event-1"},
		{"&sort=tokens&min_tokens=201", "event-3"},
		{fmt.Sprintf("&user_id=%d&family_id=%d", admin.ID, family.ID), "event-7"},
	} {
		browser.Get(base + tc.query).AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
			p.Equals("totals.requests", 1).Equals("events.total", 1).Equals("events.data.0.id", tc.id).Etc()
		})
	}
	browser.Get(base + "&provider=nonexistent").AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Equals("totals.requests", 0).Equals("totals.total_tokens", 0).Count("report.groups", 0).Equals("events.total", 0).Etc()
	})
}

func TestAiUsageActivityAndBreakdownPaginateIndependently(t *testing.T) {
	c := newPlatformClient(t)
	admin := seedUser(t, c, "Admin", "admin@example.test", enums.RoleAdmin, true)
	for i := 0; i <= agents.UsagePageSize; i++ {
		row := db.Values{"id": fmt.Sprintf("sample-%02d", i), "user_id": admin.ID, "occurred_at": time.Now().UTC(),
			"channel": "whatsapp", "kind": "model", "model": fmt.Sprintf("model-%02d", i), "input_tokens": i}
		if err := db.Table("ai_usage_events").Insert(c.Context(), row); err != nil {
			t.Fatal(err)
		}
	}
	browser := c.NewBrowser().ActingAs(&admin)
	base := "/platform/ai-usage?channel=whatsapp&group=model&sort=tokens&group_page=2"
	response := browser.Get(base).AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Count("report.groups", 1).Equals("report.groups.0.label", "model-00").
			Equals("events.current_page", 1).Count("events.data", agents.UsagePageSize).
			Equals("events.data.0.input_tokens", agents.UsagePageSize).Etc()
	})
	for _, part := range []string{"group_page=2", "channel=whatsapp", "sort=tokens"} {
		if !strings.Contains(response.Body, part) {
			t.Fatalf("missing %q in pagination", part)
		}
	}
	browser.Get(base + "&page=2").AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Count("report.groups", 1).Equals("events.current_page", 2).Count("events.data", 1).
			Equals("events.data.0.input_tokens", 0).Equals("events.total", agents.UsagePageSize+1).Etc()
	})
}

func TestAiUsageSortsZeroBeforeMissingCostAndLatency(t *testing.T) {
	c := newPlatformClient(t)
	admin := seedUser(t, c, "Admin", "admin@example.test", enums.RoleAdmin, true)
	for _, item := range []struct {
		name          string
		cost, latency any
	}{
		{"missing", nil, nil},
		{"slow", 0, 1200},
		{"expensive", 750000, 0},
	} {
		if err := db.Table("ai_usage_events").Insert(c.Context(), db.Values{
			"id": item.name, "user_id": admin.ID, "occurred_at": time.Now().UTC(),
			"kind": "model", "model": item.name, "estimated_nano_usd": item.cost, "latency_milliseconds": item.latency,
		}); err != nil {
			t.Fatal(err)
		}
	}
	browser := c.NewBrowser().ActingAs(&admin)
	for order, expected := range map[string][]string{
		"cost":    {"expensive", "slow", "missing"},
		"latency": {"slow", "expensive", "missing"},
	} {
		browser.Get("/platform/ai-usage?group=model&sort=" + order).AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
			for i, name := range expected {
				p.Equals(fmt.Sprintf("report.groups.%d.label", i), name).
					Equals(fmt.Sprintf("events.data.%d.model", i), name)
			}
			p.Etc()
		})
	}
}

func TestAiUsageGroupsWholeWhatsAppVoiceNotes(t *testing.T) {
	c := newPlatformClient(t)
	admin := seedUser(t, c, "Admin", "admin@example.test", enums.RoleAdmin, true)
	user := seedUser(t, c, "Jamie", "jamie@example.test", enums.RoleMember, false)
	family := seedFamily(t, c, "Example Family", "example", &user, nil)
	const base = "/platform/ai-usage?view=voice&since=2027-01-02&until=2027-01-02"
	c.NewBrowser().ActingAs(&user).Get(base).AssertForbidden()

	// Concurrent notes by the same person. The first starts just before midnight.
	start := time.Date(2027, 1, 1, 23, 59, 59, 0, time.UTC)
	for _, row := range []struct {
		id, note, channel, kind, model string
		second, tokens                 int
		cost                           *int64
		failed                         bool
	}{
		{"a1", "a", "whatsapp", "transcription", "gpt-transcribe", 0, 0, new(int64(450_000)), false},
		{"b1", "b", "whatsapp", "transcription", "gpt-transcribe", 1, 0, new(int64(375_000)), false},
		{"b2", "b", "whatsapp", "model", "other", 2, 3000, nil, true},
		{"a2", "a", "whatsapp", "model", "astra", 2, 2318, new(int64(19_792_000)), false},
		{"a3", "a", "whatsapp", "speech", "local-voice", 3, 0, new(int64(0)), false},
		{"c1", "c", "whatsapp", "transcription", "gpt-transcribe", 4, 0, nil, true},
		{"typed", "", "whatsapp", "model", "text-only", 2, 60, new(int64(1200)), false},
		{"legacy", "", "whatsapp", "transcription", "gpt-transcribe", 1, 0, new(int64(3000)), false},
		{"app", "", "app", "transcription", "gpt-transcribe", 1, 0, new(int64(3000)), false},
	} {
		event := db.Values{
			"id": row.id, "channel": row.channel, "user_id": user.ID, "family_id": family.ID,
			"occurred_at": start.Add(time.Duration(row.second) * time.Second), "kind": row.kind, "model": row.model,
			"input_tokens": row.tokens, "estimated_nano_usd": row.cost, "failed": row.failed,
		}
		if row.note != "" {
			event["voice_note_id"] = agents.WhatsAppSpeechEventID(row.note)
		}
		if err := db.Table("ai_usage_events").Insert(c.Context(), event); err != nil {
			t.Fatal(err)
		}
	}

	browser := c.NewBrowser().ActingAs(&admin)
	browser.Get(base).AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Count("options.model", 4).Equals("voiceNotes.data.0.steps.0.id", "c1").
			Equals("voiceNotes.data.1.steps.0.id", "b1").Equals("voiceNotes.data.2.steps.0.id", "a1").Etc()
	})
	browser.Get(base + "&sort=cost").AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Equals("filters.channel", "whatsapp").Equals("filters.view", "voice").
			Equals("totals.requests", 6).Equals("totals.estimated_usd", "$0.020617").Equals("totals.unpriced_calls", 2).
			Equals("voiceNotes.total", 3).Equals("voiceNotes.data.0.estimated_usd", "$0.020242").
			Equals("voiceNotes.data.0.total_tokens", 2318).Equals("voiceNotes.data.0.unpriced_calls", 0).
			Count("voiceNotes.data.0.steps", 3).Equals("voiceNotes.data.0.steps.0.id", "a1").
			Equals("voiceNotes.data.0.steps.0.estimated_usd", "$0.000450").
			Equals("voiceNotes.data.0.steps.1.user_name", user.Name).Equals("voiceNotes.data.0.steps.1.family_name", family.Name).
			Equals("voiceNotes.data.0.steps.1.estimated_usd", "$0.019792").Equals("voiceNotes.data.0.steps.2.estimated_usd", "$0.00").
			Equals("voiceNotes.data.1.estimated_usd", "$0.000375").Equals("voiceNotes.data.1.unpriced_calls", 1).
			Equals("voiceNotes.data.1.failed_calls", 1).Equals("voiceNotes.data.1.speech_replies", 0).
			Equals("voiceNotes.data.2.estimated_usd", "—").Equals("voiceNotes.data.2.unpriced_calls", 1).
			Missing("voiceNotes.data.0.steps.0.voice_note_id").Missing("voiceNotes.data.0.steps.0.transcript").
			Missing("voiceNotes.data.0.steps.0.wa_message_id").Missing("events").Etc()
	})
	browser.Get(base + "&model=astra&kind=model&person=jam&family_name=example").AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Equals("voiceNotes.total", 1).Equals("totals.requests", 3).Equals("totals.estimated_usd", "$0.020242").
			Count("voiceNotes.data.0.steps", 3).Etc()
	})
	browser.Get(base + "&status=failed&pricing=unpriced&sort=tokens").AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Equals("voiceNotes.total", 2).Equals("totals.requests", 3).Equals("voiceNotes.data.0.total_tokens", 3000).
			Equals("voiceNotes.data.0.steps.0.id", "b1").Etc()
	})
	browser.Get(base + "&person=no-match").AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Equals("voiceNotes.total", 0).Count("voiceNotes.data", 0).Equals("totals.requests", 0).Etc()
	})
	browser.Get("/platform/ai-usage?since=2027-01-01&until=2027-01-02").AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Equals("events.total", 9).Equals("totals.requests", 9).Missing("voiceNotes").Etc()
	})
}

func TestAiUsagePaginatesWholeVoiceNotesWithMultipleModelCalls(t *testing.T) {
	c := newPlatformClient(t)
	admin := seedUser(t, c, "Admin", "admin@example.test", enums.RoleAdmin, true)
	now := c.Now().UTC()
	for i := 0; i <= agents.UsagePageSize; i++ {
		for j, kind := range []string{"transcription", "model", "tool", "model"} {
			row := db.Values{"id": fmt.Sprintf("call-%d-%d", i, j), "user_id": admin.ID, "occurred_at": now,
				"voice_note_id": fmt.Sprintf("note-%03d", i), "channel": "whatsapp", "kind": kind}
			if kind != "tool" {
				row["estimated_nano_usd"] = 1000
			}
			if err := db.Table("ai_usage_events").Insert(c.Context(), row); err != nil {
				t.Fatal(err)
			}
		}
	}
	browser := c.NewBrowser().ActingAs(&admin)
	const base = "/platform/ai-usage?view=voice&kind=tool"
	browser.Get(base).AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Equals("voiceNotes.total", agents.UsagePageSize+1).Equals("voiceNotes.last_page", 2).
			Count("voiceNotes.data", agents.UsagePageSize).Count("voiceNotes.data.0.steps", 4).
			Equals("voiceNotes.data.0.steps.0.id", "call-0-0").Equals("voiceNotes.data.0.estimated_usd", "$0.000003").
			Equals("voiceNotes.data.0.unpriced_calls", 0).Etc()
	})
	browser.Get(base + "&page=2").AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Count("voiceNotes.data", 1).Count("voiceNotes.data.0.steps", 4).
			Equals("voiceNotes.data.0.steps.0.id", fmt.Sprintf("call-%d-0", agents.UsagePageSize)).Etc()
	})
}
