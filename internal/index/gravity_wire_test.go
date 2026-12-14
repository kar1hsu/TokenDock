package index

import (
	"bytes"
	"testing"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

func TestNativeClockRejectsMismatchesAndBrokenWire(t *testing.T) {
	p := plannerResponse{id: "local", step: 2, at: now.UnixMilli(), input: 90, output: 101, read: 60, hasRead: true}
	good := plannerMetadata(p.at+250, pbInt(3, 7))
	if id, ok := p.generation(good); !ok || id != 7 {
		t.Fatal("precise reference", id, ok)
	}
	for _, mutate := range []func(*plannerResponse){
		func(p *plannerResponse) { p.input++ }, func(p *plannerResponse) { p.output++ },
		func(p *plannerResponse) { p.read++ }, func(p *plannerResponse) { p.at++ },
		func(p *plannerResponse) { p.at -= 1000 }, func(p *plannerResponse) { p.at += 1000 },
	} {
		other := p
		mutate(&other)
		if _, ok := other.generation(good); ok {
			t.Fatal("accepted mismatched metadata", other)
		}
	}
	p.hasRead, p.read = false, 0
	if _, ok := p.generation(good); !ok {
		t.Fatal("required unavailable cache field")
	}
	for _, malformed := range [][]byte{
		nil, {0}, {0xff}, {8, 0x80}, {10, 0x80}, {10, 200, 1}, {11}, {13, 0}, {17, 0},
		good[:len(good)-1], append(bytes.Clone(good), pbMessage(20)...),
		plannerMetadata(p.at, pbInt(3, 1<<63)), plannerMetadata(p.at, pbMessage(3)),
		plannerMetadata(p.at, pbInt(3, 1), pbInt(3, 2)),
	} {
		if _, ok := p.generation(malformed); ok {
			t.Fatal("accepted invalid reference")
		}
	}
	for _, invalid := range [][]byte{
		pbMessage(1, pbDuration(11, 100)), pbMessage(1, pbDuration(12, 1000)),
		pbMessage(1, pbInt(11, 5), pbDuration(12, 1000)),
		pbMessage(1, pbMessage(11, pbInt(2, 1e9)), pbDuration(12, 1000)),
		pbMessage(1, pbDuration(11, -1000), pbDuration(12, 2000)),
		pbMessage(1, pbDuration(11, 3600001), pbDuration(12, 1000)),
		pbMessage(1, pbDuration(11, 100), pbDuration(12, 1000), pbDuration(12, 1000)),
		plannerTiming(99), plannerTiming(3600001), plannerTiming(-1000),
	} {
		if _, ok := p.timing(invalid); ok {
			t.Fatal("accepted invalid clock")
		}
	}
}

func FuzzNativeProjection(f *testing.F) {
	p := plannerResponse{id: "sample", at: now.UnixMilli(), input: 90, output: 101}
	f.Add(plannerMetadata(p.at), plannerTiming(2000))
	f.Add([]byte{0xff}, []byte{10, 0x80})
	f.Fuzz(func(t *testing.T, step, gen []byte) {
		if id, ok := p.generation(step); ok && id < 0 {
			t.Fatal("negative index")
		}
		if c, ok := p.timing(gen); ok && (c.EventID != p.id || c.Clock != usage.StreamClock ||
			c.FirstMS < 0 || c.FirstMS > 3600000 || !usage.ValidStream(p.output, c.Millis)) {
			t.Fatal("unsafe clock")
		}
	})
}
