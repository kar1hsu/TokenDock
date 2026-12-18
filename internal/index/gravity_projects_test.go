package index

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

const summaryDB = gravityRoot + "conversation_summaries.db"
const exampleRoots = `["file:///secret/path/Example"]`

func catalogDB(t *testing.T, home string) *sql.DB {
	t.Helper()
	path := filepath.Join(home, summaryDB)
	check(t, os.MkdirAll(filepath.Dir(path), 0700))
	db, err := sql.Open("sqlite", path)
	check(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	_, err = db.Exec(`CREATE TABLE conversation_summaries (
  conversation_id TEXT PRIMARY KEY, workspace_uris TEXT, parent_conversation_id TEXT,
  project_id TEXT DEFAULT 'SAME_PROJECT', title TEXT DEFAULT 'PRIVATE_TITLE',summary BLOB)`)
	check(t, err)
	return db
}

func addCatalogRow(t *testing.T, db *sql.DB, id, workspace, parent string) {
	t.Helper()
	_, err := db.Exec(`INSERT OR REPLACE INTO conversation_summaries(conversation_id,workspace_uris,parent_conversation_id) VALUES(?,?,?)`, id, workspace, parent)
	check(t, err)
}

func gravitySession(t *testing.T, home, id string, child bool) string {
	t.Helper()
	body := gravityLines
	if child {
		_, body, _ = strings.Cut(body, "\n")
	}
	return save(t, home, strings.Replace(gravityTranscript, "/example/", "/"+id+"/", 1), body)
}

func TestDefaultGravityMetadataAcrossUpgrades(t *testing.T) {
	for _, tc := range []struct {
		name                                     string
		custom, paused, hadTiming, enabledTiming bool
	}{
		{name: "0.3 default"},
		{name: "0.3 custom", custom: true},
		{name: "0.4 timing on", hadTiming: true, enabledTiming: true},
		{name: "0.4 timing off", hadTiming: true},
		{name: "0.4 paused", hadTiming: true, enabledTiming: true, paused: true},
		{name: "0.4 custom", hadTiming: true, custom: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s, home := setup(t)
			dir := filepath.Join(home, "local # data")
			gravitySession(t, home, "example", false)
			db := catalogDB(t, home)
			addCatalogRow(t, db, "example", exampleRoots, "")
			buildNative(t, filepath.Join(home, gravityNative), 2000)
			folder := ""
			if tc.custom {
				// Even explicitly choosing the standard brain folder is
				// a directory-only authorization.
				folder = filepath.Join(home, gravityRoot, "brain")
			}
			check(t, s.Enable(ctx, usage.Gravity, folder))
			if tc.paused {
				check(t, s.Pause(ctx, usage.Gravity))
			}
			_, err := s.db.Exec(`DROP TRIGGER gravity_defaults; DROP TABLE gravity_projects; DROP TABLE workspace_sources;`)
			check(t, err)
			if !tc.hadTiming {
				_, err = s.db.Exec(`DROP TABLE gravity_steps; DROP TABLE gravity_sync; DROP TABLE native_sources;`)
				check(t, err)
			} else if !tc.enabledTiming {
				_, err = s.db.Exec(`DELETE FROM native_sources`)
				check(t, err)
			}
			check(t, s.Close())
			next, err := Open(dir, home)
			check(t, err)
			defer next.Close()
			metadata := !tc.custom
			st, err := next.Status(ctx, usage.Gravity)
			check(t, err)
			if st.Enabled == tc.paused || st.GravityMetadata() != metadata || st.Folder != folder {
				t.Fatal("incorrect migration", st)
			}
			if tc.paused && scan(t, next, usage.Gravity).Total != 0 {
				t.Fatal("read a paused source")
			}
			check(t, next.Enable(ctx, usage.Gravity, folder))
			scan(t, next, usage.Gravity)
			st, err = next.Status(ctx, usage.Gravity)
			check(t, err)
			if (st.LinkedSessions == 1) != metadata || (st.TimedSteps == 1) != metadata || sum(t, next) != 251 {
				t.Fatal("metadata or amount inconsistent with source scope", st)
			}
			// Simulate an existing index from the version with both switches off.
			check(t, next.Pause(ctx, usage.Gravity))
			_, err = next.db.Exec(`DELETE FROM native_sources; DELETE FROM workspace_sources;
				DELETE FROM generation_times; UPDATE files SET version=? WHERE tool='antigravity'`, groupingVersion(usage.Gravity))
			check(t, err)
			check(t, next.Close())
			again, err := Open(dir, home)
			check(t, err)
			defer again.Close()
			if p := scan(t, again, usage.Gravity); p.Total != 0 || sum(t, again) != 251 {
				t.Fatal("migration resumed a paused source or changed its usage")
			}
			_, err = again.db.Exec(`CREATE TEMP TRIGGER keep_events BEFORE DELETE ON events BEGIN SELECT RAISE(ABORT,'lost usage'); END;`)
			check(t, err)
			check(t, again.Enable(ctx, usage.Gravity, folder))
			scan(t, again, usage.Gravity)
			st, err = again.Status(ctx, usage.Gravity)
			check(t, err)
			if !st.Enabled || st.GravityMetadata() != metadata || (st.LinkedSessions == 1) != metadata || (st.TimedSteps == 1) != metadata || sum(t, again) != 251 {
				t.Fatal("incorrect scope or backfill after resume", st)
			}
		})
	}
}

