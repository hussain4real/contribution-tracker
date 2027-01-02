package feature_test

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/aitest"
	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/agents"
	"app/enums"
	"app/jobs"
	"app/models"
	"app/plans"
	"app/services"
	"app/whatsapp/assistant"
)

// Synthetic "What do I owe?" generated with deployment/voice/speak.py, compressed at 16 kbps.
//
//go:embed testdata/voice-note.ogg
var voiceNote []byte

// The same synthetic question padded to two seconds, muxed with libogg as
// one 20 ms packet per page, start timestamps and no end-of-stream marker.
//
//go:embed testdata/android-voice-note.ogg
var androidVoiceNote []byte

func (f assistantFixture) note() map[string]any {
	sum := sha256.Sum256(voiceNote)
	return map[string]any{
		"id": nextSeq("note"), "from": waPhone, "type": "audio", "timestamp": strconv.FormatInt(f.client.Now().Unix(), 10),
		"audio": map[string]any{"id": "876", "voice": true, "mime_type": "audio/ogg; codecs=opus", "sha256": base64.StdEncoding.EncodeToString(sum[:])},
	}
}

func (f assistantFixture) mockAudio(data []byte) {
	f.mockAudioSize(data, len(data))
}

func (f assistantFixture) mockAudioSize(data []byte, size any) {
	metadata := map[string]any{"id": "876", "mime_type": "audio/ogg", "url": "https://lookaside.fbsbx.com/audio", "file_size": size, "sha256": fmt.Sprintf("%x", sha256.Sum256(data))}
	f.api.Respond("graph.test/*/876?phone_number_id=456", httpclienttest.JSON(metadata)).
		Respond("lookaside.fbsbx.com/audio", httpclienttest.Status(200).WithBody(data)).PreventStrayRequests()
}

func TestWhatsAppVoiceAcceptsQuotedMediaSize(t *testing.T) {
	f := newAssistantFixture(t)
	f.connect(t)
	f.mockAudioSize(voiceNote, strconv.Itoa(len(voiceNote)))
	transcripts := aitest.FakeTranscriptions(f.client).Respond("What do I owe?").PreventStray()
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "balance"}))
	msg := f.note()
	requireWhatsAppText(t, f.incoming(t, waPhone, "456", msg), "No contributions scheduled")
	f.postWebhook(t, "456", msg)
	transcripts.AssertGeneratedTimes(1)
	f.ai.AssertPromptedCount(1)
	f.assertPrivateVoice(t)
}

func TestWhatsAppVoiceAndroidRecording(t *testing.T) {
	f := newAssistantFixture(t)
	f.connect(t)
	f.mockAudioSize(androidVoiceNote, strconv.Itoa(len(androidVoiceNote)))
	transcripts := aitest.FakeTranscriptions(f.client).Respond("What do I owe?").PreventStray()
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "balance"}))
	msg := f.note()
	sum := sha256.Sum256(androidVoiceNote)
	msg["audio"].(map[string]any)["sha256"] = base64.StdEncoding.EncodeToString(sum[:])
	requireWhatsAppText(t, f.incoming(t, waPhone, "456", msg), "No contributions scheduled")
	f.postWebhook(t, "456", msg)
	transcripts.AssertGeneratedTimes(1)
	transcripts.AssertGenerated(func(r aitest.RecordedTranscription) bool {
		b, err := base64.StdEncoding.DecodeString(r.Audio.Data)
		last := bytes.LastIndex(b, []byte("OggS"))
		return err == nil && r.Audio.MediaType == "audio/ogg" && last > 0 && len(b) >= last+27 &&
			b[last+5]&4 != 0 && binary.LittleEndian.Uint64(b[last+6:]) == 2*48000
	})
	f.ai.AssertPromptedCount(1)
	f.assertPrivateVoice(t)
}

func TestWhatsAppVoiceRequiresAnExactBoundedMediaSize(t *testing.T) {
	for _, size := range []any{nil, "", "-1", "0", "25.5", "1e4", "2097153", "9223372036854775808", "unknown"} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			f := newAssistantFixture(t)
			f.connect(t)
			f.mockAudioSize(voiceNote, size)
			transcripts := aitest.FakeTranscriptions(f.client).PreventStray()
			f.incoming(t, waPhone, "456", f.note())
			f.api.AssertNotSent(func(r *httpclienttest.Request) bool {
				return strings.Contains(r.URL, "lookaside.fbsbx.com")
			})
			transcripts.AssertNothingGenerated()
			f.ai.AssertNothingPrompted()
		})
	}

	f := newAssistantFixture(t)
	f.connect(t)
	f.mockAudioSize(voiceNote, strconv.Itoa(len(voiceNote)+1))
	transcripts := aitest.FakeTranscriptions(f.client).PreventStray()
	requireWhatsAppText(t, f.incoming(t, waPhone, "456", f.note()), "couldn’t download")
	transcripts.AssertNothingGenerated()
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppVoiceDownloadFailureIsPrivateAndDistinctFromLengthLimit(t *testing.T) {
	f := newAssistantFixture(t)
	f.connect(t)
	f.api.Respond("graph.test/*/876?phone_number_id=456", httpclienttest.Status(503).WithBody([]byte("private provider error"))).PreventStrayRequests()
	transcripts := aitest.FakeTranscriptions(f.client).PreventStray()
	msg := f.note()
	reply := f.incoming(t, waPhone, "456", msg)
	requireWhatsAppText(t, reply, "couldn’t download", "type your question")
	if strings.Contains(reply, "private provider error") || strings.Contains(reply, "60 seconds") {
		t.Fatal("provider details or misleading length warning in the reply")
	}
	f.postWebhook(t, "456", msg)
	f.api.AssertSentCount(3)
	transcripts.AssertNothingGenerated()
	f.ai.AssertNothingPrompted()
	f.assertPrivateVoice(t)
}

