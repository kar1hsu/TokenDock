package usage

import (
	"strings"
	"testing"
	"time"
)

func TestSingleResponseTiming(t *testing.T) {
	const (
		start = `{"type":"event_msg","timestamp":"2026-12-12T04:00:00Z","payload":{"type":"task_started","turn_id":"a"}}`
		usage = `{"type":"token_usage_record","timestamp":"2026-12-12T04:00:02.49Z","payload":{"response_id":"one","turn_id":"a","usage":{"input_tokens":1900,"cached_input_tokens":1700,"output_tokens":81}}}`
		old   = `{"type":"event_msg","timestamp":"2026-12-12T04:00:02.49Z","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":1900,"output_tokens":81},"last_token_usage":{"input_tokens":1900,"output_tokens":81}}}}`
		end   = `{"type":"event_msg","timestamp":"2026-12-12T04:00:02.5Z","payload":{"type":"task_complete","turn_id":"a","duration_ms":2500,"time_to_first_token_ms":500}}`
	)
	for _, tc := range []struct {
		name  string
		want  bool
		lines []string
	}{
		{"modern", true, []string{start, usage, end}},
		{"unknown optional turn total", false, []string{start, strings.Replace(usage, `"usage":`, `"turn_token_usage":"unavailable","usage":`, 1), end}},
		{"additional turn usage", false, []string{start, strings.Replace(usage, `"usage":`, `"turn_token_usage":{"input_tokens":2000,"output_tokens":99},"usage":`, 1), end}},
		{"mismatched legacy delta", false, []string{start, usage, strings.ReplaceAll(old, `1900`, `2000`), end}},
		{"missing response turn", false, []string{start, strings.Replace(usage, `"turn_id":"a",`, "", 1), end}},
		{"retry", false, []string{start, `{"type":"event_msg","payload":{"type":"stream_error"}}`, usage, end}},
		{"legacy", true, []string{start, old, end}},
		{"same response both formats", true, []string{start, usage, old, end}},
		{"other spelling", true, []string{strings.Replace(start, "task_", "turn_", 1), usage, strings.Replace(end, "task_", "turn_", 1)}},
		{"word in content", true, []string{start, `{"type":"response_item","payload":{"type":"message","content":"tool_call"}}`, usage, end}},
		{"absent start", false, []string{usage, end}},
		{"absent usage", false, []string{start, end}},
		{"multiple responses", false, []string{start, usage, strings.Replace(usage, `"one"`, `"two"`, 1), end}},
		{"tool", false, []string{start, `{"type":"response_item","payload":{"type":"function_call"}}`, usage, end}},
		{"tool close", false, []string{start, usage, `{"type":"event_msg","payload":{"type":"exec_command_end"}}`, end}},
		{"abort", false, []string{start, usage, `{"type":"event_msg","payload":{"type":"turn_aborted"}}`, end}},
		{"changed context", false, []string{start, usage, `{"type":"turn_context","payload":{"turn_id":"b"}}`, end}},
		{"wrong turn", false, []string{start, usage, strings.Replace(end, `"a"`, `"b"`, 1)}},
		{"unknown first token", false, []string{start, usage, strings.Replace(end, ":500", ":null", 1)}},
		{"negative", false, []string{start, usage, strings.Replace(end, ":500", ":-1", 1)}},
		{"failure", false, []string{start, usage, strings.Replace(end, `"duration_ms"`, `"error":{},"duration_ms"`, 1)}},
		{"first token after end", false, []string{start, usage, strings.Replace(end, ":500", ":2600", 1)}},
		{"clock mismatch", false, []string{start, usage, strings.Replace(end, ":2500", ":8500", 1)}},
		{"unrelated delay", false, []string{start, strings.Replace(usage, "02.49", "01.65", 1), end}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := Parser{Tool: Codex, Cursor: Cursor{Start: true}}
			id := ""
			for _, l := range tc.lines {
				e, err := p.Parse([]byte(l))
				if err != nil {
					t.Fatal(err)
				}
				if e != nil && (id == "" || !e.Legacy) {
					id = e.ID
				}
			}
			if tc.want != (p.Timing != nil) || tc.want && (p.Timing.EventID != id || p.Timing.Millis != 2000) {
				t.Fatalf("unexpected timing %+v", p.Timing)
			}
			p.Parse(nil)
			if p.Timing != nil || p.Cursor.Window != nil {
				t.Fatal("reused a completed window")
			}
		})
	}
}

