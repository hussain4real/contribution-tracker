package whatsapp

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"
	"time"
)

func TestPrepareVoiceNote(t *testing.T) {
	for _, tc := range []struct {
		file    string
		samples int
		repair  bool
	}{
		{"voice-note.ogg", 53812 - 312, false},
		{"android-voice-note.ogg", 96000 - 312, true},
	} {
		t.Run(tc.file, func(t *testing.T) {
			raw, err := os.ReadFile("../tests/feature/testdata/" + tc.file)
			if err != nil {
				t.Fatal(err)
			}
			input := bytes.Clone(raw)
			prepared, duration, err := prepareVoiceNote(input)
			if err != nil || duration != time.Duration(tc.samples)*time.Second/48000 {
				t.Fatalf("got duration %s, error %v", duration, err)
			}
			changed := !bytes.Equal(prepared, raw)
			if !bytes.Equal(input, raw) || changed != tc.repair {
				t.Fatal("expected only the unfinished recording to change, on a copy")
			}
			again, d, err := prepareVoiceNote(prepared)
			if err != nil || d != duration || !bytes.Equal(prepared, again) {
				t.Fatalf("prepared recording did not round-trip: %s, %v", d, err)
			}
		})
	}
}

func TestVoiceNoteEndTrimCanSpanSeveralPacketsOnTheFinalPage(t *testing.T) {
	raw, err := os.ReadFile("../tests/feature/testdata/voice-note.ogg")
	if err != nil {
		t.Fatal(err)
	}
	last := raw[bytes.LastIndex(raw, []byte("OggS")):]
	setEnd := func(samples uint64) {
		binary.LittleEndian.PutUint64(last[6:], samples)
		binary.LittleEndian.PutUint32(last[22:], oggChecksum(last))
	}
	// The previous page ends at 48000. The last page contains seven 960-sample packets.
	setEnd(52800)
	out, duration, err := prepareVoiceNote(raw)
	if err != nil || duration != (52800-312)*time.Second/48000 || !bytes.Equal(out, raw) {
		t.Fatalf("expected two packets of end trimming to be preserved, got %s, %v", duration, err)
	}
	setEnd(47999)
	if _, _, err := prepareVoiceNote(raw); err != errOpusTime {
		t.Fatalf("expected trimming into an earlier page to fail, got %v", err)
	}
}

func TestAndroidVoiceNoteRejectsIncompleteOrOverlongAudio(t *testing.T) {
	raw, err := os.ReadFile("../tests/feature/testdata/android-voice-note.ogg")
	if err != nil {
		t.Fatal(err)
	}
	start := bytes.LastIndex(raw, []byte("OggS"))
	last := bytes.Clone(raw[start:])
	le := binary.LittleEndian
	// Keep the final timestamp low while appending enough 20 ms packets to exceed a minute.
	long := bytes.Clone(raw)
	for range 3000 {
		le.PutUint32(last[18:], le.Uint32(last[18:])+1)
		le.PutUint32(last[22:], oggChecksum(last))
		long = append(long, last...)
	}
	if _, _, err := prepareVoiceNote(long); err != ErrMediaLimit {
		t.Fatalf("expected duration limit despite a short timestamp, got %v", err)
	}
	// A full 255-byte segment needs a continuation, even when its page is intact.
	incomplete := append(bytes.Clone(raw[:start+28]), make([]byte, 255)...)
	incomplete[start+27] = 255
	le.PutUint32(incomplete[start+22:], oggChecksum(incomplete[start:]))
	if _, _, err := prepareVoiceNote(incomplete); err != errOpusPacket {
		t.Fatalf("expected unfinished packet to be rejected, got %v", err)
	}
}

func TestOpusPacketDuration(t *testing.T) {
	for _, tc := range []struct {
		packet []byte
		want   uint64
	}{
		{[]byte{0}, 480}, {[]byte{8}, 960}, {[]byte{16}, 1920}, {[]byte{24}, 2880},
		{[]byte{96}, 480}, {[]byte{104}, 960}, {[]byte{128}, 120}, {[]byte{136}, 240},
		{[]byte{145}, 960}, {[]byte{154, 0}, 1920}, {[]byte{155, 6}, 5760},
		{nil, 0}, {[]byte{3}, 0}, {[]byte{3, 0}, 0}, {[]byte{155, 7}, 0},
	} {
		if got := opusSamples(tc.packet); got != tc.want {
			t.Errorf("packet %x has %d samples, want %d", tc.packet, got, tc.want)
		}
	}
}