func (f assistantFixture) recordSpeech(t *testing.T, answer httpclienttest.Answer) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	// Exercise the production stdin/stdout boundary without loading a voice model in CI.
	for path, data := range map[string][]byte{
		"bin/python": []byte("#!/bin/sh\nset -eu\ntest -z \"${WHATSAPP_ACCESS_TOKEN:-}\"\n/bin/cat > summary\n/bin/cat speak.py\n"),
		"speak.py":   voiceNote,
		"model.txt":  []byte("synthetic-voice\n"),
	} {
		if err := os.WriteFile(filepath.Join(dir, path), data, 0700); err != nil {
			t.Fatal(err)
		}
	}
	services.From(f.client.Context()).Config.WhatsAppVoiceDirectory = dir
	f.api.Respond("graph.test/*/456/media", answer)
	return filepath.Join(dir, "summary")
}

func (f assistantFixture) spoken(t *testing.T, enabled bool) {
	t.Helper()
	action := "disable_spoken_replies"
	if enabled {
		action = "enable_spoken_replies"
	}
	f.client.ActingAs(&f.user).PutJSON(waSettings, f.transactionSettings(t, action)).
		AssertOK().AssertHeaderContains("Cache-Control", "no-store").AssertJSONPath("spokenReplies", enabled)
	f.client.Travel(2 * time.Second)
}

func TestWhatsAppVoicePrivateTranscriptionAndDeduplication(t *testing.T) {
	if len(voiceNote) >= agents.MinTranscriptionAudioBytes {
		t.Fatal("exercise a short compressed question below the browser byte threshold")
	}
	f := newAssistantFixture(t)
	f.connect(t)
	f.mockAudio(voiceNote)
	transcripts := aitest.FakeTranscriptions(f.client).Respond("What do I owe?").PreventStray()
	createContribution(t, f.client, f.family, f.user, 2026, 3, 4000)
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "balance"}))
	msg := f.note()
	got := f.incoming(t, waPhone, "456", msg)
	requireWhatsAppText(t, got, "First Family", "Your contributions", "You have *NGN 4,000.00* left to pay.")
	f.postWebhook(t, "456", msg)
	f.api.AssertSentCount(4)
	transcripts.AssertGeneratedTimes(1)
	transcripts.AssertGenerated(func(r aitest.RecordedTranscription) bool {
		return r.Audio.MediaType == "audio/ogg" && r.Audio.Filename == "voice.ogg" && r.Language == ""
	})
	f.ai.AssertPromptedCount(1)
	for _, kind := range []string{"model", "transcription"} {
		f.client.AssertDatabaseHas("ai_usage_events", db.Values{
			"family_id": f.family.ID, "user_id": f.user.ID, "kind": kind, "channel": "whatsapp",
			"voice_note_id": agents.WhatsAppSpeechEventID(msg["id"].(string)),
		})
	}
	f.assertPrivateVoice(t)
}

func (f assistantFixture) assertPrivateVoice(t *testing.T) {
	t.Helper()
	rows, err := model.Query[models.WhatsAppMessage]().Get(f.client.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.Type != models.WhatsAppPrivate || row.From != nil || row.To != nil || row.Body != nil || row.Payload != nil || row.PendingReply != nil || row.UserID != nil {
			t.Fatal("voice message or reply exposed private content")
		}
	}
}

func captureSpeechSkips(t *testing.T) func(map[string]any, string) {
	t.Helper()
	previous := slog.Default()
	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return func(msg map[string]any, want string) {
		t.Helper()
		defer buf.Reset()
		var reasons []string
		for line := range strings.Lines(buf.String()) {
			var entry map[string]any
			if err := json.Unmarshal([]byte(line), &entry); err != nil {
				t.Fatal(err)
			}
			if entry["msg"] != "WhatsApp spoken reply skipped" {
				continue
			}
			// The three standard fields, a fixed reason, and a one-way event key only.
			if len(entry) != 5 || entry["speech_event_id"] != agents.WhatsAppSpeechEventID(msg["id"].(string)) {
				t.Fatal("unexpected private voice log fields or event key")
			}
			reasons = append(reasons, entry["reason"].(string))
		}
		if strings.Join(reasons, ",") != want {
			t.Fatalf("expected speech skip %q, got %v", want, reasons)
		}
	}
}

