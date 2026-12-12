package index

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kar1hsu/TokenDock/internal/usage"
	"github.com/klauspost/compress/zstd"
)

// Simulate an already indexed 0.1.0 data directory. Adding speed support
// should not trigger a full reread or discard source grants and aliases.
func TestUpgradeExistingIndex(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	check(t, s.Enable(ctx, usage.Codex, ""))
	entry := strings.Replace(record, "2026-12-11T16:00:00Z", "2026-12-12T03:59:40Z", 1)
	path := save(t, home, ".codex/sessions/rollout-existing.jsonl", ctxLine+entry+"\n")
	scan(t, s, usage.Codex)
	aliases, err := s.Aliases(ctx)
	check(t, err)
	check(t, s.SetAlias(ctx, aliases[0].Project.ID, "Existing"))
	// This test database is isolated in t.TempDir(). Reproduce the old
	// schema, which lacked the optional timing table.
	_, err = s.db.ExecContext(ctx, "DROP TRIGGER expire_timing; DROP TABLE generation_times")
	check(t, err)
	check(t, s.Close())
	next, err := Open(filepath.Join(home, "local # data"), home)
	check(t, err)
	defer next.Close()
	if p := scan(t, next, usage.Codex); p.Total != 1 || p.Changed != 0 {
		t.Fatal("unnecessary cold scan", p)
	}
	rows, err := next.Recent(ctx, now)
	check(t, err)
	if len(rows) != 1 || rows[0].GenerationMS != 0 || rows[0].Project.Name != "Existing" || rows[0].Total() != 120 {
		t.Fatal("lost usage, alias, or incorrect backfill", rows)
	}
	appendText(t, path, `{"timestamp":"2026-12-12T03:59:54Z","type":"event_msg","payload":{"type":"task_started","turn_id":"next"}}
{"timestamp":"2026-12-12T03:59:56Z","type":"token_usage_record","payload":{"turn_id":"next","response_id":"new","usage":{"input_tokens":30,"output_tokens":61}}}
{"timestamp":"2026-12-12T03:59:56Z","type":"event_msg","payload":{"type":"task_complete","turn_id":"next","duration_ms":2000,"time_to_first_token_ms":500}}
`)
	scan(t, next, usage.Codex)
	rows, err = next.Recent(ctx, now)
	check(t, err)
	cur := (usage.Filter{Project: "alias/Existing"}).Rates(rows, now).Points[usage.RatePoints-2]
	if speed, ok := cur.Generation(); !ok || speed != 40 || cur.Total() != 211 || sum(t, next) != 211 {
		t.Fatal("new timing after upgrade", cur)
	}
	appendText(t, path, `{"timestamp":"2026-12-12T03:59:57Z","type":"token_usage_record","payload":{"turn_id":"next","response_id":"new","usage":{"input_tokens":30,"output_tokens":71}}}
`)
	scan(t, next, usage.Codex)
	rows, err = next.Recent(ctx, now)
	check(t, err)
	cur = (usage.Filter{}).Rates(rows, now).Points[usage.RatePoints-2]
	if _, ok := cur.Generation(); ok || cur.Total() != 221 {
		t.Fatal("stale timing after correction", cur)
	}
}

func TestRecentResumesWithoutDoubleCounting(t *testing.T) {
	ctx := t.Context()
	store, home := setup(t)
	check(t, store.Enable(ctx, usage.Codex, ""))
	const start = `{"type":"event_msg","timestamp":"2026-12-12T03:59:55Z","payload":{"type":"task_started","turn_id":"T"}}` + "\n"
	const end = `{"type":"event_msg","timestamp":"2026-12-12T03:59:57.5Z","payload":{"type":"task_complete","turn_id":"T","duration_ms":2500,"time_to_first_token_ms":500}}` + "\n"
	data := ctxLine + start + strings.ReplaceAll(record+"\n"+legacy+"\n", "2026-12-11T16:00:00Z", "2026-12-12T03:59:57.500Z")
	path := save(t, home, ".codex/sessions/rollout-test.jsonl", data)
	scan(t, store, usage.Codex)
	recent, err := store.Recent(ctx, now)
	check(t, err)
	if len(recent) != 1 || recent[0].GenerationMS != 0 || recent[0].Total() != 120 {
		t.Fatal(recent)
	}
	check(t, store.Close())

	// The completion may arrive in a later write, even across app restart.
	s, err := Open(filepath.Join(home, "local # data"), home)
	check(t, err)
	defer s.Close()
	appendText(t, path, end)
	scan(t, s, usage.Codex)
	get := func(at time.Time) []usage.Sample {
		rows, err := s.Recent(ctx, at)
		check(t, err)
		return rows
	}
	got := get(now)
	if len(got) != 1 || got[0].GenerationMS != 2000 || got[0].Model != "gpt-5" || got[0].Project.Name != "Example" {
		t.Fatalf("timing after restart %+v", got)
	}
	if speed, ok := (usage.Filter{}).Rates(got, now).Points[usage.RatePoints-2].Generation(); !ok || speed != 9.5 {
		t.Fatal(speed, ok)
	}
	enc, err := zstd.NewWriter(nil)
	check(t, err)
	archive := enc.EncodeAll([]byte(data+end), nil)
	enc.Close()
	save(t, home, ".codex/archived_sessions/rollout-test.jsonl.zst", string(archive))
	scan(t, s, usage.Codex)
	check(t, s.SetAlias(ctx, got[0].Project.ID, "Studio"))
	got = get(now)
	if len(got) != 1 || got[0].Project.ID != "alias/Studio" || got[0].GenerationMS != 2000 || sum(t, s) != 120 {
		t.Fatal("duplicate, timing or alias", got)
	}
	if len(get(now.Add(usage.RateHistory-2500*time.Millisecond))) != 0 || len(get(now.Add(-3*time.Second))) != 0 {
		t.Fatal("expired or future usage")
	}
	check(t, s.Pause(ctx, usage.Codex))
	if len(get(now)) != 0 || sum(t, s) != 120 {
		t.Fatal("pause should retain history only")
	}
	check(t, s.Clear(ctx, usage.Codex))
	var count int
	check(t, s.db.QueryRow("SELECT COUNT(*) FROM generation_times").Scan(&count))
	if count != 0 {
		t.Fatal("timings left after removal")
	}
}