func TestFixedMinuteRates(t *testing.T) {
	now := time.Date(2026, 12, 13, 0, 0, 59, 0, time.UTC)
	at := func(age time.Duration, tool Tool, output, ms int64) Sample {
		return Sample{Record: Record{At: now.Add(-age).UnixMilli(), Tool: tool, Project: Project{ID: "p"}, Model: "model", Counts: Counts{Input: 1900, Output: output, Read: 1700, Reason: 10}}, GenerationMS: ms}
	}
	samples := []Sample{
		at(0, Codex, 81, 2000), at(59*time.Second, Codex, 61, 500),
		at(30*time.Second, Claude, 15, 0), at(15*time.Second, Gravity, 21, 0),
		at(time.Minute, Claude, 50, 0), at(RateHistory-time.Second, Codex, 12, 0),
		at(RateHistory-time.Second+time.Millisecond, Gravity, 20, 0), at(-time.Millisecond, Codex, 30, 100),
	}
	r := Filter{}.Rates(samples, now)
	if r.ByModel["model"] != r.Current() || r.ByProject[Project{ID: "p"}] != r.Current() {
		t.Fatal("per-model and project rates do not match the filtered total")
	}
	if n, ok := r.Current().Generation(); !ok || n != 56 || r.Current().Timed != 2 || r.Current().Responses != 4 ||
		r.Current().Total() != 7778 || r.Points[RatePoints-2].Total() != 1950 || r.Points[0].Total() != 1912 {
		t.Fatalf("calendar minute %+v", r)
	}
	if _, ok := r.ByTool[Claude].Generation(); ok || r.ByTool[Claude].Total() != 1915 {
		t.Fatal("untimed response")
	}
	if got := (Filter{Tool: Gravity, Model: "model", Project: "p"}).Rates(samples, now).Current().Total(); got != 1921 {
		t.Fatal(got)
	}
	for _, f := range []Filter{{Model: "other"}, {Project: "other"}} {
		if f.Rates(samples, now).Current().Responses != 0 {
			t.Fatal("wrong filter")
		}
	}
	if !NextRateChange(samples[:2], now).Equal(now.Add(time.Second)) ||
		!NextRateChange(samples[5:6], now).Equal(now.Add(time.Second)) || !NextRateChange(samples[6:7], now).IsZero() ||
		!NextRateChange(samples[7:], now).Equal(now.Add(time.Millisecond)) || !NextRateChange(nil, now).IsZero() {
		t.Fatal("incorrect timer boundary")
	}
	partial := samples[0]
	partial.Partial = true
	single := samples[0]
	single.Output = 1
	if _, ok := (Filter{}).Rates([]Sample{partial, single}, now).Current().Generation(); ok {
		t.Fatal("insufficient output")
	}
}

func TestRefreshDoesNotRebucketPreviousMinutes(t *testing.T) {
	t0 := time.Date(2026, 12, 13, 0, 0, 0, 0, time.FixedZone("local", 8*3600))
	var data []Sample
	for _, seconds := range []int{-120, -91, -60, -1, 0, 5, 35} {
		data = append(data, Sample{Record: Record{At: t0.Add(time.Duration(seconds) * time.Second).UnixMilli(), Counts: Counts{Input: 1, Output: 2}}, GenerationMS: int64(200 + seconds)})
	}
	before := Filter{}.Rates(data, t0.Add(5*time.Second))
	after := Filter{}.Rates(data, t0.Add(35*time.Second))
	if before.Minute != t0 || before.Minute != after.Minute || before.Current().Total() != 6 || after.Current().Total() != 9 {
		t.Fatal("only the open minute should accumulate", before, after)
	}
	for i := 0; i < RatePoints-1; i++ {
		if before.Points[i] != after.Points[i] {
			t.Fatal("history moved inside a minute", i)
		}
	}
	next := Filter{}.Rates(data, t0.Add(time.Minute))
	for i := 1; i < RatePoints; i++ {
		if next.Points[i-1] != after.Points[i] {
			t.Fatal("expected exactly one shift", i)
		}
	}
	if !NextRateChange(data, t0.Add(35*time.Second)).Equal(t0.Add(time.Minute)) {
		t.Fatal("unnecessary wakeup before boundary")
	}
}