func TestWhatsAppVoiceOptionalAudioAfterPrivateText(t *testing.T) {
	f := newAssistantFixture(t)
	f.mockAudio(voiceNote)
	file := f.recordSpeech(t, httpclienttest.JSON(map[string]any{"id": "998"}))
	f.connect(t)
	c := f.client
	c.ActingAs(&f.user).GetJSON(waSettings).AssertJSONPath("spokenReplies", false).AssertJSONPath("speechAvailable", true)
	f.spoken(t, true)
	createContribution(t, c, f.family, f.user, 2026, 3, 4000)
	transcripts := aitest.FakeTranscriptions(c).Respond("Balance.").PreventStray()
	assertSkip := captureSpeechSkips(t)
	msg := f.note()
	f.postWebhook(t, "456", msg)
	f.postWebhook(t, "456", msg)
	f.api.AssertSentCount(6)
	calls := f.api.Recorded()
	text := calls[3].Request.Data()
	if text["to"] != waPhone || text["type"] != "text" {
		t.Fatal("missing private text answer")
	}
	upload := calls[4].Request
	if !upload.HasHeader("Authorization", "Bearer test-only") || !upload.HasFile("file", "reply.ogg") || upload.Files[0].ContentType != "audio/ogg" ||
		!bytes.Equal(upload.Files[0].Contents, voiceNote) || upload.Data()["messaging_product"] != "whatsapp" || upload.Data()["type"] != "audio/ogg" {
		t.Fatal("missing authenticated Ogg Opus upload")
	}
	out := calls[5].Request.Data()
	audio, ok := out["audio"].(map[string]any)
	if !ok || out["type"] != "audio" || out["to"] != waPhone || audio["id"] != "998" || audio["voice"] != true || len(audio) != 2 {
		t.Fatal("wrong private voice payload")
	}
	summary, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(summary), "4,000 naira") || strings.ContainsAny(string(summary), "*#/_") || strings.Contains(string(summary), f.family.Name) {
		t.Fatal("speech should only contain a spoken summary", string(summary), err)
	}
	c.AssertDatabaseCount("whatsapp_transaction_grants", 0)
	c.AssertDatabaseCount("ai_usage_events", 2)
	c.AssertDatabaseHas("ai_usage_events", db.Values{
		"family_id": f.family.ID, "user_id": f.user.ID, "kind": "speech", "channel": "whatsapp",
		"model": "synthetic-voice", "provider": "local", "estimated_nano_usd": 0, "failed": false,
	})
	if used, err := plans.MonthlyAIUsage(c.Context(), f.family.ID); err != nil || used != 1 {
		t.Fatalf("a spoken summary should not count twice towards the AI limit, used %d: %v", used, err)
	}
	transcripts.AssertGeneratedTimes(1)
	f.ai.AssertNothingPrompted()
	f.assertPrivateVoice(t)
	requireWhatsAppText(t, f.send(t, "BALANCE"), "NGN 4,000.00")
	assertSkip(msg, "")
	f.spoken(t, false)
	transcripts.Respond("Balance")
	msg = f.note()
	requireWhatsAppText(t, f.incoming(t, waPhone, "456", msg), "NGN 4,000.00")
	assertSkip(msg, "not_enabled")
	f.api.AssertSentCount(10)
}

func TestWhatsAppVoiceSpeaksChatAfterPrivateTextOnce(t *testing.T) {
	f := newAssistantFixture(t)
	f.connect(t)
	f.mockAudio(voiceNote)
	file := f.recordSpeech(t, httpclienttest.JSON(map[string]any{"id": "998"}))
	f.spoken(t, true)
	const reply = "🌱 *Start with a check-in.*\n\n• Ask everyone to share a small win. 🙌"
	chat := agents.WhatsAppQuestion{Intent: "chat", Reply: reply, Topic: "family_meeting"}
	f.ai.Respond(aitest.Structured(chat))
	transcripts := aitest.FakeTranscriptions(f.client).Respond("How can I make our family meetings welcoming?").PreventStray()
	msg := f.note()
	f.postWebhook(t, "456", msg)
	f.postWebhook(t, "456", msg)

	calls := f.api.Recorded()
	if len(calls) != 6 {
		t.Fatalf("expected private text, upload and one audio reply after download, got %d requests in total", len(calls))
	}
	text, audio := calls[3].Request.Data(), calls[5].Request.Data()
	note, _ := audio["audio"].(map[string]any)
	if text["to"] != waPhone || text["type"] != "text" || !calls[4].Request.HasFile("file", "reply.ogg") ||
		audio["to"] != waPhone || audio["type"] != "audio" || note["voice"] != true {
		t.Fatal("expected private text followed by one voice note")
	}
	requireWhatsAppText(t, text["text"].(map[string]any)["body"].(string), f.family.Name, reply)
	if data, err := os.ReadFile(file); err != nil || string(data) != "Start with a check-in. Ask everyone to share a small win." {
		t.Fatalf("unexpected spoken chat %q: %v", data, err)
	}
	transcripts.AssertGeneratedTimes(1)
	f.ai.AssertPromptedCount(1)
	f.client.AssertDatabaseCount("ai_usage_events", 3)
	for _, kind := range []string{"transcription", "model", "speech"} {
		f.client.AssertDatabaseHas("ai_usage_events", db.Values{
			"kind": kind, "voice_note_id": agents.WhatsAppSpeechEventID(msg["id"].(string)),
		})
	}
	f.client.AssertDatabaseHas("ai_usage_events", db.Values{
		"family_id": f.family.ID, "user_id": f.user.ID, "channel": "whatsapp", "kind": "speech",
		"provider": "local", "model": "synthetic-voice", "estimated_nano_usd": 0, "failed": false,
	})
	if used, err := plans.MonthlyAIUsage(f.client.Context(), f.family.ID); err != nil || used != 2 {
		t.Fatalf("only transcription and model should use AI allowance, got %d: %v", used, err)
	}
	f.assertPrivateVoice(t)

	// A typed follow-up can refer to the topic without getting a voice reply.
	f.ai.Respond(aitest.Structured(chat))
	requireWhatsAppText(t, f.send(t, "Can you rephrase that?"), reply)
	f.client.AssertDatabaseHas("ai_usage_events", db.Values{"kind": "model", "channel": "whatsapp", "voice_note_id": nil})
	f.ai.AssertPrompted(func(r aitest.RecordedRequest) bool {
		return r.LastUserText() == "Can you rephrase that?" && strings.Contains(r.Request.Instructions, "Previous conversation topic: family_meeting")
	})
	f.spoken(t, false)
	transcripts.Respond("How should we start the meeting?")
	f.ai.Respond(aitest.Structured(chat))
	next := f.note()
	requireWhatsAppText(t, f.incoming(t, waPhone, "456", next), reply)
	for _, kind := range []string{"transcription", "model"} {
		f.client.AssertDatabaseHas("ai_usage_events", db.Values{
			"kind": kind, "voice_note_id": agents.WhatsAppSpeechEventID(next["id"].(string)),
		})
	}
	f.api.AssertSentCount(10)
	f.assertPrivateVoice(t)
}

