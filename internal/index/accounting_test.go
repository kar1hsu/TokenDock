package index

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

func TestSplitDayAndResume(t *testing.T) {
	s, h := setup(t)
	check(t, s.Enable(t.Context(), usage.Codex, ""))
	previous := strings.ReplaceAll(legacy, "16:00:00Z", "15:59:59Z")
	today := strings.Replace(legacy, `"input_tokens":100`, `"input_tokens":160`, 1)
	path := save(t, h, ".codex/sessions/rollout-A.jsonl", ctxLine+previous+"\n"+previous)
	scan(t, s, usage.Codex)
	if sum(t, s) != 120 {
		t.Fatal("duplicate legacy snapshot")
	}
	appendText(t, path, "\n"+today[:60])
	scan(t, s, usage.Codex)
	if sum(t, s) != 120 {
		t.Fatal("counted an unfinished record")
	}
	appendText(t, path, today[60:])
	scan(t, s, usage.Codex)
	if sum(t, s) != 180 {
		t.Fatal("did not finish the last JSON object")
	}
	rows, err := s.Buckets(t.Context(), now)
	check(t, err)
	report := usage.Filter{Days: usage.Week}.Report(rows, now)
	if report.Slots[5].Total() != 120 || report.Slots[6].Total() != 60 ||
		report.Missing&usage.NoRead == 0 {
		t.Fatalf("lost midnight or missing-field metadata: %+v", report)
	}
	utc, err := s.Buckets(t.Context(), now.UTC())
	check(t, err)
	if r := (usage.Filter{Days: usage.Today}).Report(utc, now.UTC()); r.Total() != 0 {
		t.Fatal("timezone conversion used file time")
	}
	// Reload the final state in a fresh index to verify full and incremental
	// imports agree, including a last line without a trailing newline.
	fresh, err := Open(filepath.Join(h, "replay"), h)
	check(t, err)
	defer fresh.Close()
	check(t, fresh.Enable(t.Context(), usage.Codex, ""))
	scan(t, fresh, usage.Codex)
	if sum(t, fresh) != sum(t, s) {
		t.Fatal("incremental and fresh totals differ")
	}
}

