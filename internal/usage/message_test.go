package usage

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const messageLine = `{"timestamp":"2026-12-12T04:00:02Z","type":"event_msg","payload":{"type":"item_completed","turn_id":"turn-A","item":{"type":"AgentMessage","id":"msg-private","content":[{"text":"PRIVATE_TEXT"}]},"started_at_ms":1797048000000,"completed_at_ms":1797048002000,"content_token_count":120}}`

func TestCodexMessageTiming(t *testing.T) {
	const start = `{"type":"event_msg","timestamp":"2026-12-12T04:00:00Z","payload":{"type":"task_started","turn_id":"turn-A"}}`
	const context = `{"type":"turn_context","payload":{"turn_id":"turn-A","cwd":"/private/Project","model":"example"}}`
	const tool = `{"type":"response_item","payload":{"type":"function_call"}}`
	const response = `{"type":"token_usage_record","timestamp":"2026-12-12T04:00:02.49Z","payload":{"response_id":"one","turn_id":"turn-A","usage":{"input_tokens":1900,"output_tokens":180}}}`
	const done = `{"type":"event_msg","timestamp":"2026-12-12T04:00:02.5Z","payload":{"type":"task_complete","turn_id":"turn-A","duration_ms":2500,"time_to_first_token_ms":500}}`
	for _, extra := range []string{"", tool} {
		p := Parser{Tool: Codex, Salt: "local"}
		for _, l := range []string{start, context, extra, messageLine} {
			if e, err := p.Parse([]byte(l)); e != nil || err != nil {
				t.Fatal("unexpected accounting", e, err)
			}
		}
		m := p.Message
		if m == nil || m.ID == "" || m.Millis != 2000 || m.At != timestamp("2026-12-12T04:00:02Z") || m.Tokens != 120 || m.Project.Name != "Project" || m.Model != "example" {
			t.Fatalf("incorrect message metadata %+v", m)
		}
		encoded, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		for _, raw := range []string{"msg-private", "PRIVATE_TEXT", "turn-A", "/private/"} {
			if strings.Contains(string(encoded), raw) {
				t.Fatal("raw text or identifier retained")
			}
		}
		if e, err := p.Parse([]byte(response)); err != nil || e == nil || e.Total() != 2080 || p.Message != nil {
			t.Fatal(e, err)
		}
		if _, err := p.Parse([]byte(done)); err != nil || p.Timing != nil || p.Message != nil {
			t.Fatal("double timing", err)
		}
		p.Parse([]byte(messageLine))
		if p.Message.ID != m.ID {
			t.Fatal("duplicate ID changed")
		}
		p.Parse(nil)
		if p.Message != nil {
			t.Fatal("stale metadata")
		}
	}
}

func TestMessageTimingRequiresNativeMetadata(t *testing.T) {
	for _, tc := range []struct{ from, to string }{
		{"event_msg", "response_item"}, {"item_completed", "item_started"}, {"AgentMessage", "UserMessage"}, {"AgentMessage", "Reasoning"},
		{"content_token_count", "output_tokens"}, {":120}", ":0}"}, {":120}", ":null}"}, {":120}", ":-10}"}, {":120}", ":1125899906842624}"},
		{"1797048000000", "0"}, {"1797048000000", "1797048002010"}, {"1797048000000", "1797048001980"}, {"1797048000000", "1796961601999"},
		{"1797048002000", "null"}, {"1797048002000", "0"}, {"04:00:02", "04:02:00"}, {"04:00:02", "03:59:59"}, {"04:00:02", "invalid"},
	} {
		p := Parser{Tool: Codex}
		p.Parse([]byte(strings.Replace(messageLine, tc.from, tc.to, 1)))
		if p.Message != nil {
			t.Fatal("accepted", tc)
		}
	}
	for _, tool := range []Tool{Claude, Gravity} {
		p := Parser{Tool: tool}
		p.Parse([]byte(messageLine))
		if p.Message != nil {
			t.Fatal("wrong source", tool)
		}
	}
	p := Parser{Tool: Codex, Salt: "local", Cursor: Cursor{Turn: "different", Model: "previous", Project: Project{Name: "Old"}}}
	raw := strings.Replace(messageLine, `"id":"msg-private",`, "", 1)
	p.Parse([]byte(raw))
	if p.Message == nil || p.Message.ID == "" || p.Message.Project.Name != "" || p.Message.Model != "" {
		t.Fatal("mismatched turn", p.Message)
	}
	id := p.Message.ID
	p.Parse([]byte(raw))
	if p.Message.ID != id {
		t.Fatal("inconsistent fallback id")
	}
	p.Salt = "other"
	p.Parse([]byte(raw))
	if p.Message.ID == id {
		t.Fatal("unsalted fallback id")
	}
}

func TestGenerationFavorsTimedMessagesPerMinuteAndGroup(t *testing.T) {
	now := time.Date(2026, 12, 13, 0, 0, 59, 0, time.UTC)
	a := Sample{Record: Record{At: now.UnixMilli(), Tool: Codex, Model: "A", Project: Project{ID: "a"}}, MessageTokens: 120, GenerationMS: 2000}
	b := a
	b.MessageTokens, b.GenerationMS = 30, 1000
	b.At -= 59000
	older := a
	older.At -= 60000
	fallback := Sample{Record: Record{At: now.UnixMilli(), Tool: Codex, Model: "B", Project: Project{ID: "b"}, Counts: Counts{Input: 600, Output: 81}}, GenerationMS: 1000}
	for _, data := range [][]Sample{{a, b, fallback, older}, {fallback, b, a, older}} {
		rates := Filter{}.Rates(data, now)
		cur := rates.Current()
		if n, ok := cur.Generation(); !ok || n != 50 || cur.Timed != 2 || !cur.FromMessages || cur.Responses != 1 || cur.Total() != 681 || cur != rates.ByTool[Codex] {
			t.Fatal(cur)
		}
		if n, ok := rates.ByModel["B"].Generation(); !ok || n != 80 || rates.ByModel["B"].FromMessages {
			t.Fatal("lost independent clock", rates.ByModel)
		}
		if n, ok := rates.Points[RatePoints-2].Generation(); !ok || n != 60 {
			t.Fatal("wrong bucket", rates.Points)
		}
		only := Filter{Tool: Codex, Model: "A", Project: "a"}.Rates(data, now).Current()
		if only.Timed != 2 || only.Responses != 0 || only.Total() != 0 || only != rates.ByProject[a.Project] {
			t.Fatal("message added usage", only)
		}
		if next := NextRateChange(data, now); !next.Equal(now.Add(time.Second)) {
			t.Fatal("live clock", next)
		}
		if expired := (Filter{}).Rates(data, now.Add(RateHistory)); expired.Current().Timed != 0 || expired.Points[0].Timed != 0 {
			t.Fatal("expired", expired)
		}
	}
}