func TestWhatsAppVoiceSpeaksSafeClarificationsWithoutReadingMenuOrIdentifiers(t *testing.T) {
	f := newAssistantFixture(t)
	f.treasurer(t)
	f.mockAudio(voiceNote)
	file := f.recordSpeech(t, httpclienttest.JSON(map[string]any{"id": "998"}))
	f.spoken(t, true)
	transcripts := aitest.FakeTranscriptions(f.client).PreventStray()
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "which_balance"}))
	for _, tc := range []struct{ note, want string }{
		{"Hello.", "What's on your mind?"},
		{"Help.", "I can check your contributions"},
		{"Show me the second one.", "Which receipt do you need?"},
		{"Pay that one.", "What would you like to pay?"},
		{"What is my balance?", "Do you mean what you owe personally"},
	} {
		transcripts.Respond(tc.note)
		f.postWebhook(t, "456", f.note())
		got, err := os.ReadFile(file)
		if err != nil || !strings.Contains(string(got), tc.want) || strings.ContainsAny(string(got), "*/#0123456789") {
			t.Fatalf("unexpected spoken clarification for %q: %q, %v", tc.note, got, err)
		}
	}
	f.ai.AssertPromptedCount(1)
	f.assertPrivateVoice(t)
}

func TestWhatsAppVoiceChatKeepsSensitiveAndRejectedRepliesSilent(t *testing.T) {
	f := newAssistantFixture(t)
	f.connect(t)
	f.mockAudio(voiceNote)
	file := f.recordSpeech(t, httpclienttest.Status(500))
	f.spoken(t, true)
	transcripts := aitest.FakeTranscriptions(f.client).PreventStray()
	assertSkip := captureSpeechSkips(t)
	for _, reply := range []string{"Open https://example.test", "I’ve recorded the payment.", "Your code is 123456.", "You owe ₦500."} {
		transcripts.Respond("Can you help me plan our meeting?")
		f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "chat", Reply: reply}))
		msg := f.note()
		requireWhatsAppText(t, f.incoming(t, waPhone, "456", msg), "couldn’t safely")
		assertSkip(msg, "privacy")
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("an unsafe response reached the narrator")
	}
	f.client.AssertDatabaseMissing("ai_usage_events", db.Values{"kind": "speech"})
	f.assertPrivateVoice(t)
}

func TestWhatsAppVoicePermissionsAndFamilyChoice(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	f.connect(t)
	input := f.transactionSettings(t, "enable_spoken_replies")
	c.ActingAs(&f.user).PutJSON(waSettings, input).AssertForbidden()
	f.recordSpeech(t, httpclienttest.Status(500))
	other, _ := createUser(t, c, userOpts{family: &f.family})
	c.ActingAs(&other).PutJSON(waSettings, input).AssertForbidden()
	input["linkId"] = int64(0)
	c.ActingAs(&f.user).PutJSON(waSettings, input).AssertUnprocessable()
	f.spoken(t, true)
	f.spoken(t, true)
	c.AssertDatabaseCount("whatsapp_spoken_replies", 1)
	first := f.transactionSettings(t, "disable_spoken_replies")
	second := createFamily(t, c, familyOpts{name: "Other", slug: "other", planID: f.family.PlatformPlanID})
	addMembership(t, c, &second, &f.user, enums.RoleMember, nil)
	requireWhatsAppText(t, f.send(t, "SWITCH other"), second.Name)
	c.ActingAs(&f.user).GetJSON(waSettings).AssertJSONPath("spokenReplies", false)
	c.ActingAs(&f.user).PutJSON(waSettings, first).AssertForbidden()
	f.send(t, "SWITCH first-family")
	c.ActingAs(&f.user).GetJSON(waSettings).AssertJSONPath("spokenReplies", true)
	f.send(t, "UNLINK")
	c.AssertDatabaseCount("whatsapp_spoken_replies", 0)
}

func TestWhatsAppVoiceReceiptKeepsLinkInTextAndHonoursConsentAtSendTime(t *testing.T) {
	f := newAssistantFixture(t)
	f.connect(t)
	c := f.client
	f.mockAudio(voiceNote)
	file := f.recordSpeech(t, httpclienttest.JSON(map[string]any{"id": "998"}))
	f.payment(t, f.member, createContribution(t, c, f.family, f.user, 2026, 3, 4000), 1500, 12)
	transcripts := aitest.FakeTranscriptions(c).Respond("Receipt.").Respond("Receipt.").PreventStray()
	before := f.note()
	c.Travel(3 * time.Second)
	f.spoken(t, true)
	requireWhatsAppText(t, f.incoming(t, waPhone, "456", before), "Receipt #12", "You paid *NGN 1,500.00*", "/receipt")
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("a delayed recording sent before opt-in was spoken")
	}
	note := f.note()
	delete(note["audio"].(map[string]any), "voice")
	f.postWebhook(t, "456", note)
	summary, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(summary), "1,500 naira") || strings.ContainsAny(string(summary), "/#") ||
		strings.Contains(string(summary), "https") || strings.Contains(string(summary), f.user.Name) {
		t.Fatal("expected a spoken amount without a receipt number, identity or URL", err)
	}
	transcripts.AssertGeneratedTimes(2)
	f.ai.AssertNothingPrompted()
	f.assertPrivateVoice(t)
}

