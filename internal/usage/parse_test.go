package usage

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestCounters(t *testing.T) {
	tests := []struct {
		name   string
		tool   Tool
		raw    string
		counts Counts
	}{
		{"codex", Codex, `{"type":"token_usage_record","payload":{"response_id":"r1","model":"gpt-5","usage":{"input_tokens":100,"cached_input_tokens":70,"output_tokens":20,"reasoning_output_tokens":8},"turn_token_usage":{"input_tokens":900},"thread_token_usage":{"output_tokens":800}}}`, Counts{100, 20, 70, 0, 8, NoWrite}},
		{"claude", Claude, `{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":10,"cache_read_input_tokens":40,"cache_creation_input_tokens":5,"output_tokens":12}}}`, Counts{55, 12, 40, 5, 0, NoReason}},
		{"gravity divided", Gravity, `{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","input_tokens":10,"cache_read_tokens":90,"output_tokens":8}`, Counts{100, 8, 90, 0, 0, NoWrite | NoReason}},
		{"gravity inclusive", Gravity, `{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","input_tokens":100,"cache_read_tokens":90,"output_tokens":8,"total_tokens":108,"thinking_tokens":6}`, Counts{100, 8, 90, 0, 6, NoWrite}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := Parser{Tool: tt.tool, Cursor: Cursor{Session: "test"}}
			e, err := p.Parse([]byte(`{"timestamp":"2026-12-11T16:00:00Z",` + tt.raw[1:]))
			if err != nil || e == nil || e.Counts != tt.counts {
				t.Fatalf("got %+v %v", e, err)
			}
		})
	}
}
func TestLegacySnapshots(t *testing.T) {
	p := Parser{Tool: Codex}
	p.Parse([]byte(`{"type":"session_meta","payload":{"id":"abc","cwd":"/Users/private/Example"}}`))
	p.Parse([]byte(`{"type":"turn_context","payload":{"model":"gpt-5","turn_id":"userturn"}}`))
	for i, test := range []struct {
		in   string
		want int64
		bad  bool
	}{
		{"100", 100, false}, {"100", 0, false}, {"160", 60, false}, {"80", 0, true}, {"85", 5, false},
	} {
		line := `{"type":"event_msg","timestamp":"2026-01-01T20:00:00Z","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":` + test.in + `,"output_tokens":0},"last_token_usage":{"input_tokens":15,"output_tokens":9}}}}`
		e, err := p.Parse([]byte(line))
		if (err != nil) != test.bad || test.want == 0 && e != nil || test.want != 0 && (e == nil || e.Total() != test.want || e.Model != "gpt-5" || e.Project.Name != "Example") {
			t.Fatalf("index %d: %+v %v", i, e, err)
		}
	}
	b, _ := json.Marshal(p.Cursor)
	for _, v := range []string{"userturn", "/Users/private/"} {
		if strings.Contains(string(b), v) {
			t.Fatal("cursor leaked metadata")
		}
	}
}
func TestNonUsage(t *testing.T) {
	for _, tool := range Tools {
		p := Parser{Tool: tool}
		for _, line := range []string{
			`{"type":"user","content":"assistant usage PLANNER_RESPONSE token_count"}`,
			`{"type":"event_msg","payload":{"type":"token_count","info":null}}`,
			`{"type":"PLANNER_RESPONSE","status":"DONE","step_index":0,"content":"ignore this text"}`,
		} {
			e, _ := p.Parse([]byte(line))
			if e != nil {
				t.Fatalf("counted non-usage in %s", tool)
			}
		}
	}
	for _, v := range []string{"-10", "9223372036854775807", "null"} {
		p := Parser{Tool: Claude}
		e, err := p.Parse([]byte(`{"type":"assistant","timestamp":"2026-01-01T00:00:00Z","message":{"id":"a","usage":{"input_tokens":` + v + `,"output_tokens":5}}}`))
		if e != nil || err == nil {
			t.Errorf("accepted invalid count %s", v)
		}
	}
}
func TestReport(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	var rows []Bucket
	for i, tool := range Tools {
		rows = append(rows, Bucket{Tool: tool, Day: "2026-12-12", Hour: 0, Project: Project{"a", "A"}, Model: "same", Totals: Totals{Counts: Counts{Input: []int64{120, 67, 108}[i]}}})
	}
	rows = append(rows, Bucket{Tool: Codex, Day: "2026-12-05", Hour: 15, Project: Project{"b", "B"}, Totals: Totals{Counts: Counts{Output: 17}}})
	for _, tt := range []struct {
		f    Filter
		want int64
	}{
		{Filter{Days: Today}, 295}, {Filter{Days: Month}, 312}, {Filter{Days: Week}, 295}, {Filter{Days: Week, Tool: Claude}, 67}, {Filter{Days: Month, Project: "b"}, 17}, {Filter{Days: Month, Model: "same"}, 295},
	} {
		if got := tt.f.Report(rows, now).Total(); got != tt.want {
			t.Errorf("got %d for %+v", got, tt.f)
		}
	}
}

func TestMissingHoursAndExplicitZero(t *testing.T) {
	now := time.Date(2026, 12, 12, 18, 0, 0, 0, time.UTC)
	r := Filter{Days: Today}.Report([]Bucket{
		{Tool: Codex, Day: "2026-12-12", Hour: 1},
		{Tool: Codex, Day: "2026-12-12", Hour: 24, Totals: Totals{Counts: Counts{Input: 42}}},
	}, now)
	if r.Recorded[0] || !r.Recorded[1] || r.Total() != 0 || len(r.ByTool) != 1 {
		t.Fatalf("zero and unreported hours not distinct: %+v", r)
	}
}

func TestConservativeCounters(t *testing.T) {
	for _, tc := range []struct {
		tool Tool
		line string
	}{
		{Codex, `{"type":"token_usage_record","payload":{"response_id":"r","usage":{"input_tokens":3,"cached_input_tokens":4,"output_tokens":1}}}`},
		{Codex, `{"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":300,"output_tokens":50}}}}`},
		{Gravity, `{"type":"PLANNER_RESPONSE","status":"DONE","step_index":2,"input_tokens":5,"output_tokens":4,"cache_read_tokens":3,"total_tokens":100}`},
		{Claude, `{"type":"assistant","message":{"id":"a","usage":{"input_tokens":1,"output_tokens":2,"cache_read_input_tokens":9223372036854775807}}}`},
	} {
		p := Parser{Tool: tc.tool, Cursor: Cursor{Session: "abc"}}
		e, err := p.Parse([]byte(`{"timestamp":"2026-12-11T16:00:00Z",` + tc.line[1:]))
		if e != nil || err != ErrIncomplete {
			t.Errorf("expected a gap for %s, got %+v and %v", tc.tool, e, err)
		}
	}
}
