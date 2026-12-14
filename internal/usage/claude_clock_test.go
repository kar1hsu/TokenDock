package usage

import (
	"encoding/json"
	"strings"
	"testing"
)

const claudeQuestion = `{"type":"user","sessionId":"SESSION_SECRET","uuid":"USER_SECRET","timestamp":"2026-12-12T04:00:00Z","message":{"content":[{"type":"text","text":"PRIVATE_TEXT"}]}}`
const claudeRequest = `{"type":"api-request","id":"REF_SECRET","timestamp":"2026-12-12T04:00:01Z"}`
const claudeThinking = `{"type":"assistant","timestamp":"2026-12-12T04:00:03Z","requestRef":"REF_SECRET","parentUuid":"USER_SECRET","apiBlockIndex":0,"thinkingDurationMs":1500,"message":{"id":"ID_SECRET","content":[{"type":"thinking","thinking":"PRIVATE_THOUGHTS"}],"usage":{"input_tokens":80,"output_tokens":240},"stop_reason":"end_turn"}}`
const claudeLast = `{"type":"assistant","timestamp":"2026-12-12T04:00:05Z","apiBlockIndex":1,"message":{"id":"ID_SECRET","content":[{"type":"text","text":"PRIVATE_ANSWER"}],"usage":{"input_tokens":80,"output_tokens":240},"stop_reason":"end_turn"}}`