func TestWhatsAppVoiceRejectsInvalidMediaBeforeTranscription(t *testing.T) {
	for _, kind := range []string{"forwarded", "file", "wrong mime", "corrupt", "digest", "overlong", "oversized", "stereo", "truncated", "android-truncated", "android-checksum", "android-chained"} {
		t.Run(kind, func(t *testing.T) {
			f := newAssistantFixture(t)
			f.connect(t)
			transcripts := aitest.FakeTranscriptions(f.client).PreventStray()
			msg := f.note()
			audio := msg["audio"].(map[string]any)
			data := bytes.Clone(voiceNote)
			switch kind {
			case "forwarded":
				msg["context"] = map[string]any{"forwarded": true}
			case "file":
				audio["voice"] = false
			case "wrong mime":
				audio["mime_type"] = "audio/ogg; codecs=vorbis"
			case "corrupt":
				data[28] = 'x'
			case "overlong":
				binary.LittleEndian.PutUint64(data[bytes.LastIndex(data, []byte("OggS"))+6:], 61*48000)
			case "oversized":
				data = make([]byte, 2<<20+1)
			case "stereo":
				data[37] = 2
			case "truncated":
				data = data[:len(data)-1]
			case "android-truncated":
				data = androidVoiceNote[:len(androidVoiceNote)-1]
			case "android-checksum":
				data = bytes.Clone(androidVoiceNote)
				data[len(data)-1] ^= 1
			case "android-chained":
				data = bytes.Join([][]byte{androidVoiceNote, voiceNote}, nil)
			}
			audio["sha256"] = fmt.Sprintf("%x", sha256.Sum256(data))
			want := "couldn’t read that recording"
			switch kind {
			case "forwarded", "file":
				want = "directly in this chat"
			case "overlong", "oversized":
				want = "short voice note"
			case "digest":
				audio["sha256"] = "bad"
				want = "couldn’t download"
			}
			f.mockAudio(data)
			reply := f.incoming(t, waPhone, "456", msg)
			requireWhatsAppText(t, reply, want)
			if strings.Contains(reply, "60 seconds") != (kind == "overlong" || kind == "oversized") {
				t.Fatal("only recordings over the limit should get a length warning")
			}
			transcripts.AssertNothingGenerated()
			f.ai.AssertNothingPrompted()
			f.assertPrivateVoice(t)
		})
	}
}

func TestWhatsAppVoiceDoesNotDownloadBeforeAccessAndQuotaChecks(t *testing.T) {
	for _, scenario := range []string{"unlinked", "pending link", "expired code", "expired window", "wrong phone", "unverified", "archived membership", "AI limit", "message limit"} {
		t.Run(scenario, func(t *testing.T) {
			f := newAssistantFixture(t)
			c := f.client
			transcripts := aitest.FakeTranscriptions(c).PreventStray()
			switch scenario {
			case "unlinked":
			case "pending link", "expired code":
				f.code(t)
				if scenario == "expired code" {
					c.Travel(11 * time.Minute)
				}
			default:
				f.connect(t)
			}
			msg := f.note()
			want := ""
			switch scenario {
			case "pending link":
				want = "Connect WhatsApp"
			case "expired code":
				want = "Link code expired"
			case "expired window":
				msg["timestamp"] = fmt.Sprint(c.Now().Add(-25 * time.Hour).Unix())
			case "wrong phone":
				msg["from"] = secondPhone
			case "unverified":
				if err := model.Update(c.Context(), &f.user, db.Values{"whatsapp_verified_at": nil}); err != nil {
					t.Fatal(err)
				}
			case "archived membership":
				if err := model.Update(c.Context(), f.member, db.Values{"archived_at": c.Now()}); err != nil {
					t.Fatal(err)
				}
				want = "paused"
			case "AI limit":
				for range 100 {
					if err := db.Table("ai_usage_events").Insert(c.Context(), db.Values{"id": nextSeq("model"), "family_id": f.family.ID, "occurred_at": c.Now(), "kind": "model"}); err != nil {
						t.Fatal(err)
					}
				}
				want = "monthly AI limit"
			case "message limit":
				for range 100 {
					if err := db.Table("whatsapp_messages").Insert(c.Context(), db.Values{"family_id": f.family.ID, "direction": "outbound", "status": "sent", "created_at": c.Now()}); err != nil {
						t.Fatal(err)
					}
				}
			}
			before := len(f.api.Recorded())
			assertSkip := captureSpeechSkips(t)
			got := f.incoming(t, waPhone, "456", msg)
			assertSkip(msg, map[string]string{
				"expired window": "window_closed", "AI limit": "ai_quota", "message limit": "whatsapp_quota",
				"pending link": "assistant_paused", "expired code": "assistant_paused", "archived membership": "assistant_paused",
				"unverified": "link_unavailable",
			}[scenario])
			if (want == "" && got != "") || !strings.Contains(got, want) {
				t.Fatalf("unexpected access result %q", got)
			}
			for _, call := range f.api.Recorded()[before:] {
				if call.Request.Method == "GET" {
					t.Fatal("audio downloaded without permission")
				}
			}
			transcripts.AssertNothingGenerated()
		})
	}
}

func TestWhatsAppVoiceControlsMustBeTyped(t *testing.T) {
	f := newAssistantFixture(t)
	f.treasurer(t)
	f.transactions(t, "enable")
	f.mockAudio(voiceNote)
	transcripts := aitest.FakeTranscriptions(f.client).PreventStray()
	cmd := confirmAction(t, f.send(t, "EXPENSE 1500 Transport"))
	for _, note := range []string{cmd, "Please confirm this one.", "Cancel.", "Approve expense 7", "UNLINK", "Switch other", "Human"} {
		transcripts.Respond(note)
		requireWhatsAppText(t, f.incoming(t, waPhone, "456", f.note()), "Please type that action")
	}
	f.client.AssertDatabaseCount("expenses", 0).AssertDatabaseCount("whatsapp_assistant_links", 1).AssertDatabaseCount("whatsapp_transaction_grants", 1)
	f.assertPrivateVoice(t)
	f.ai.AssertNothingPrompted()
	requireWhatsAppText(t, f.send(t, cmd), "recorded")
	f.client.AssertDatabaseCount("expenses", 1)
}