// Same topology as a project with two main conversations and five workers.
// Reuse the old usage rows, including both copies of the same transcript.
func TestGravityProjectAndChildGrouping(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	check(t, s.Enable(ctx, usage.Gravity, ""))
	check(t, s.Enable(ctx, usage.Codex, ""))
	db := catalogDB(t, home)
	for i := 0; i < 3; i++ {
		id := fmt.Sprintf("main-%d", i)
		save(t, home, ".codex/sessions/rollout-"+id+".jsonl", strings.NewReplacer("session-raw-id", id, "response-raw-id", "resp-"+id).Replace(ctxLine+record+"\n"))
	}
	for i := 0; i < 7; i++ {
		id := fmt.Sprintf("agi-private-%d", i)
		gravitySession(t, home, id, i >= 2)
	}
	save(t, home, strings.ReplaceAll(strings.Replace(gravityTranscript, "example", "agi-private-0", 1), "_full", ""), gravityLines)
	addCatalogRow(t, db, "unindexed", exampleRoots, "")
	scan(t, s, usage.Codex)
	scan(t, s, usage.Gravity)
	old, err := s.Reports(ctx, now)
	check(t, err)
	if len(old.Activity.Sessions) != 10 || old.Activity.Total.Total() != 2117 {
		t.Fatal("unexpected initial count", old.Activity.Total)
	}
	_, err = s.db.Exec(`CREATE TEMP TRIGGER keep_accounting BEFORE UPDATE ON events BEGIN SELECT RAISE(ABORT,'touched usage');END;
 CREATE TEMP TRIGGER retain_usage BEFORE DELETE ON events BEGIN SELECT RAISE(ABORT,'lost usage');END;`)
	check(t, err)
	for i := 0; i < 7; i++ {
		parent := ""
		if i >= 2 {
			parent = "agi-private-0"
		}
		addCatalogRow(t, db, fmt.Sprintf("agi-private-%d", i), exampleRoots, parent)
	}
	if p := scan(t, s, usage.Gravity); p.Changed == 0 {
		t.Fatal("late links not detected")
	}
	read := func() Reports {
		t.Helper()
		live, err := s.Reports(ctx, now)
		check(t, err)
		s.reports = nil
		fresh, err := s.Reports(ctx, now)
		check(t, err)
		if !reflect.DeepEqual(live, fresh) {
			t.Fatal("incremental links differ from cold snapshot")
		}
		if live.Activity.Total.Totals != old.Activity.Total.Totals || live.Activity.Total.Responses != 10 || live.Activity.Total.Questions != 5 {
			t.Fatal("project mapping changed accounting", live.Activity.Total)
		}
		return live
	}
	grouped := read()
	st, err := s.Status(ctx, usage.Gravity)
	check(t, err)
	if !st.GravityMetadata() || st.TimedSteps != 0 || st.LinkedSessions != 2 || st.LinkedTasks != 5 || len(grouped.Activity.Sessions) != 5 {
		t.Fatal(st, len(grouped.Activity.Sessions))
	}
	project := grouped.Activity.Sessions[0].Home
	if project.Name != "Example" {
		t.Fatal(project)
	}
	var workers int
	for _, session := range grouped.Activity.Sessions {
		if session.Home != project || session.Questions != 1 {
			t.Fatal(session.Home, session.Questions)
		}
		if session.Tool == usage.Gravity && session.BackgroundThreads > 0 {
			workers += session.BackgroundThreads
			if session.Total() != 6*251 || session.BackgroundTokens != 5*251 || session.Answers[0].Total() != 251 || session.Unassigned != 5 {
				t.Fatal("guessed an answer or dropped background spend", session.Metrics)
			}
		}
	}
	if workers != 5 {
		t.Fatal(workers)
	}
	report := (usage.Filter{Days: usage.Today}).Report(grouped.Rows, now)
	if len(report.ByProject) != 1 || report.ByProject[project].Total() != 2117 {
		t.Fatal(report.ByProject)
	}
	for _, sample := range grouped.Recent {
		if sample.Project != project {
			t.Fatal("trend not mapped", sample.Project)
		}
	}
	if p := scan(t, s, usage.Gravity); p.Changed != 0 {
		t.Fatal("replayed unchanged links")
	}
	names, err := s.Aliases(ctx)
	check(t, err)
	if len(names) != 1 {
		t.Fatal(names)
	}
	check(t, s.SetAlias(ctx, project.ID, "Example alias"))
	for _, session := range read().Activity.Sessions {
		if session.Home.Name != "Example alias" {
			t.Fatal("alias not shared", session.Home)
		}
	}
	var stored string
	check(t, s.db.QueryRow("SELECT group_concat(session_id||project_id||project_name||root_session) FROM gravity_projects").Scan(&stored))
	for _, v := range []string{"agi-private", "PRIVATE", "/secret", "file://", "SAME_PROJECT"} {
		if strings.Contains(stored, v) {
			t.Fatal("stored native identifiers or other source fields")
		}
	}
	_, err = db.Exec(`DELETE FROM conversation_summaries`)
	check(t, err)
	scan(t, s, usage.Gravity)
	restored := read()
	if len(restored.Activity.Sessions) != 10 || len(grouped.Activity.Sessions) != 5 {
		t.Fatal("removed links changed earlier snapshot or lost rows")
	}
	for _, session := range restored.Activity.Sessions {
		if session.Tool == usage.Gravity && session.Home.ID != "unknown" {
			t.Fatal("native project retained")
		}
		if session.Tool == usage.Codex && session.Home.Name != "Example alias" {
			t.Fatal("lost unrelated alias")
		}
	}
}

