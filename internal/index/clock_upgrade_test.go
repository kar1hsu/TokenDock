package index

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

const ccStart = `{"type":"user","sessionId":"session-secret","uuid":"prompt-secret","timestamp":"2026-12-12T03:59:30Z"}
{"type":"api-request","id":"ref-secret","sessionId":"session-secret","timestamp":"2026-12-12T03:59:31Z"}
`
const ccFirst = `{"type":"assistant","sessionId":"session-secret","requestRef":"ref-secret","parentUuid":"prompt-secret","apiBlockIndex":0,"timestamp":"2026-12-12T03:59:33Z","thinkingDurationMs":1500,"message":{"id":"reply-secret","model":"claude-sonnet-4-6","content":[{"type":"thinking","thinking":"PRIVATE"}],"usage":{"input_tokens":80,"output_tokens":240},"stop_reason":"end_turn"}}
`
const ccEnd = `{"type":"assistant","sessionId":"session-secret","requestRef":"ref-secret","apiBlockIndex":1,"timestamp":"2026-12-12T03:59:35.5Z","message":{"id":"reply-secret","model":"claude-sonnet-4-6","content":[{"type":"text","text":"PRIVATE"}],"usage":{"input_tokens":80,"output_tokens":240},"stop_reason":"end_turn"}}
`

func TestClaudeTimingBlockCorrectionAndPrivacy(t *testing.T) {
	s, home := setup(t)
	ctx := t.Context()
	check(t, s.Enable(ctx, usage.Claude, ""))
	file := save(t, home, ".claude/projects/project/session.jsonl", ccStart)
	scan(t, s, usage.Claude)
	appendText(t, file, ccFirst)
	scan(t, s, usage.Claude)
	first, err := s.Reports(ctx, now)
	check(t, err)
	if n, ok := first.Activity.Total.Generation(); !ok || n != 160 {
		t.Fatal(n, ok)
	}
	appendText(t, file, ccEnd)
	scan(t, s, usage.Claude)
	save(t, home, ".claude/projects/project/subagents/agent-same.jsonl", ccStart+ccFirst+ccEnd)
	scan(t, s, usage.Claude)
	second, err := s.Reports(ctx, now)
	check(t, err)
	m := second.Activity.Total
	if n, ok := m.Generation(); !ok || n != 60 || m.Totals != first.Activity.Total.Totals || m.Responses != 1 || m.Timed != 1 || m.Total() != 320 || m.Questions != 1 || m.Cost.Priced != 1 {
		t.Fatal("block counted twice", m)
	}
	if ms, ok := m.FirstTokenMS(); !ok || ms != 500 || m.FirstSamples != 1 {
		t.Fatal(ms, ok, m)
	}
	if len(second.Recent) != 1 || second.Recent[0].GenerationMS != 4000 {
		t.Fatal(second.Recent)
	}
	var raw string
	check(t, s.db.QueryRow("SELECT group_concat(cursor) FROM files").Scan(&raw))
	if strings.Contains(raw, "PRIVATE") || strings.Contains(raw, "secret") {
		t.Fatal("raw data reached the cursor")
	}
	// Changing a winning record without its original clock cannot retain
	// the stale speed. A late first block cannot displace the correction.
	other := filepath.Join(home, ".claude/projects/project/subagents/agent-same.jsonl")
	check(t, os.Remove(other))
	appendText(t, file, strings.NewReplacer("35.5Z", "36Z", `"end_turn"`, `"error"`, "240", "250").Replace(ccEnd)+ccFirst)
	scan(t, s, usage.Claude)
	third, err := s.Reports(ctx, now)
	check(t, err)
	if third.Activity.Total.HasSpeed() || third.Activity.Total.Total() != 330 {
		t.Fatal("stale timing", third.Activity.Total)
	}
}

func TestClockUsesBestExactCopyWithoutRecounting(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	check(t, s.Enable(ctx, usage.Claude, ""))
	// Force the first (winning) file to lack the thinking duration.
	first, second := ".claude/projects/project/a.jsonl", ".claude/projects/project/b.jsonl"
	key := func(path string) string { return usage.Digest(s.salt, filepath.Join(home, path)) }
	if key(first) > key(second) {
		first, second = second, first
	}
	save(t, home, first, ccStart+strings.Replace(ccFirst, "1500", "0", 1)+ccEnd)
	assert := func(wantDecode bool) {
		t.Helper()
		scan(t, s, usage.Claude)
		r, err := s.Reports(ctx, now)
		check(t, err)
		m := r.Activity.Total
		speed, timed := m.Generation()
		if timed != wantDecode || timed && speed != 60 || m.IncludesWait() == wantDecode ||
			m.Total() != 320 || m.Cost.Priced != 1 || m.Responses != 1 || len(r.Recent) != 1 {
			t.Fatal("duplicate changed accounting or selected wrong clock", m, speed, timed)
		}
	}
	assert(false)
	other := save(t, home, second, ccStart+ccFirst+ccEnd)
	assert(true)
	check(t, os.Remove(other))
	assert(false)
	// Same message ID, but a different amount or model must not contribute.
	save(t, home, second, strings.ReplaceAll(ccStart+ccFirst+ccEnd, "240", "230"))
	assert(false)
	save(t, home, second, strings.ReplaceAll(ccStart+ccFirst+ccEnd, "claude-sonnet-4-6", "other-model"))
	assert(false)
}

