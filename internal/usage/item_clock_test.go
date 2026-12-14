package usage

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCodexItemOnlyIfSameResponseAndNoToolTime(t *testing.T) {
	const start = `{"type":"event_msg","timestamp":"2026-12-12T04:00:00Z","payload":{"type":"task_started","turn_id":"turn-A"}}`
	const use = `{"type":"token_usage_record","timestamp":"2026-12-12T04:00:02.01Z","payload":{"turn_id":"turn-A","response_id":"response","usage":{"input_tokens":100,"output_tokens":120}}}`
	const snapshot = `{"type":"event_msg","timestamp":"2026-12-12T04:00:02.01Z","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":100,"output_tokens":120},"last_token_usage":{"input_tokens":100,"output_tokens":120}}}}`
	msg := strings.Replace(messageLine, `,"content_token_count":120`, "", 1)
	reason := strings.NewReplacer("AgentMessage", "Reasoning", "1797048002000", "1797048001000", "02Z", "01Z").Replace(msg)
	reply := strings.Replace(msg, "1797048000000", "1797048001000", 1)
	reasonUse := strings.Replace(use, `"output_tokens":120`, `"output_tokens":120,"reasoning_output_tokens":55`, 1)
	for _, tc := range []struct {
		name  string
		lines []string
		timed bool
	}{
		{"missing content counter", []string{msg, use}, true},
		{"legacy verified delta", []string{msg, snapshot}, true},
		{"legacy wrong delta", []string{msg, strings.Replace(snapshot, "100", "101", 1)}, false},
		{"reasoning included", []string{reason, reply, reasonUse}, true},
		{"reasoning alone", []string{reason, reasonUse}, false},
		{"missed reasoning", []string{reply, reasonUse}, false},
		{"message already timed", []string{messageLine, use}, false},
		{"changed turn", []string{msg, strings.Replace(use, "turn-A", "turn-B", 1)}, false},
		{"no response turn", []string{msg, strings.Replace(use, `"turn_id":"turn-A",`, "", 1)}, false},
		{"late usage", []string{msg, strings.Replace(use, "02.01", "03.1", 1)}, false},
		{"early usage", []string{msg, strings.Replace(use, "02.01", "01.9", 1)}, false},
		{"output not complete", []string{msg, `{"type":"event_msg","payload":{"type":"turn_aborted"}}`, use}, false},
		{"tool ran", []string{msg, `{"type":"response_item","payload":{"type":"function_call_output"}}`, use}, false},
		{"retry", []string{msg, `{"type":"event_msg","payload":{"type":"stream_error"}}`, use}, false},
		{"stale reasoning", []string{reason, `{"type":"response_item","payload":{"type":"function_call"}}`, reply, reasonUse}, false},
		{"invalid timestamp", []string{strings.Replace(msg, "02Z", "09Z", 1), use}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := Parser{Tool: Codex, Cursor: Cursor{Session: "session", Start: true}}
			p.Parse([]byte(start))
			var event *Event
			for _, line := range tc.lines {
				// Simulate a separate scan for each event.
				data, err := json.Marshal(p.Cursor)
				if err != nil || strings.Contains(string(data), "turn-A") || strings.Contains(string(data), "PRIVATE") {
					t.Fatal("unsafe cursor")
				}
				p = Parser{Tool: Codex}
				if err := json.Unmarshal(data, &p.Cursor); err != nil {
					t.Fatal(err)
				}
				event, err = p.Parse([]byte(line))
				if err != nil {
					t.Fatal(err)
				}
			}
			if event == nil || (p.Timing != nil) != tc.timed {
				t.Fatal("incorrect timing", event, p.Timing)
			}
			if tc.timed && (p.Timing.Clock != ItemClock || p.Timing.Millis != 2000 || p.Timing.EventID != event.ID) {
				t.Fatal(p.Timing)
			}
			if p.Cursor.Item != nil {
				t.Fatal("clock reused by next response")
			}
		})
	}
}

func TestCodexCompletionCannotOverwriteItemsOrTimeTools(t *testing.T) {
	const start = `{"type":"event_msg","timestamp":"2026-12-12T04:00:00Z","payload":{"type":"task_started","turn_id":"turn-A"}}`
	const use = `{"type":"token_usage_record","timestamp":"2026-12-12T04:00:02.01Z","payload":{"turn_id":"turn-A","response_id":"response","usage":{"input_tokens":100,"output_tokens":120}}}`
	const end = `{"type":"event_msg","timestamp":"2026-12-12T04:00:02.02Z","payload":{"type":"task_complete","turn_id":"turn-A","duration_ms":2020,"time_to_first_token_ms":500}}`
	for _, kind := range []string{"AgentMessage", "CommandExecution", "McpToolCall"} {
		p := Parser{Tool: Codex, Cursor: Cursor{Session: "session"}}
		item := strings.NewReplacer(`,"content_token_count":120`, "", "AgentMessage", kind).Replace(messageLine)
		for _, line := range []string{start, item, use} {
			if _, err := p.Parse([]byte(line)); err != nil {
				t.Fatal(err)
			}
		}
		if (p.Timing != nil) != (kind == "AgentMessage") {
			t.Fatal(kind, p.Timing)
		}
		if _, err := p.Parse([]byte(end)); err != nil || p.Timing != nil || p.Boundary == nil || p.Boundary.FirstMS != 500 {
			t.Fatal("unexpected fallback", kind, err, p.Timing, p.Boundary)
		}
	}
}

func TestWeightsAcrossAnswers(t *testing.T) {
	var b ActivityBuilder
	add := func(turn string, kind ClockKind, n, ms, wait int64) {
		b.Add("session", Boundary{Turn: turn}, Sample{Record: Record{Tool: Claude, Counts: Counts{Output: n}}, Clock: kind, GenerationMS: ms, FirstMS: wait})
	}
	add("a", RequestClock, 250, 5000, 0)
	add("a", RequestClock, 250, 15000, 0)
	a := b.Build()
	if v, ok := a.Total.Speed(); !ok || v != 25 || !a.Total.IncludesWait() {
		t.Fatal("elapsed weighting", a.Total)
	}
	add("b", ThinkingClock, 300, 2000, 500)
	add("c", ThinkingClock, 100, 3000, 1500)
	a = b.Build()
	for _, m := range []Metrics{a.Total, a.ByTool[Claude], a.Sessions[0].Metrics} {
		if v, ok := m.Speed(); !ok || v != 80 || m.IncludesWait() || m.Timed != 2 || m.TimedQuestions != 2 || m.RequestSamples() != 2 || m.Total() != 900 {
			t.Fatal("mixed clocks", m)
		}
		if n, ok := m.FirstTokenMS(); !ok || n != 1000 {
			t.Fatal(n, ok)
		}
	}
}
