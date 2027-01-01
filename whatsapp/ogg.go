package whatsapp

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"math/bits"
	"time"
)

const (
	opusClock     = 48000
	oggContinued  = 1
	oggStart      = 2
	oggEnd        = 4
	oggNoPosition = ^uint64(0)
)

// These fixed reasons can be logged without exposing any audio or metadata.
var (
	errOpusHeader = errors.New("opus_header")
	errOpusMono   = errors.New("opus_channels")
	errOggPage    = errors.New("ogg_page")
	errOggStream  = errors.New("ogg_stream")
	errOggCRC     = errors.New("ogg_checksum")
	errOpusTags   = errors.New("opus_tags")
	errOpusPacket = errors.New("opus_packet")
	errOpusTime   = errors.New("opus_timing")
)

type voicePage struct {
	start, end int
	samples    uint64
}

// A recorder can finish at a complete packet boundary without marking the
// last page as final. Count Opus samples independently of the page timestamps
// so that normalizing such a recording cannot hide an overlong note.
func prepareVoiceNote(data []byte) ([]byte, time.Duration, error) {
	if len(data) > maxVoiceBytes {
		return nil, 0, ErrMediaLimit
	}
	if len(data) < 47 || data[5] != oggStart || data[26] != 1 || data[27] != 19 ||
		string(data[28:36]) != "OpusHead" || data[36] != 1 {
		return nil, 0, errOpusHeader
	}
	if data[37] != 1 || data[46] != 0 {
		return nil, 0, errOpusMono
	}
	le := binary.LittleEndian
	serial := le.Uint32(data[14:])
	preSkip := uint64(le.Uint16(data[38:]))
	limit := preSkip + 60*opusClock
	var pages []voicePage
	var stream opusStream
	var granule, previous uint64
	for start := 0; start < len(data); {
		page, err := readVoicePage(data[start:], serial, uint32(len(pages)))
		if err != nil {
			return nil, 0, err
		}
		granule = le.Uint64(page[6:])
		if granule != oggNoPosition && granule > limit {
			return nil, 0, ErrMediaLimit
		}
		if le.Uint32(page[22:]) != oggChecksum(page) {
			return nil, 0, errOggCRC
		}
		before := stream.samples
		if start > 0 {
			if err := stream.addPage(page); err != nil {
				return nil, 0, err
			}
		}
		// End trimming may discard multiple packets on the final page, but
		// cannot reach into the preceding audio page (RFC 7845, section 4.4).
		if page[5]&oggEnd != 0 {
			if granule == oggNoPosition || granule <= preSkip || granule < max(previous, before) {
				return nil, 0, errOpusTime
			}
		} else if stream.samples > limit {
			return nil, 0, ErrMediaLimit
		} else if stream.samples > before {
			previous = granule
		}
		position := stream.samples
		if before == position && len(stream.partial) > 0 {
			position = oggNoPosition
		}
		pages = append(pages, voicePage{start, start + len(page), position})
		start += len(page)
	}
	if len(stream.partial) != 0 || stream.samples <= preSkip {
		return nil, 0, errOpusPacket
	}
	last := pages[len(pages)-1]
	if data[last.start+5]&oggEnd == 0 {
		granule = stream.samples
		data = finishVoiceNote(data, pages)
	}
	return data, time.Duration(granule-preSkip) * time.Second / opusClock, nil
}

func readVoicePage(data []byte, serial, sequence uint32) ([]byte, error) {
	if len(data) < 27 || string(data[:5]) != "OggS\x00" || data[5]&^7 != 0 {
		return nil, errOggPage
	}
	if binary.LittleEndian.Uint32(data[14:]) != serial || binary.LittleEndian.Uint32(data[18:]) != sequence ||
		(sequence != 0 && data[5]&oggStart != 0) {
		return nil, errOggStream
	}
	size := 27 + int(data[26])
	if size > len(data) || (data[26] == 0 && data[5]&oggEnd == 0) {
		return nil, errOggPage
	}
	for _, n := range data[27:size] {
		size += int(n)
	}
	if size > len(data) || (data[5]&oggEnd != 0 && size != len(data)) {
		return nil, errOggPage
	}
	return data[:size], nil
}

type opusStream struct {
	partial []byte
	tags    bool
	samples uint64
}

func (s *opusStream) addPage(page []byte) error {
	if (page[5]&oggContinued != 0) != (len(s.partial) != 0) {
		return errOpusPacket
	}
	header := 27 + int(page[26])
	payload := page[header:]
	for _, n := range page[27:header] {
		s.partial = append(s.partial, payload[:n]...)
		payload = payload[n:]
		if n == 255 {
			continue
		}
		if !s.tags {
			if !bytes.HasPrefix(s.partial, []byte("OpusTags")) {
				return errOpusTags
			}
			s.tags = true
		} else {
			samples := opusSamples(s.partial)
			if samples == 0 {
				return errOpusPacket
			}
			s.samples += samples
		}
		s.partial = s.partial[:0]
	}
	return nil
}

// RFC 6716 section 3.1 maps the TOC configuration to frame lengths at 48 kHz.
func opusSamples(packet []byte) uint64 {
	if len(packet) == 0 {
		return 0
	}
	config := packet[0] >> 3
	frame := [...]uint64{480, 960, 1920, 2880}[config&3]
	switch {
	case config >= 16:
		frame = 120 << (config & 3)
	case config >= 12:
		frame = 480 << (config & 1)
	}
	switch packet[0] & 3 {
	case 0:
		return frame
	case 1, 2:
		return 2 * frame
	default:
		if len(packet) < 2 {
			return 0
		}
		samples := frame * uint64(packet[1]&63)
		if samples > 120*opusClock/1000 {
			return 0
		}
		return samples
	}
}

// Android can timestamp packets at their start. Write end positions, leaving
// the verified input and the encoded audio packets untouched.
func finishVoiceNote(data []byte, pages []voicePage) []byte {
	out := bytes.Clone(data)
	for _, p := range pages {
		page := out[p.start:p.end]
		if p.end == len(out) {
			page[5] |= oggEnd
		}
		binary.LittleEndian.PutUint64(page[6:], p.samples)
		binary.LittleEndian.PutUint32(page[22:], oggChecksum(page))
	}
	return out
}

// Ogg uses the non-reflected IEEE polynomial, with the checksum field zeroed.
func oggChecksum(page []byte) uint32 {
	var crc uint32
	for i, b := range page {
		if i >= 22 && i < 26 {
			b = 0
		}
		crc = crc>>8 ^ crc32.IEEETable[byte(crc)^bits.Reverse8(b)]
	}
	return bits.Reverse32(crc)
}