func TestTimingMigrationPreservesUsageAndFillsOldClocks(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	for _, tool := range usage.Tools {
		check(t, s.Enable(ctx, tool, ""))
	}
	save(t, home, ".claude/projects/project/session.jsonl", ccStart+ccFirst+ccEnd)
	save(t, home, gravityTranscript, gravityLines)
	buildNative(t, filepath.Join(home, gravityNative), 2000)
	// Codex has an output interval, no message token count, and an
	// independent first-token wait on its multi-response turn.
	save(t, home, ".codex/sessions/rollout-one.jsonl", ctxLine+
		`{"type":"event_msg","timestamp":"2026-12-12T03:59:55Z","payload":{"type":"item_completed","turn_id":"T","item":{"type":"AgentMessage"},"started_at_ms":1797047993000,"completed_at_ms":1797047995000}}
{"type":"token_usage_record","timestamp":"2026-12-12T03:59:55.1Z","payload":{"turn_id":"T","response_id":"r1","usage":{"input_tokens":50,"output_tokens":120}}}
{"type":"token_usage_record","timestamp":"2026-12-12T03:59:58.1Z","payload":{"turn_id":"T","response_id":"r2","usage":{"input_tokens":20,"output_tokens":100}}}
{"type":"event_msg","timestamp":"2026-12-12T03:59:59Z","payload":{"type":"task_complete","turn_id":"T","duration_ms":10000,"time_to_first_token_ms":750}}
`)
	for _, tool := range usage.Tools {
		scan(t, s, tool)
	}
	before, err := s.Reports(ctx, now)
	check(t, err)
	if n, ok := before.Activity.ByTool[usage.Codex].FirstTokenMS(); !ok || n != 750 || before.Activity.ByTool[usage.Codex].FirstSamples != 1 {
		t.Fatal("turn wait counted twice", n, ok)
	}
	_, err = s.db.Exec(`DELETE FROM generation_times;
	ALTER TABLE generation_times DROP COLUMN clock;
	ALTER TABLE generation_times DROP COLUMN first_ms;
	ALTER TABLE turn_info DROP COLUMN first_ms;
	UPDATE files SET version=CASE tool WHEN 'codex' THEN 5 ELSE 4 END;
	DROP TRIGGER gravity_defaults;
	DROP TABLE gravity_projects;
	DROP TABLE workspace_sources;
	DROP TABLE gravity_steps;
	DROP TABLE gravity_sync;
	DROP TABLE native_sources;`)
	check(t, err)
	check(t, s.Close())
	next, err := Open(filepath.Join(home, "local # data"), home)
	check(t, err)
	defer next.Close()
	status, err := next.Status(ctx, usage.Gravity)
	check(t, err)
	if !status.NativeTiming || !status.ProjectLinks || !status.Authorized {
		t.Fatal("missing new options for a default source", status)
	}
	old, err := next.Reports(ctx, now)
	check(t, err)
	if old.Activity.Total.Timed != 0 || old.Activity.Total.Totals != before.Activity.Total.Totals {
		t.Fatal(old.Activity.Total)
	}
	_, err = next.db.Exec(`CREATE TEMP TRIGGER keep_events BEFORE DELETE ON events BEGIN SELECT RAISE(ABORT,'deleted usage'); END;
	CREATE TEMP TRIGGER keep_tokens BEFORE UPDATE ON events BEGIN SELECT RAISE(ABORT,'updated usage'); END;`)
	check(t, err)
	for _, tool := range usage.Tools {
		status, err := next.Status(ctx, tool)
		check(t, err)
		if status.NeedsRegroup {
			t.Fatal("timing upgrade blocked first report", tool)
		}
		if p := scan(t, next, tool); p.Changed != 1 {
			t.Fatal(tool, p)
		}
		if p := scan(t, next, tool); p.Changed != 0 {
			t.Fatal("upgrade repeated", tool, p)
		}
	}
	r, err := next.Reports(ctx, now)
	check(t, err)
	if r.Activity.Total.Totals != before.Activity.Total.Totals || r.Activity.Total.Timed != 3 || r.Activity.Total.FirstSamples != 3 || r.Activity.Total.Questions != 3 {
		t.Fatal("lost usage", r.Activity.Total)
	}
	for tool, want := range map[usage.Tool]float64{usage.Codex: 60, usage.Claude: 60, usage.Gravity: 50} {
		if n, ok := r.Activity.ByTool[tool].Generation(); !ok || n != want {
			t.Fatal(tool, n, ok)
		}
	}
}