func TestWhatsAppVoiceDraftUsesTypedConfirmationOnly(t *testing.T) {
	f := newAssistantFixture(t)
	f.treasurer(t)
	f.transactions(t, "enable")
	f.mockAudio(voiceNote)
	file := f.recordSpeech(t, httpclienttest.Status(500))
	f.spoken(t, true)
	transcripts := aitest.FakeTranscriptions(f.client).Respond("Record an expense of 1,500 naira for Transport.").PreventStray()
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "record_expense", Description: "Transport", Amount: "1,500"}))
	reply := f.incoming(t, waPhone, "456", f.note())
	requireWhatsAppText(t, reply, "NGN 1,500.00", "Transport")
	cmd := confirmAction(t, reply)
	transcripts.Respond(cmd)
	requireWhatsAppText(t, f.incoming(t, waPhone, "456", f.note()), "Please type that action")
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("transaction preview was read aloud")
	}
	f.client.AssertDatabaseCount("expenses", 0)
	requireWhatsAppText(t, f.send(t, cmd), "recorded")
	requireWhatsAppText(t, f.send(t, cmd), "No matching confirmation")
	f.client.AssertDatabaseCount("expenses", 1).AssertDatabaseHas("expenses", db.Values{"amount": 1500, "family_id": f.family.ID})
	f.ai.AssertPromptedCount(1)
}

func TestWhatsAppVoiceDropsRecognitionAfterAccessLoss(t *testing.T) {
	f := newAssistantFixture(t)
	f.connect(t)
	f.mockAudio(voiceNote)
	aitest.FakeTranscriptions(f.client).RespondFunc(func(aitest.RecordedTranscription) (string, []ai.TranscriptionSegment, error) {
		return "How much did I pay?", nil, assistant.Disconnect(f.client.Context(), f.user.ID)
	})
	if got := f.incoming(t, waPhone, "456", f.note()); got != "" {
		t.Fatal(got)
	}
	f.ai.AssertNothingPrompted()
	f.api.AssertSentCount(3)
	f.assertPrivateVoice(t)
}

func TestWhatsAppVoiceFailureIsPrivateAndRecoverable(t *testing.T) {
	f := newAssistantFixture(t)
	f.connect(t)
	f.mockAudio(voiceNote)
	transcripts := aitest.FakeTranscriptions(f.client).PreventStray()
	assertSkip := captureSpeechSkips(t)
	for _, input := range []struct{ text, expected, reason string }{
		{"", "couldn’t hear", "no_speech"},
		{"secret error", "couldn’t transcribe", "transcription_failed"},
		{"my password is 123456", "Protect your privacy", "privacy"},
		{strings.Repeat("hello ", 110), "one question at a time", "voice_input_rejected"},
	} {
		if input.text == "secret error" {
			transcripts.RespondErr(errors.New("secret error"))
		} else {
			transcripts.Respond(input.text)
		}
		msg := f.note()
		got := f.incoming(t, waPhone, "456", msg)
		assertSkip(msg, input.reason)
		if input.reason == "transcription_failed" {
			f.client.AssertDatabaseHas("ai_usage_events", db.Values{
				"kind": "transcription", "failed": true, "voice_note_id": agents.WhatsAppSpeechEventID(msg["id"].(string)),
			})
		}
		requireWhatsAppText(t, got, input.expected)
		if strings.Contains(got, "123456") || strings.Contains(got, "secret error") {
			t.Fatal("sensitive voice content echoed")
		}
	}
	f.ai.AssertNothingPrompted()
	f.assertPrivateVoice(t)
}

func TestWhatsAppVoiceRetryKeepsOnlyEncryptedIntent(t *testing.T) {
	sent := httpclienttest.JSON(map[string]any{"messages": []map[string]string{{"id": "linked"}}})
	f := newAssistantFixture(t, sent, httpclienttest.Status(503))
	f.connect(t)
	f.mockAudio(voiceNote)
	c := f.client
	transcripts := aitest.FakeTranscriptions(c).Respond("What do I owe this month?").PreventStray()
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "balance", Year: 2026, Month: 3}))
	queued := queuetest.New(c)
	assertSkip := captureSpeechSkips(t)
	msg := f.note()
	f.postWebhook(t, "456", msg)
	var job jobs.ProcessWhatsAppWebhook
	queued.AssertPushed(func(p queuetest.Job[jobs.ProcessWhatsAppWebhook]) bool {
		job = p.Job
		return job.EncryptedPayload != "" && len(job.Payload) == 0
	})
	if err := job.Handle(c.Context()); err == nil {
		t.Fatal("a text delivery failure should be retryable")
	}
	row, err := model.Query[models.WhatsAppMessage]().WhereEq("wa_message_id", msg["id"]).First(c.Context())
	if err != nil || row.PendingReply == nil || row.Body != nil || row.Payload != nil {
		t.Fatal("missing encrypted reply state", err)
	}
	decoded, err := crypt.Decrypt[map[string]any](c.Context(), *row.PendingReply)
	if err != nil || strings.Contains(fmt.Sprint(decoded), "What do I owe") || strings.Contains(fmt.Sprint(decoded), "audio/ogg") {
		t.Fatal("voice content retained", err)
	}
	for range 2 {
		if err := job.Handle(c.Context()); err != nil {
			t.Fatal(err)
		}
	}
	transcripts.AssertGeneratedTimes(1)
	f.ai.AssertPromptedCount(1)
	f.api.AssertSentCount(5)
	c.AssertDatabaseCount("ai_usage_events", 2)
	for _, kind := range []string{"transcription", "model"} {
		c.AssertDatabaseHas("ai_usage_events", db.Values{
			"kind": kind, "voice_note_id": agents.WhatsAppSpeechEventID(msg["id"].(string)),
		})
	}
	assertSkip(msg, "renderer_unavailable")
	f.assertPrivateVoice(t)
}