func TestClaudeStartsAtFirstThinkingBlockAcrossAppends(t *testing.T) {
	p := Parser{Tool: Claude, Salt: "test"}
	for _, line := range []string{claudeQuestion, claudeRequest, claudeThinking} {
		if _, err := p.Parse([]byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	if p.Timing == nil || p.Timing.Millis != 1500 || p.Timing.FirstMS != 500 {
		t.Fatalf("first block %+v", p.Timing)
	}
	cursor, err := json.Marshal(p.Cursor)
	if err != nil || strings.Contains(string(cursor), "SECRET") || strings.Contains(string(cursor), "PRIVATE") {
		t.Fatal("cursor contains raw data or could not be serialized")
	}
	p = Parser{Tool: Claude, Salt: "test"}
	if err = json.Unmarshal(cursor, &p.Cursor); err != nil {
		t.Fatal(err)
	}
	e, err := p.Parse([]byte(claudeLast))
	if err != nil || e == nil || p.Timing == nil || p.Timing.EventID != e.ID || p.Timing.Clock != ThinkingClock || p.Timing.Millis != 3500 || p.Timing.FirstMS != 500 || e.Output != 240 || p.Boundary == nil {
		t.Fatal("failed to extend original reply clock", e, p.Timing, err)
	}
}

func TestClaudeElapsedFallbackAndInvalidClocks(t *testing.T) {
	change := func(s, a, b string) string { return strings.Replace(s, a, b, 1) }
	plain := change(claudeThinking, `"type":"thinking"`, `"type":"text"`)
	for _, tc := range []struct {
		name, line string
		want       int64
	}{
		{"no first output", plain, 2000},
		{"missing duration", change(claudeThinking, `"thinkingDurationMs":1500,`, ""), 2000},
		{"text first", change(plain, `"text":"PRIVATE_THOUGHTS"`, `"text":"ignore"`), 2000},
		{"bad duration", change(claudeThinking, "1500", `"broken"`), 2000},
		{"impossible first", change(claudeThinking, "1500", "2500"), 2000},
		{"too short", change(plain, "03Z", "01.999Z"), 0},
		{"tiny output", change(plain, "240", "199"), 0},
		{"broken stop", change(plain, "end_turn", "error"), 0},
		{"unfinished", change(plain, `"end_turn"`, "null"), 0},
		{"missing first", claudeLast, 0},
		{"wrong schema", change(plain, `"apiBlockIndex":0`, `"apiBlockIndex":"0"`), 0},
		{"failure", change(plain, `"apiBlockIndex"`, `"isApiErrorMessage":true,"apiBlockIndex"`), 0},
		{"failure object", change(plain, `"apiBlockIndex"`, `"isApiErrorMessage":{},"apiBlockIndex"`), 0},
		{"explicit success", change(plain, `"apiBlockIndex"`, `"error":false,"apiBlockIndex"`), 2000},
		{"other session", change(plain, `"apiBlockIndex"`, `"sessionId":"elsewhere","apiBlockIndex"`), 0},
		{"slow", change(plain, "04:00:03", "05:00:03"), 0},
		{"clock skew", change(plain, "03Z", "00.5Z"), 0},
		{"excessive speed", change(plain, "240", "22000"), 0},
		{"too short to decode", change(claudeThinking, "1500", "10"), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := Parser{Tool: Claude}
			p.Parse([]byte(claudeQuestion))
			p.Parse([]byte(claudeRequest))
			e, err := p.Parse([]byte(tc.line))
			if err != nil || e == nil || e.Input != 80 {
				t.Fatal("clock failure lost tokens", e, err)
			}
			if tc.want == 0 {
				if p.Timing != nil {
					t.Fatal("accepted invalid clock", p.Timing)
				}
			} else if p.Timing == nil || p.Timing.Millis != tc.want || p.Timing.Clock != RequestClock {
				t.Fatal(p.Timing)
			}
		})
	}
}

func TestClaudeOnlyUsesLinkedRequestBoundaries(t *testing.T) {
	p := Parser{Tool: Claude}
	p.Parse([]byte(claudeQuestion))
	turn := p.Cursor.Turn
	p.Parse([]byte(claudeRequest))
	p.Parse([]byte(`{"type":"user","uuid":"result","timestamp":"2026-12-12T04:00:02Z","message":{"content":[{"type":"tool_result","content":"PRIVATE_RESULT"}]}}`))
	p.Parse([]byte(`{"type":"attachment","uuid":"attachment","parentUuid":"result","timestamp":"2026-12-12T04:00:02.8Z"}`))
	last := strings.NewReplacer(`"apiBlockIndex":1`, `"parentUuid":"attachment","requestRef":"REF_SECRET"`).Replace(claudeLast)
	p.Parse([]byte(last))
	if p.Timing == nil || p.Timing.Millis != 3000 || p.Timing.Clock != RequestClock || p.Cursor.Turn != turn {
		t.Fatal("tool round trip or attachment delay used", p.Timing)
	}
	p.Parse([]byte(strings.NewReplacer("attachment", "missing", "REF_SECRET", "missing", "ID_SECRET", "other").Replace(last)))
	if p.Timing != nil {
		t.Fatal("borrowed unrelated time")
	}
}

func TestDistinctResponseAndGenerationRates(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		m := Sample{MessageTokens: 60, GenerationMS: 1000}
		a := Sample{Record: Record{Tool: Gravity, Counts: Counts{Output: 101}}, Clock: StreamClock, FirstMS: 500, GenerationMS: 2000}
		b := Sample{Record: Record{Tool: Claude, Counts: Counts{Output: 40}}, Clock: ThinkingClock, FirstMS: 1000, GenerationMS: 1000}
		c := Sample{Record: Record{Tool: Claude, Counts: Counts{Output: 400}}, Clock: RequestClock, GenerationMS: 8000}
		var r Rate
		r.add(c)
		if n, ok := r.Speed(); !ok || n != 50 || !r.IncludesWait() {
			t.Fatal("expected elapsed sample", r)
		}
		if _, ok := r.Generation(); ok {
			t.Fatal("elapsed leaked into generation")
		}
		if reverse {
			r.add(m)
		}
		r.add(a)
		r.add(b)
		if !reverse {
			r.add(m)
		}
		if n, ok := r.Generation(); !ok || n != 50 || r.IncludesWait() || r.RequestSamples() != 1 || r.Timed != 3 || r.Total() != 541 {
			t.Fatal("mixed timing", r)
		}
		if ms, ok := r.FirstTokenMS(); !ok || ms != 750 {
			t.Fatal(ms, ok)
		}
	}
}
