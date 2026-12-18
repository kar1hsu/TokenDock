package monitor

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kar1hsu/TokenDock/internal/index"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

func TestDefaultMetadataOptionsRemainIndependent(t *testing.T) {
	ctx := t.Context()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, "data")
	db, err := index.Open(dir, home)
	if err != nil {
		t.Fatal(err)
	}
	var latest *Snapshot
	newWorker := func(db *index.Store) *Worker {
		return New(db, nil, func(s *Snapshot) { latest = s })
	}
	w := newWorker(db)
	run := func(action Action, enabled, native bool) {
		t.Helper()
		if err := w.configure(ctx, Command{Tool: usage.Gravity, Action: action}); err != nil {
			t.Fatal(err)
		}
		source := latest.Sources[usage.Gravity]
		if source.Enabled != enabled || source.NativeTiming != native {
			t.Fatal(action, source.Status)
		}
	}
	run(Enable, true, true)
	if !latest.Sources[usage.Gravity].ProjectLinks {
		t.Fatal("default source missing workspace links")
	}
	run(DisableProjectLinks, true, true)
	run(DisableNativeTiming, true, false)
	if err := w.configure(ctx, Command{Tool: usage.Claude, Action: EnableNativeTiming}); err != index.ErrFolder {
		t.Fatal("unrelated tool granted native access", err)
	}
	initial := latest
	run(EnableNativeTiming, true, true)
	if latest.Sources[usage.Gravity].ProjectLinks {
		t.Fatal("timing grant expanded scope")
	}
	if err := w.configure(ctx, Command{Tool: usage.Codex, Action: EnableProjectLinks}); err != index.ErrFolder {
		t.Fatal("unrelated tool enabled workspace access")
	}
	run(EnableProjectLinks, true, true)
	run(Pause, false, true)
	if initial.Sources[usage.Gravity].NativeTiming || len(db.Roots(latest.Sources[usage.Gravity].Status)) != 0 {
		t.Fatal("mutated prior snapshot or exposed paused source")
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = index.Open(dir, home)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	w = newWorker(db)
	run(Refresh, false, true)
	if !latest.Sources[usage.Gravity].ProjectLinks {
		t.Fatal("lost explicit workspace grant")
	}
	run(DisableNativeTiming, false, false)
	if !latest.Sources[usage.Gravity].ProjectLinks {
		t.Fatal("unrelated grant revoked")
	}
	run(DisableProjectLinks, false, false)
	run(Enable, true, false)
	if latest.Sources[usage.Gravity].ProjectLinks {
		t.Fatal("revocation lost")
	}
	run(EnableProjectLinks, true, false)
	run(EnableNativeTiming, true, true)
	run(Clear, false, false)
	if latest.HasSources() {
		t.Fatal("grant survived clear")
	}
}

// Exercise the same serialized worker the windows use, with an isolated home
// and a controllable directory notification in place of an OS event.
func TestWorkerLifecycle(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	db, err := index.Open(filepath.Join(home, "data"), home)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	folder := filepath.Join(home, ".claude", "projects", "alpha")
	if err = os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(folder, "session.jsonl")
	at := time.Now().UTC().Format(time.RFC3339)
	write := func(in int) {
		t.Helper()
		row := fmt.Sprintf(`{"type":"assistant","timestamp":%q,"cwd":"/synthetic/foo","message":{"id":"a","model":"demo","stop_reason":"end_turn","usage":{"input_tokens":%d,"output_tokens":3}}}`, at, in)
		if err := os.WriteFile(file, []byte(row), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(1)
	ctx, cancel := context.WithCancel(t.Context())
	type job struct {
		stop   <-chan struct{}
		notify func()
		path   string
	}
	watched := make(chan job, 4)
	updates := make(chan *Snapshot, 64)
	w := New(db, func(ctx context.Context, r index.Root, changed func()) {
		watched <- job{ctx.Done(), changed, r.Path}
		<-ctx.Done()
	}, func(s *Snapshot) {
		select {
		case updates <- s:
		case <-ctx.Done():
		}
	})
	done := make(chan struct{})
	go func() { defer close(done); w.Run(ctx) }()
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("worker did not exit")
		}
	}()
	next := func(accept func(*Snapshot) bool) *Snapshot {
		t.Helper()
		timeout := time.After(5 * time.Second)
		var last *Snapshot
		for {
			select {
			case last = <-updates:
				if accept(last) {
					return last
				}
			case <-timeout:
				t.Fatalf("no matching snapshot, last %+v", last)
			}
		}
	}
	total := func(s *Snapshot) int64 {
		return usage.Filter{Days: usage.Week}.Report(s.Rows, s.Time).Total()
	}
	cmd := func(a Action) {
		t.Helper()
		if !w.Submit(Command{Action: a, Tool: usage.Claude}) {
			t.Fatal("command dropped")
		}
	}
	initial := next(func(s *Snapshot) bool { return !s.Time.IsZero() })
	if initial.HasSources() || len(initial.Rows) != 0 || len(watched) != 0 {
		t.Fatal("read or watched without consent")
	}
	if !w.Submit(Command{Action: Enable, Tool: usage.Claude, Folder: home}) {
		t.Fatal("dropped invalid command")
	}
	next(func(s *Snapshot) bool { return s.Error != "" && !s.HasSources() })
	cmd(Enable)
	first := next(func(s *Snapshot) bool { return total(s) == 4 && s.Error == "" })
	if initial.HasSources() || len(first.Aliases) != 1 || len(first.Recent) != 1 || first.Recent[0].Total() != 4 {
		t.Fatal("snapshot was mutated or project omitted")
	}
	var listener job
	select {
	case listener = <-watched:
	case <-time.After(5 * time.Second):
		t.Fatal("watch didn't start")
	}
	if listener.path != filepath.Dir(folder) {
		t.Fatal("incorrect watch root")
	}
	// Saving a price updates even a previously unpriced model without
	// a filesystem change. Confirm that the old snapshot stays immutable.
	rates := usage.Prices{Input: 1000, Output: 5000}
	w.Submit(Command{Action: SetPrice, Model: "demo", Price: rates})
	priced := next(func(s *Snapshot) bool { return s.Prices["demo"] == rates })
	if total(priced) != 4 || priced.Activity.Total.Cost.NanoUSD() != 16000 || priced.Rows[0].Cost != priced.Activity.Total.Cost || first.Rows[0].Cost.Unpriced != 1 {
		t.Fatal("pricing did not refresh both views")
	}
	write(12)
	listener.notify()
	next(func(s *Snapshot) bool { return total(s) == 15 && s.Rows[0].Cost.NanoUSD() == 27000 })
	w.Submit(Command{Action: ResetPrice, Model: "demo"})
	next(func(s *Snapshot) bool { return len(s.Prices) == 0 && total(s) == 15 && s.Rows[0].Cost.Unpriced == 1 })
	if total(first) != 4 || first.Recent[0].Total() != 4 {
		t.Fatal("previous results mutated")
	}
	w.Submit(Command{Action: Alias, ProjectID: first.Aliases[0].Project.ID, Title: "  Studio  "})
	next(func(s *Snapshot) bool { return len(s.Rows) == 1 && s.Rows[0].Project.Name == "Studio" })
	cmd(Pause)
	paused := next(func(s *Snapshot) bool { return !s.Sources[usage.Claude].Enabled && total(s) == 15 })
	if len(paused.Recent) != 0 {
		t.Fatal("paused source left in live readout")
	}
	select {
	case <-listener.stop:
	case <-time.After(5 * time.Second):
		t.Fatal("still watching paused source")
	}
	write(123)
	cmd(Refresh)
	next(func(s *Snapshot) bool { return !s.Sources[usage.Claude].Enabled && total(s) == 15 })
	cmd(Enable)
	next(func(s *Snapshot) bool { return total(s) == 126 })
	cmd(Clear)
	next(func(s *Snapshot) bool { return !s.HasSources() && len(s.Rows) == 0 && len(s.Aliases) == 0 })
	if _, err := os.Stat(file); err != nil {
		t.Fatal("original removed")
	}
}