func TestWhatsAppVoiceSpeechBestEffortAndRevocable(t *testing.T) {
	for scenario, reason := range map[string]string{
		"renderer fails": "render_failed", "empty render": "empty_render", "busy": "renderer_busy",
		"upload fails": "upload_failed", "revoked during upload": "consent_revoked",
		"quota used by text": "whatsapp_quota", "voice send fails": "send_failed", "text only decision": "typing_required",
	} {
		t.Run(scenario, func(t *testing.T) {
			var responses []httpclienttest.Answer
			if scenario == "voice send fails" {
				for _, id := range []string{"connected", "text-sent"} {
					responses = append(responses, httpclienttest.JSON(map[string]any{"messages": []map[string]string{{"id": id}}}))
				}
				responses = append(responses, httpclienttest.Status(503))
			}
			f := newAssistantFixture(t, responses...)
			c := f.client
			f.connect(t)
			link := c.ActingAs(&f.user).GetJSON(waSettings).AssertOK().JSON[assistant.Status]()
			f.mockAudio(voiceNote)
			upload := httpclienttest.AnswerFunc(func(*httpclienttest.Request) httpclienttest.Answer {
				if scenario == "upload fails" {
					return httpclienttest.Status(503)
				}
				if scenario == "revoked during upload" {
					if err := assistant.UpdatePreference(c.Context(), f.user.ID, link.LinkID, f.family.ID, "disable_spoken_replies"); err != nil {
						t.Fatal(err)
					}
				}
				return httpclienttest.JSON(map[string]any{"id": "12345"})
			})
			file := f.recordSpeech(t, upload)
			f.spoken(t, true)
			switch scenario {
			case "renderer fails":
				if err := os.WriteFile(filepath.Join(filepath.Dir(file), "bin/python"), []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
					t.Fatal(err)
				}
			case "empty render":
				if err := os.WriteFile(filepath.Join(filepath.Dir(file), "speak.py"), nil, 0600); err != nil {
					t.Fatal(err)
				}
			case "busy":
				lock := cache.Lock("wa-offline-speech", time.Minute)
				if acquired, err := lock.Acquire(c.Context()); err != nil || !acquired {
					t.Fatal("could not occupy the renderer", err)
				}
				defer lock.Release(c.Context())
			case "quota used by text":
				for range 98 {
					if err := db.Table("whatsapp_messages").Insert(c.Context(), db.Values{"family_id": f.family.ID, "direction": "outbound", "status": "read", "created_at": c.Now()}); err != nil {
						t.Fatal(err)
					}
				}
			}
			body := "Balance."
			if scenario == "text only decision" {
				body = "Approve proof 123"
			}
			aitest.FakeTranscriptions(c).Respond(body).PreventStray()
			msg := f.note()
			assertSkip := captureSpeechSkips(t)
			f.postWebhook(t, "456", msg)
			f.postWebhook(t, "456", msg)
			assertSkip(msg, reason)
			calls := f.api.Recorded()
			if len(calls) < 4 || calls[3].Request.Data()["type"] != "text" {
				t.Fatal("the text reply was lost")
			}
			switch scenario {
			case "upload fails", "revoked during upload":
				f.api.AssertSentCount(5)
			case "voice send fails":
				f.api.AssertSentCount(6)
				c.AssertDatabaseHas("whatsapp_messages", db.Values{"type": models.WhatsAppPrivate, "status": "failed", "body": nil, "payload": nil})
			default:
				f.api.AssertSentCount(4)
			}
			c.AssertDatabaseHas("whatsapp_messages", db.Values{"wa_message_id": msg["id"], "pending_assistant_reply": nil})
		})
	}
}

func TestWhatsAppVoiceFollowUpUsesOnlyRecentLookupInThisFamily(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	c.TravelTo(time.Date(2026, 3, 11, 9, 0, 0, 0, time.UTC))
	f.connect(t)
	f.mockAudio(voiceNote)
	second := createFamily(t, c, familyOpts{name: "Other", slug: "other", planID: f.family.PlatformPlanID})
	addMembership(t, c, &second, &f.user, enums.RoleMember, nil)
	createContribution(t, c, f.family, f.user, 2026, 3, 4000)
	createContribution(t, c, f.family, f.user, 2026, 2, 1500)
	transcripts := aitest.FakeTranscriptions(c).Respond("What about February?").Respond("What about last month?").PreventStray()
	requireWhatsAppText(t, f.incoming(t, waPhone, "456", f.note()), "Which records")
	requireWhatsAppText(t, f.send(t, "BALANCE"), "NGN 5,500.00")
	requireWhatsAppText(t, f.incoming(t, waPhone, "456", f.note()), "February 2026", "NGN 1,500.00")
	requireWhatsAppText(t, f.send(t, "And March?"), "March 2026", "NGN 4,000.00")
	c.Travel(6 * time.Minute)
	requireWhatsAppText(t, f.send(t, "And March?"), "Which records")
	f.send(t, "PAYMENTS")
	f.send(t, "SWITCH other")
	requireWhatsAppText(t, f.send(t, "What about February?"), "Which records")
	f.send(t, "SWITCH first-family")
	requireWhatsAppText(t, f.send(t, "And March?"), "Which records")
	f.ai.AssertNothingPrompted()
	transcripts.AssertGeneratedTimes(2)
}