// Read committed WAL data while the writer stays open. No sidecars or
// modifications on the client, and no need to touch either transcript.
func TestWorkspaceCatalogWALAndRevocation(t *testing.T) {
	s, home := setup(t)
	ctx := t.Context()
	db := catalogDB(t, home)
	_, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA wal_autocheckpoint=0`)
	check(t, err)
	gravitySession(t, home, "example", false)
	buildNative(t, filepath.Join(home, gravityNative), 2000)
	check(t, s.Enable(ctx, usage.Gravity, ""))
	scan(t, s, usage.Gravity)
	assert := func(want string) {
		t.Helper()
		r, err := s.Reports(ctx, now)
		check(t, err)
		x := r.Activity.Resolve(usage.Focus{})
		if x.Session == nil || x.Session.Home.Name != want || !x.HasSpeed() || x.Total() != 251 {
			t.Fatal(want, x)
		}
	}
	assert("未归属项目")
	addCatalogRow(t, db, "example", exampleRoots, "")
	files := func() map[string][]byte {
		t.Helper()
		path := filepath.Join(home, summaryDB)
		entries, err := os.ReadDir(filepath.Dir(path))
		check(t, err)
		out := map[string][]byte{}
		for _, item := range entries {
			if !item.IsDir() {
				out[item.Name()], err = os.ReadFile(filepath.Join(filepath.Dir(path), item.Name()))
				check(t, err)
			}
		}
		return out
	}
	before := files()
	if len(before["conversation_summaries.db-wal"]) == 0 {
		t.Fatal("missing test WAL")
	}
	scan(t, s, usage.Gravity)
	assert("Example")
	if !reflect.DeepEqual(before, files()) {
		t.Fatal("source DB, WAL or shared memory changed")
	}
	_, err = db.Exec(`BEGIN;UPDATE conversation_summaries SET workspace_uris='["file:///work/Uncommitted"]'`)
	check(t, err)
	scan(t, s, usage.Gravity)
	assert("Example")
	_, err = db.Exec(`ROLLBACK`)
	check(t, err)
	addCatalogRow(t, db, "example", `["file:///work/Renamed"]`, "")
	if p := scan(t, s, usage.Gravity); p.Changed == 0 {
		t.Fatal("stale workspace")
	}
	assert("Renamed")
	addCatalogRow(t, db, "example", `["file:///work/A","file:///work/B"]`, "")
	scan(t, s, usage.Gravity)
	assert("未归属项目")
	addCatalogRow(t, db, "example", exampleRoots, "")
	scan(t, s, usage.Gravity)
	assert("Example")
	names, err := s.Aliases(ctx)
	check(t, err)
	if len(names) != 1 || names[0].Project.Name != "Example" {
		t.Fatal(names)
	}
	check(t, s.SetAlias(ctx, names[0].Project.ID, "Workspace alias"))
	assert("Workspace alias")
	addCatalogRow(t, db, "example", "[]", "")
	scan(t, s, usage.Gravity)
	assert("未归属项目")
	if names, err = s.Aliases(ctx); err != nil || len(names) != 0 {
		t.Fatal("stale alias", err, names)
	}
	addCatalogRow(t, db, "example", exampleRoots, "")
	scan(t, s, usage.Gravity)
	assert("Workspace alias")
	check(t, s.Clear(ctx, usage.Gravity))
	var remaining int
	check(t, s.db.QueryRow("SELECT COUNT(*) FROM aliases").Scan(&remaining))
	if remaining != 0 {
		t.Fatal("cleared source retained unused aliases")
	}
	if !bytes.Equal(before["conversation_summaries.db"], files()["conversation_summaries.db"]) {
		t.Fatal("unexpected checkpoint")
	}
}

func TestWorkspaceIsolationAndMissingParents(t *testing.T) {
	s, home := setup(t)
	ctx := t.Context()
	db := catalogDB(t, home)
	gravitySession(t, home, "parent", false)
	addCatalogRow(t, db, "parent", exampleRoots, "")
	for _, child := range []struct {
		id, roots, parent string
		question          bool
	}{
		{"direct", exampleRoots, "parent", false},
		{"nested", exampleRoots, "direct", false},
		{"fork", exampleRoots, "parent", true},
		{"other", `["file:///another/Example"]`, "parent", false},
		{"cycle-a", exampleRoots, "cycle-b", false},
		{"cycle-b", exampleRoots, "cycle-a", false},
		{"missing", exampleRoots, "absent", false},
		{"remote", `["file://remote/path/Example"]`, "parent", false},
	} {
		gravitySession(t, home, child.id, !child.question)
		addCatalogRow(t, db, child.id, child.roots, child.parent)
	}
	// An explicit cwd in the log is stronger than an inconsistent summary.
	save(t, home, strings.Replace(gravityTranscript, "example", "conflict", 1),
		strings.ReplaceAll(gravityLines, `"step_index"`, `"cwd":"/work/Actual","step_index"`))
	addCatalogRow(t, db, "conflict", exampleRoots, "parent")
	// Same identifier from a different Antigravity client cannot reuse this DB.
	save(t, home, strings.NewReplacer("antigravity/", "antigravity-ide/", "example", "parent").Replace(gravityTranscript), gravityLines)
	if st, err := s.Status(ctx, usage.Gravity); err != nil || st.GravityMetadata() {
		t.Fatal("enabled before source")
	}
	check(t, s.Enable(ctx, usage.Gravity, filepath.Join(home, gravityRoot, "brain")))
	if st, err := s.Status(ctx, usage.Gravity); err != nil || st.GravityMetadata() {
		t.Fatal("expanded a custom folder")
	}
	check(t, s.Clear(ctx, usage.Gravity))
	check(t, s.Enable(ctx, usage.Gravity, ""))
	scan(t, s, usage.Gravity)
	read := func() *usage.Activity {
		t.Helper()
		r, err := s.Reports(ctx, now)
		check(t, err)
		return r.Activity
	}
	all := read()
	roots := map[string]int{}
	var tasks, unknown, explicit int
	for _, row := range all.Sessions {
		tasks += row.BackgroundThreads
		switch row.Home.Name {
		case "Example":
			roots[row.Home.ID]++
		case "未归属项目":
			unknown++
		case "Actual":
			explicit++
		}
	}
	if len(all.Sessions) != 9 || len(roots) != 2 || tasks != 2 || unknown != 2 || explicit != 1 || all.Total.Total() != 11*251 {
		t.Fatal("invalid parent, variant or workspace collapsed", len(all.Sessions), roots, tasks, unknown, explicit)
	}
	for id := range roots {
		check(t, s.SetAlias(ctx, id, "Combined"))
	}
	for _, row := range read().Sessions {
		if row.Home.Name == "Example" {
			t.Fatal("alias not applied")
		}
	}
	for id := range roots {
		check(t, s.SetAlias(ctx, id, ""))
	}
	check(t, s.Pause(ctx, usage.Gravity))
	if p := scan(t, s, usage.Gravity); p.Total > 0 || len(read().Sessions) > 0 {
		t.Fatal("paused source was active")
	}
	check(t, s.Enable(ctx, usage.Gravity, ""))
	check(t, os.Remove(filepath.Join(home, strings.Replace(gravityTranscript, "example", "parent", 1))))
	scan(t, s, usage.Gravity)
	if after := read(); len(after.Sessions) != 10 || after.Total.Total() != 10*251 {
		t.Fatal("missing parent stranded descendants", after.Total)
	}
	check(t, s.Clear(ctx, usage.Gravity))
	st, err := s.Status(ctx, usage.Gravity)
	check(t, err)
	if st.GravityMetadata() || st.LinkedSessions != 0 || st.LinkedTasks != 0 {
		t.Fatal("grant survived clear", st)
	}
	check(t, s.Enable(ctx, usage.Gravity, ""))
	scan(t, s, usage.Gravity)
	st, err = s.Status(ctx, usage.Gravity)
	check(t, err)
	if !st.GravityMetadata() || st.LinkedSessions == 0 || st.LinkedTasks != 0 {
		t.Fatal("new source failed to apply defaults", st)
	}
}

func TestWorkspaceCatalogRejectsUnsafeAndUnstableFiles(t *testing.T) {
	s, home := setup(t)
	ctx := t.Context()
	gravitySession(t, home, "example", false)
	db := catalogDB(t, home)
	addCatalogRow(t, db, "example", exampleRoots, "")
	check(t, db.Close())
	file := filepath.Join(home, summaryDB)
	target := filepath.Join(home, "outside.db")
	check(t, os.Rename(file, target))
	check(t, s.Enable(ctx, usage.Gravity, ""))
	assert := func(want int) {
		t.Helper()
		scan(t, s, usage.Gravity)
		st, err := s.Status(ctx, usage.Gravity)
		check(t, err)
		if st.LinkedSessions != want || sum(t, s) != 251 {
			t.Fatal(want, st)
		}
	}
	if err := os.Symlink(target, file); err == nil {
		assert(0)
		check(t, os.Remove(file))
	}
	if err := os.Link(target, file); err == nil {
		assert(0)
		check(t, os.Remove(file))
	}
	check(t, os.Rename(target, file))
	for _, suffix := range []string{"-wal", "-journal"} {
		check(t, os.WriteFile(file+suffix, []byte("pending"), 0600))
		assert(0)
		check(t, os.Remove(file+suffix))
	}
	assert(1)
	info, wal, err := nativeFiles(file, true)
	check(t, err)
	err = readNativeDB(ctx, file, info, wal, func(ctx context.Context, db *sql.DB) error {
		if _, err := db.ExecContext(ctx, "UPDATE conversation_summaries SET workspace_uris=''"); err == nil {
			t.Fatal("writable native connection")
		}
		return os.WriteFile(file+"-journal", []byte("changed"), 0600)
	})
	if err == nil {
		t.Fatal("accepted unstable snapshot")
	}
	assert(1)
	check(t, os.Remove(file+"-journal"))
}