func TestClockOnlyPublishesWhenRateChanges(t *testing.T) {
	start := time.Now().Truncate(time.Minute)
	var updates []*Snapshot
	w := New(nil, nil, func(s *Snapshot) { updates = append(updates, s) })
	w.state.Time = start
	w.state.Recent = []usage.Sample{{Record: usage.Record{At: start.UnixMilli(), Tool: usage.Claude, Counts: usage.Counts{Input: 10}}}}
	w.tick(start.Add(59 * time.Second))
	w.tick(start.Add(time.Minute))
	w.tick(start.Add(61 * time.Second))
	w.tick(start.Add(usage.RateHistory))
	w.tick(start.Add(usage.RateHistory * 2))
	if len(updates) != 2 || updates[0].Time != start || updates[0].Now() != start.Add(time.Minute) ||
		(usage.Filter{}).Rates(updates[0].Recent, updates[0].Now()).Current().Total() != 0 {
		t.Fatal("expiry or immutable clock", updates)
	}
}

func TestUpgradeDoesNotPublishReviewAsLatest(t *testing.T) {
	ctx := t.Context()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, "data")
	sessions := filepath.Join(home, ".codex", "sessions")
	if err := os.MkdirAll(sessions, 0700); err != nil {
		t.Fatal(err)
	}
	db, err := index.Open(dir, home)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Enable(ctx, usage.Codex, ""); err != nil {
		t.Fatal(err)
	}
	for i, header := range []string{`"id":"root"`, `"id":"child","parent_thread_id":"root"`} {
		entry := fmt.Sprintf(`{"type":"session_meta","payload":{%s}}
{"type":"token_usage_record","timestamp":"2026-12-12T10:01:0%dZ","payload":{"turn_id":"q%d","root_turn_id":"q0","response_id":"r%d","usage":{"input_tokens":10,"output_tokens":2}}}
`, header, i, i, i)
		if err := os.WriteFile(filepath.Join(sessions, fmt.Sprintf("rollout-%d.jsonl", i)), []byte(entry), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Scan(ctx, usage.Codex, nil); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	old, err := sql.Open("sqlite", filepath.Join(dir, "usage.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec("DROP TABLE turn_links; UPDATE files SET version=3"); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	up, err := index.Open(dir, home)
	if err != nil {
		t.Fatal(err)
	}
	defer up.Close()
	var last *Snapshot
	w := New(up, nil, func(s *Snapshot) {
		if s.Activity != nil && (len(s.Activity.Sessions) > 1 || s.Activity.Total.Questions > 1) {
			t.Fatal("stale review shown during upgrade")
		}
		last = s
	})
	if err := w.configure(ctx, Command{}); err != nil {
		t.Fatal(err)
	}
	if last == nil || !last.Sources[usage.Codex].Busy || last.Activity != nil {
		t.Fatal("expected progress before first report")
	}
	w.scan(ctx, true)
	if last.Sources[usage.Codex].NeedsRegroup || last.Activity == nil || last.Activity.Total.Questions != 1 || last.Activity.Total.Total() != 24 || last.Activity.Total.BackgroundTokens != 12 {
		t.Fatal("missing regrouped activity")
	}
}