func TestWhatsAppVoiceTreasurerSummaryAndMemberPrivacy(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	c.TravelTo(time.Date(2026, 3, 10, 1, 0, 0, 0, time.UTC))
	f.treasurer(t)
	f.mockAudio(voiceNote)
	file := f.recordSpeech(t, httpclienttest.JSON(map[string]any{"id": "206"}))
	f.spoken(t, true)
	user, _ := createUser(t, c, userOpts{name: "Other Person", family: &f.family})
	createContribution(t, c, f.family, user, 2026, 3, 4200)
	aitest.FakeTranscriptions(c).Respond("Summary this month.").Respond("Member Other Person.").Respond("Summary this month.").PreventStray()
	f.postWebhook(t, "456", f.note())
	got, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(got), "4,200 naira") || strings.Contains(string(got), "Other Person") {
		t.Fatal("expected anonymous totals", string(got), err)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.incoming(t, waPhone, "456", f.note()), "Other Person", "NGN 4,200.00")
	if err := model.Update(c.Context(), f.member, db.Values{"role": enums.RoleMember}); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.incoming(t, waPhone, "456", f.note()), "Access restricted")
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("named or unauthorized data sent for speech")
	}
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppVoiceUnpaidMembersKeepsNamesAndBalancesInPrivateText(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	c.TravelTo(time.Date(2027, 1, 1, 15, 12, 0, 0, time.UTC))
	f.treasurer(t)
	f.mockAudio(voiceNote)
	file := f.recordSpeech(t, httpclienttest.JSON(map[string]any{"id": "206"}))
	f.spoken(t, true)
	for i := range 10 {
		user, member := createUser(t, c, userOpts{name: fmt.Sprintf("Private Member %d", i), family: &f.family})
		due := createContribution(t, c, f.family, user, 2026, 12, 4200)
		if i == 0 {
			f.payment(t, member, due, 4200, 1)
		} else if i == 1 {
			f.payment(t, member, due, 1200, 2)
		}
	}
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "unpaid", Year: 2026, Month: 12}))
	aitest.FakeTranscriptions(c).Respond("Who has not paid for December 2026?").PreventStray()
	msg := f.note()
	f.postWebhook(t, "456", msg)
	f.postWebhook(t, "456", msg)
	calls := f.api.Recorded()
	if len(calls) != 6 || calls[5].Request.Data()["type"] != "audio" {
		t.Fatalf("expected one private text and one spoken reply, got %d requests", len(calls))
	}
	body := calls[3].Request.Data()["text"].(map[string]any)["body"].(string)
	requireWhatsAppText(t, body, "December 2026", "Members with a balance · *9*", "Private Member 2", "NGN 4,200.00", "Showing the 8 largest balances", "https://")
	if got, err := os.ReadFile(file); err != nil || string(got) != "9 members still owe for December 2026. You can check the list in our chat." {
		t.Fatalf("unexpected spoken report %q: %v", got, err)
	}
	c.AssertDatabaseHas("ai_usage_events", db.Values{"kind": "speech", "channel": "whatsapp", "failed": false, "user_id": f.user.ID})
	f.assertPrivateVoice(t)
	requireWhatsAppText(t, f.send(t, "UNPAID 2026-12"), "Members with a balance · *9*")
	f.api.AssertSentCount(7)
}

func TestWhatsAppVoiceUnpaidDistinguishesNoScheduleFromPaidInFull(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	f.treasurer(t)
	f.mockAudio(voiceNote)
	file := f.recordSpeech(t, httpclienttest.JSON(map[string]any{"id": "206"}))
	f.spoken(t, true)
	transcripts := aitest.FakeTranscriptions(c).PreventStray()
	check := func(want string) {
		t.Helper()
		transcripts.Respond("Unpaid December 2026")
		f.postWebhook(t, "456", f.note())
		if got, err := os.ReadFile(file); err != nil || string(got) != want {
			t.Fatalf("expected %q, got %q: %v", want, got, err)
		}
	}
	check("No active members had contributions scheduled for December 2026.")
	due := createContribution(t, c, f.family, f.user, 2026, 12, 4200)
	check("One member still owes for December 2026. You can check the list in our chat.")
	f.payment(t, f.member, due, 4200, 1)
	check("Everyone with a scheduled contribution for December 2026 has paid in full.")
	if err := model.Update(c.Context(), f.member, db.Values{"role": enums.RoleMember}); err != nil {
		t.Fatal(err)
	}
	transcripts.Respond("Unpaid December 2026")
	requireWhatsAppText(t, f.incoming(t, waPhone, "456", f.note()), "Access restricted")
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppVoiceParticipationSpeaksOnlyAuthorizedMonthlyCounts(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	f.treasurer(t)
	f.mockAudio(voiceNote)
	file := f.recordSpeech(t, httpclienttest.JSON(map[string]any{"id": "206"}))
	f.spoken(t, true)
	user, member := createUser(t, c, userOpts{name: "Other Person", family: &f.family})
	createContribution(t, c, f.family, f.user, 2026, 3, 3000)
	f.payment(t, member, createContribution(t, c, f.family, user, 2026, 3, 4200), 1200, 1)
	const question = "How was participation in March?"
	aitest.FakeTranscriptions(c).Respond(question).Respond(question).PreventStray()
	for range 2 {
		f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "participation", Year: 2026, Month: 3}))
	}
	f.postWebhook(t, "456", f.note())
	got, err := os.ReadFile(file)
	if err != nil || string(got) != "In March 2026, 1 out of 2 contributed. No contributions were scheduled for February 2026." {
		t.Fatalf("expected a comparison without names or payment details, got %q: %v", got, err)
	}
	if err := model.Update(c.Context(), f.member, db.Values{"role": enums.RoleMember}); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.incoming(t, waPhone, "456", f.note()), "Access restricted")
	for kind, want := range map[string]int{"transcription": 2, "model": 2, "speech": 1} {
		n, err := db.Table("ai_usage_events").WhereEq("channel", "whatsapp").WhereEq("kind", kind).Count(c.Context())
		if err != nil || n != want {
			t.Errorf("expected %d %s events, got %d: %v", want, kind, n, err)
		}
	}
}

func TestWhatsAppVoiceConfirmationsSurviveChangingAudioPreference(t *testing.T) {
	f := newAssistantFixture(t)
	f.treasurer(t)
	f.transactions(t, "enable")
	f.recordSpeech(t, httpclienttest.Status(500))
	confirm := confirmAction(t, f.send(t, "EXPENSE 1500 Transport"))
	f.spoken(t, true)
	f.spoken(t, false)
	requireWhatsAppText(t, f.send(t, confirm), "recorded")
	f.client.AssertDatabaseCount("expenses", 1)
}