func TestInterruptedImportAndRemoval(t *testing.T) {
	s, h := setup(t)
	check(t, s.Enable(t.Context(), usage.Claude, ""))
	var paths []string
	for i := 0; i < 8; i++ {
		paths = append(paths, save(t, h, fmt.Sprintf(".claude/projects/p/%d.jsonl", i), strings.Replace(cc, "msg-raw-id", fmt.Sprintf("m%d", i), 1)))
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	_, err := s.Scan(ctx, usage.Claude, func(p Progress) {
		if p.Done == 3 {
			cancel()
		}
	})
	if err != context.Canceled || sum(t, s) != 3*67 {
		t.Fatalf("checkpoint %v, %d", err, sum(t, s))
	}
	if p := scan(t, s, usage.Claude); p.Changed != 5 || sum(t, s) != 8*67 {
		t.Fatal("resume failed", p)
	}
	check(t, os.Remove(paths[2]))
	if p := scan(t, s, usage.Claude); p.Changed != 1 || sum(t, s) != 7*67 {
		t.Fatal("deletion not reconciled", p)
	}
}

func TestAntigravityVariantsAndMissingCounters(t *testing.T) {
	s, h := setup(t)
	check(t, s.Enable(t.Context(), usage.Gravity, ""))
	for _, v := range []string{"antigravity", "antigravity-ide", "antigravity-cli"} {
		base := ".gemini/" + v + "/brain/example/.system_generated/logs/"
		save(t, h, base+"transcript.jsonl", ag)
		save(t, h, base+"transcript_full.jsonl", ag+"\n"+`{"type":"CHECKPOINT","status":"DONE","step_index":3,"created_at":"2026-12-11T18:00:00Z"}`)
		save(t, h, base+"other.jsonl", strings.Replace(ag, "42", "99", 1))
	}
	p := scan(t, s, usage.Gravity)
	if p.Total != 6 || sum(t, s) != 3*108 {
		t.Fatal("unexpected variant counts", p, sum(t, s))
	}
	check(t, s.Clear(t.Context(), usage.Gravity))
	base := filepath.Join(h, "custom", "brain")
	save(t, base, "a/.system_generated/logs/transcript.jsonl", `{"type":"PLANNER_RESPONSE","status":"DONE","step_index":1,"credits":65}`)
	check(t, s.Enable(t.Context(), usage.Gravity, base))
	scan(t, s, usage.Gravity)
	st, err := s.Status(t.Context(), usage.Gravity)
	check(t, err)
	if st.LastEvent != 0 || st.Files != 1 || sum(t, s) != 0 {
		t.Fatalf("invented usage: %+v", st)
	}
}

func TestPartialClaudeReplacedByFinal(t *testing.T) {
	s, h := setup(t)
	check(t, s.Enable(t.Context(), usage.Claude, ""))
	part := strings.ReplaceAll(cc, `,"output_tokens":12`, "")
	final := strings.ReplaceAll(cc, `"message":{`, `"message":{"stop_reason":"end_turn",`)
	path := save(t, h, ".claude/projects/project/msg.jsonl", part)
	scan(t, s, usage.Claude)
	get := func() usage.Report {
		rows, err := s.Buckets(t.Context(), now)
		check(t, err)
		return usage.Filter{Days: usage.Today}.Report(rows, now)
	}
	if r := get(); r.Total() != 55 || !r.Partial {
		t.Fatal(r)
	}
	appendText(t, path, "\n"+final+"\n"+part)
	scan(t, s, usage.Claude)
	if r := get(); r.Total() != 67 || r.Partial {
		t.Fatal(r)
	}
}

func TestOnlyAllowListedRoots(t *testing.T) {
	for _, tc := range []struct {
		tool      usage.Tool
		path      string
		dir, want bool
	}{
		{usage.Codex, "2026/12/12/rollout-test.jsonl.zst", false, true},
		{usage.Codex, "auth.json", false, false},
		{usage.Codex, "../rollout-test.jsonl", false, false},
		{usage.Claude, "a/subagents/agent-x.jsonl", false, true},
		{usage.Claude, "a/session/subagents/agent-x.jsonl", false, true},
		{usage.Claude, "a/session/backups/stash.jsonl", false, false},
		{usage.Claude, "a/credentials.jsonl", false, false},
		{usage.Claude, "a/auth.jsonl", false, false},
		{usage.Claude, "a/history.jsonl", false, false},
		{usage.Gravity, "a/.system_generated/logs/transcript_full.jsonl", false, true},
		{usage.Gravity, "a/.system_generated/logs/internal.db", false, false},
		{usage.Gravity, "a/.system_generated/credentials", true, false},
	} {
		if ok := (Root{Tool: tc.tool}).Allow(filepath.FromSlash(tc.path), tc.dir); ok != tc.want {
			t.Error(tc.path, ok)
		}
	}
}

// Benchmark the common no-change path without opening any personal files.
func BenchmarkWarmScan(b *testing.B) {
	home, err := filepath.EvalSymlinks(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	s, err := Open(filepath.Join(home, "data"), home)
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	if err = s.Enable(b.Context(), usage.Codex, ""); err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 1000; i++ {
		dir := filepath.Join(home, ".codex", "sessions", "2026", "12", fmt.Sprintf("%02d", i%28+1))
		if err = os.MkdirAll(dir, 0700); err != nil {
			b.Fatal(err)
		}
		path := filepath.Join(dir, fmt.Sprintf("rollout-%d.jsonl", i))
		if err = os.WriteFile(path, []byte(ctxLine+strings.Replace(record, "raw-id", fmt.Sprint(i), 1)), 0600); err != nil {
			b.Fatal(err)
		}
	}
	before := time.Now()
	if p, err := s.Scan(b.Context(), usage.Codex, nil); err != nil || p.Changed != 1000 {
		b.Fatal(p, err)
	}
	first := time.Since(before)
	for b.Loop() {
		if p, err := s.Scan(b.Context(), usage.Codex, nil); err != nil || p.Total != 1000 || p.Changed != 0 || p.Skipped != 0 {
			b.Fatal(p, err)
		}
	}
	b.ReportMetric(float64(first.Microseconds())/1000, "initial-ms")
}

func TestCostUsesOnlyWinningResponsesBeforeHourlyAggregation(t *testing.T) {
	s, home := setup(t)
	ctx := t.Context()
	check(t, s.Enable(ctx, usage.Codex, ""))
	header := strings.Replace(ctxLine, "gpt-5", "gpt-6.2-sol", 1)
	first := strings.Replace(record, `"input_tokens":100`, `"input_tokens":160000`, 1)
	second := strings.Replace(first, "response-raw-id", "second", 1)
	save(t, home, ".codex/sessions/rollout-test.jsonl", header+first+"\n"+second+"\n")
	save(t, home, ".codex/archived_sessions/rollout-copy.jsonl", header+first+"\n")
	scan(t, s, usage.Codex)
	assert := func(count int) {
		t.Helper()
		snap, err := s.Reports(ctx, now)
		check(t, err)
		total := (usage.Filter{Days: usage.Today}).Report(snap.Rows, now)
		want := usage.Estimate{Input: int64(count) * (160000 - 70) * 2000, Read: int64(count) * 70 * 100, Output: int64(count) * 20 * 10000, Priced: count}
		if len(snap.Rows) != 1 || total.Cost != want || snap.Activity.Total.Cost != want || snap.Activity.Sessions[0].Answers[0].Cost != want {
			t.Fatalf("hour=%+v activity=%+v", total.Cost, snap.Activity.Total.Cost)
		}
	}
	assert(2)
	check(t, s.Pause(ctx, usage.Codex))
	snap, err := s.Reports(ctx, now)
	check(t, err)
	if snap.Activity.Total.Cost.Priced != 0 || snap.Rows[0].Cost.Priced != 2 {
		t.Fatal("incorrect active vs retained estimate")
	}
	check(t, s.Enable(ctx, usage.Codex, ""))
	assert(2)
	save(t, home, ".codex/sessions/rollout-test.jsonl", header+first+"\n")
	scan(t, s, usage.Codex)
	assert(1)
	check(t, s.Clear(ctx, usage.Codex))
	snap, err = s.Reports(ctx, now)
	check(t, err)
	if len(snap.Rows) != 0 || snap.Activity.Total.Cost != (usage.Estimate{}) {
		t.Fatal("cleared estimate retained")
	}
}
