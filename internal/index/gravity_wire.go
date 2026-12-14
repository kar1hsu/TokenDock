package index

import (
	"encoding/binary"
	"slices"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

// A small projection of the native wire format. Ignore unrequested fields
// without decoding their contents. In particular, never turn arbitrary bytes
// into text. Reject ambiguous singular fields and unsupported wire formats.
type wireValue struct {
	n uint64
	b []byte
}

func projectWire(b []byte, fields ...int) (map[int]wireValue, bool) {
	out := make(map[int]wireValue, len(fields))
	for len(b) > 0 {
		tag, n := binary.Uvarint(b)
		if n <= 0 || tag>>3 == 0 || tag>>3 >= (1<<29) {
			return nil, false
		}
		b = b[n:]
		field := int(tag >> 3)
		want := slices.Contains(fields, field)
		var v wireValue
		switch tag & 7 {
		case 0:
			v.n, n = binary.Uvarint(b)
			if n <= 0 {
				return nil, false
			}
			b = b[n:]
		case 2:
			size, n := binary.Uvarint(b)
			if n <= 0 || size > uint64(len(b)-n) {
				return nil, false
			}
			b = b[n:]
			v.b, b = b[:size], b[size:]
		case 1, 5:
			width := 8
			if tag&7 == 5 {
				width = 4
			}
			if want || len(b) < width {
				return nil, false
			}
			b = b[width:]
		default:
			return nil, false
		}
		if want {
			if _, duplicate := out[field]; duplicate {
				return nil, false
			}
			out[field] = v
		}
	}
	return out, true
}

// Both Timestamp and Duration encode seconds and nanos. Unsigned limits
// also reject negative values encoded in two's complement.
func wireMillis(v wireValue, maxSeconds uint64) (int64, bool) {
	parts, ok := projectWire(v.b, 1, 2)
	sec, nano := parts[1], parts[2]
	if v.b == nil || !ok || sec.b != nil || nano.b != nil || sec.n > maxSeconds || nano.n >= 1e9 {
		return 0, false
	}
	return int64(sec.n*1000 + nano.n/1e6), true
}

type plannerResponse struct {
	id                            string // local digest, never the original session or response ID
	step, at, input, output, read int64
	hasRead                       bool
}

// The ordinal alone isn't enough: a rewritten conversation could reuse it.
// Require the same start and usage as the already-accounted transcript.
func (p plannerResponse) generation(metadata []byte) (int64, bool) {
	step, ok := projectWire(metadata, 1, 9, 20)
	if !ok || step[9].b == nil || step[20].b == nil {
		return 0, false
	}
	created, ok := wireMillis(step[1], 1<<33)
	if !ok || created < p.at || created-p.at >= 1000 || (p.at%1000 != 0 && created != p.at) {
		return 0, false
	}
	counts, ok := projectWire(step[9].b, 2, 3, 5)
	if !ok || counts[2].b != nil || counts[3].b != nil || counts[5].b != nil ||
		counts[2].n != uint64(p.input) || counts[3].n != uint64(p.output) ||
		p.hasRead && counts[5].n != uint64(p.read) {
		return 0, false
	}
	ref, ok := projectWire(step[20].b, 3)
	// Proto3 omits a zero-valued index inside an existing reference.
	if !ok || ref[3].b != nil || ref[3].n >= 1<<63 {
		return 0, false
	}
	return int64(ref[3].n), true
}

func (p plannerResponse) timing(data []byte) (usage.Timing, bool) {
	root, ok := projectWire(data, 1)
	if !ok || root[1].b == nil {
		return usage.Timing{}, false
	}
	response, ok := projectWire(root[1].b, 11, 12)
	if !ok {
		return usage.Timing{}, false
	}
	wait, ok1 := wireMillis(response[11], 3600)
	stream, ok2 := wireMillis(response[12], 3600)
	if !ok1 || !ok2 || wait > 3600000 || !usage.ValidStream(p.output, stream) {
		return usage.Timing{}, false
	}
	return usage.Timing{EventID: p.id, Millis: stream, FirstMS: wait, Clock: usage.StreamClock}, true
}
