package index

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

// Exercise regular log updates with an existing history, without reading
// anything outside an isolated application directory.
func BenchmarkActivityRefresh(b *testing.B) {
	home := b.TempDir()
	db, err := Open(filepath.Join(home, "local"), home)
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	ctx := b.Context()
	if err = db.Enable(ctx, usage.Codex, ""); err != nil {
		b.Fatal(err)
	}
	stamp := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	if _, err = db.db.ExecContext(ctx, `
 WITH RECURSIVE x(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM x WHERE n<250)
 INSERT INTO files SELECT 'codex','file-'||n,0,0,0,x'','{}',0,3 FROM x;
 WITH RECURSIVE q(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM q WHERE n<20)
 INSERT INTO turn_info(tool,file_id,turn_id,session_id,started,finished,duration) SELECT 'codex',file_id,file_id||'-t'||n,file_id||'-s',0,0,2500 FROM files CROSS JOIN q;
 WITH RECURSIVE r(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM r WHERE n<5)
 INSERT INTO events SELECT 'codex',file_id,turn_id||'-r'||n,turn_id,1797040800000-rowid*60000+n,0,0,'sample','local','Local',80,20,40,0,0,0,0,0 FROM turn_info CROSS JOIN r;
 INSERT INTO message_times SELECT 'codex',file_id,turn_id||'-m',turn_id,1797040800000-rowid*60000,1000,60,'sample','local','Local' FROM turn_info;
 `); err != nil {
		b.Fatal(err)
	}
	if _, err := db.Reports(ctx, stamp); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := db.db.ExecContext(ctx, "UPDATE turn_info SET duration=duration+1 WHERE tool='codex' AND file_id='file-1' AND turn_id='file-1-t1'"); err != nil {
			b.Fatal(err)
		}
		out, err := db.Reports(ctx, stamp)
		if err != nil || out.Activity.Total.Total() != 2500000 {
			b.Fatal(err)
		}
	}
}

func TestChangedTurnsEqualFullReplay(t *testing.T) {
	ctx := t.Context()
	store, home := setup(t)
	check(t, store.Enable(ctx, usage.Codex, ""))
	at := now
	// Re-running an unrestricted query is an independent check of which
	// turns, hourly buckets, and recent readings the fast path replaced.
	assertEqual := func(stage string) Reports {
		t.Helper()
		actual, err := store.Reports(ctx, at)
		check(t, err)
		store.reports = nil
		want, err := store.Reports(ctx, at)
		check(t, err)
		if !reflect.DeepEqual(actual, want) {
			t.Fatalf("%s: incremental and full replay disagree\n%+v\n%+v", stage, actual, want)
		}
		return actual
	}
	assertEqual("initial")
	file := save(t, home, ".codex/sessions/rollout-main.jsonl", ctxLine)
	entry := func(id, turn string, secs, input int) string {
		return fmt.Sprintf(`{"timestamp":%q,"type":"token_usage_record","payload":{"turn_id":%q,"response_id":%q,"usage":{"input_tokens":%d,"output_tokens":61}}}`+"\n", at.UTC().Add(time.Duration(secs)*time.Second).Format(time.RFC3339Nano), turn, id, input)
	}
	appendText(t, file, entry("a", "T", -18, 30)+entry("b", "X", -12, 90))
	scan(t, store, usage.Codex)
	before := assertEqual("two simultaneous questions")
	pointer := store.reports
	appendText(t, file, timedMessage(at.Add(-14*time.Second), "late-msg")+entry("a", "T", -17, 42))
	scan(t, store, usage.Codex)
	if _, err := store.Reports(ctx, at); err != nil || store.reports != pointer {
		t.Fatal("single-turn change rebuilt all answers", err)
	}
	assertEqual("late clock and correction")
	if before.Activity.Total.Total() != 242 || before.Activity.Total.Timed != 0 {
		t.Fatal("mutated existing snapshot")
	}
	// Same ID and turn reappears in an archive, then a copy under another
	// session wins. Either one must affect both the old and new owner.
	save(t, home, ".codex/archived_sessions/rollout-copy.jsonl", ctxLine+entry("a", "T", -16, 65))
	scan(t, store, usage.Codex)
	assertEqual("same-turn replay")
	save(t, home, ".codex/sessions/rollout-branch.jsonl", strings.Replace(ctxLine, "session-raw-id", "different-session", 1)+entry("a", "T", -15, 80))
	scan(t, store, usage.Codex)
	assertEqual("winning event moved to another session")
	appendText(t, file, entry("a", "T", -7, 82))
	scan(t, store, usage.Codex)
	assertEqual("winner changed back")
	aliases, err := store.Aliases(ctx)
	check(t, err)
	check(t, store.SetAlias(ctx, aliases[0].Project.ID, "Test"))
	assertEqual("group rename")
	check(t, store.Pause(ctx, usage.Codex))
	assertEqual("pause")
	check(t, store.Enable(ctx, usage.Codex, ""))
	assertEqual("resume")
	at = at.Add(16 * time.Minute)
	assertEqual("trend expired")
	at = at.AddDate(0, 0, 32)
	assertEqual("local day rollover")
	check(t, store.Clear(ctx, usage.Codex))
	assertEqual("revocation")
}

func TestTrackingSurvivesConnectionReplacement(t *testing.T) {
	ctx := t.Context()
	store, home := setup(t)
	check(t, store.Enable(ctx, usage.Codex, ""))
	file := save(t, home, ".codex/sessions/rollout-reconnect.jsonl", ctxLine+record+"\n")
	scan(t, store, usage.Codex)
	first, err := store.Reports(ctx, now)
	check(t, err)
	// Close SQLite's idle connection, then restore the one-connection pool.
	store.db.SetMaxIdleConns(0)
	store.db.SetMaxIdleConns(1)
	appendText(t, file, timedMessage(now.Add(-time.Second), "reply"))
	scan(t, store, usage.Codex)
	last, err := store.Reports(ctx, now)
	check(t, err)
	if first.Activity.Total.Timed != 0 || last.Activity.Total.Timed != 1 || last.Activity.Total.Total() != 120 {
		t.Fatal("reconnect lost an update")
	}
	check(t, store.Clear(ctx, usage.Codex))
	var derived int
	check(t, store.db.QueryRow("SELECT (SELECT COUNT(*) FROM turn_info)+(SELECT COUNT(*) FROM events)+(SELECT COUNT(*) FROM message_times)").Scan(&derived))
	if derived != 0 {
		t.Fatal("reconnect lost cascading deletion")
	}
}
