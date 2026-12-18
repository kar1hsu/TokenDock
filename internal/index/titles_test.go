package index

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

func expectTitle(t *testing.T, s *Store, tool usage.Tool, title string) usage.Session {
	t.Helper()
	report, err := s.Reports(t.Context(), now)
	check(t, err)
	if len(report.Activity.Sessions) != 1 {
		t.Fatalf("expected one session, got %d", len(report.Activity.Sessions))
	}
	session := report.Activity.Sessions[0]
	if session.Tool != tool || session.Title != title {
		t.Fatalf("got %s %q, want %s %q", session.Tool, session.Title, tool, title)
	}
	return session
}

func TestCodexTitleSourcesAndRename(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	save(t, home, ".codex/sessions/rollout-1.jsonl", ctxLine+record+"\n")
	db, err := sql.Open("sqlite", filepath.Join(home, ".codex", "state_5.sqlite"))
	check(t, err)
	defer db.Close()
	_, err = db.Exec(`PRAGMA journal_mode=WAL;
		CREATE TABLE threads (id TEXT PRIMARY KEY,title TEXT,first_user_message TEXT);
		INSERT INTO threads VALUES ('session-raw-id',NULL,'DO_NOT_SHOW'),('unrelated','other','private')`)
	check(t, err)
	check(t, s.Enable(ctx, usage.Codex, ""))
	scan(t, s, usage.Codex)
	expectTitle(t, s, usage.Codex, "")
	_, err = db.Exec(`UPDATE threads SET title='项目开发' WHERE id='session-raw-id'`)
	check(t, err)
	if p := scan(t, s, usage.Codex); !p.TitlesChanged || p.Changed != 0 {
		t.Fatal(p)
	}
	before := expectTitle(t, s, usage.Codex, "项目开发")
	if len(s.titles[usage.Codex]) != 1 {
		t.Fatal("unindexed sessions acquired titles")
	}
	path := save(t, home, ".codex/session_index.jsonl", strings.Repeat("x", 70000)+`
{"id":"session-raw-id","thread_name":"旧名"}
{"id":"other","thread_name":"unrelated"}
{"id":"session-raw-id","thread_name":"  项目\n负责人\u202e "}
{"id":"session-raw-id","preview":"DO_NOT_SHOW"}
{"id":"session-raw-id","thread_name":"未写完`)
	scan(t, s, usage.Codex)
	after := expectTitle(t, s, usage.Codex, "项目 负责人")
	after.Title = before.Title
	if !reflect.DeepEqual(before, after) || scan(t, s, usage.Codex).TitlesChanged {
		t.Fatal("rename disturbed accounting or unstable title")
	}
	appendText(t, path, `"}`+"\n")
	scan(t, s, usage.Codex)
	expectTitle(t, s, usage.Codex, "未写完")
	check(t, s.Pause(ctx, usage.Codex))
	if len(s.titles[usage.Codex]) != 0 {
		t.Fatal("paused source retained titles")
	}
	check(t, s.Enable(ctx, usage.Codex, ""))
	expectTitle(t, s, usage.Codex, "")
	check(t, s.Clear(ctx, usage.Codex))
	check(t, s.Enable(ctx, usage.Codex, filepath.Join(home, ".codex", "sessions")))
	scan(t, s, usage.Codex)
	expectTitle(t, s, usage.Codex, "")
}

func TestCodexTitleBoundaries(t *testing.T) {
	for _, kind := range []string{"symlink", "hardlink", "view", "generated", "missing"} {
		t.Run(kind, func(t *testing.T) {
			s, home := setup(t)
			save(t, home, ".codex/sessions/rollout-1.jsonl", ctxLine+record+"\n")
			dir := filepath.Join(home, ".codex")
			if kind == "symlink" || kind == "hardlink" {
				source := save(t, home, "outside", `{"id":"session-raw-id","thread_name":"DO_NOT_SHOW"}`)
				link := os.Link
				if kind == "symlink" {
					link = os.Symlink
				}
				if err := link(source, filepath.Join(dir, "session_index.jsonl")); err != nil {
					t.Skip("filesystem does not support this link")
				}
			} else {
				db, err := sql.Open("sqlite", filepath.Join(dir, "state_5.sqlite"))
				check(t, err)
				schema := map[string]string{
					"view": `CREATE VIEW threads AS SELECT 'session-raw-id' AS id,'DO_NOT_SHOW' AS title`,
					"generated": `CREATE TABLE threads(id TEXT,first_user_message TEXT,title TEXT AS (first_user_message));
						INSERT INTO threads VALUES('session-raw-id','DO_NOT_SHOW')`,
					"missing": `CREATE TABLE threads(id TEXT,summary TEXT); INSERT INTO threads VALUES('session-raw-id','DO_NOT_SHOW')`,
				}
				_, err = db.Exec(schema[kind])
				check(t, err)
				check(t, db.Close())
			}
			check(t, s.Enable(t.Context(), usage.Codex, ""))
			scan(t, s, usage.Codex)
			if got := expectTitle(t, s, usage.Codex, ""); got.Total() != 120 {
				t.Fatal("optional metadata affected usage")
			}
		})
	}
}

func TestClaudeTitleRecordsAndRestart(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	const log = ".claude/projects/project/sample.jsonl"
	path := save(t, home, log, ccStart+ccFirst+ccEnd+`{"type":"summary","summary":"DO_NOT_SHOW"}
{"type":"last-prompt","lastPrompt":"DO_NOT_SHOW"}
{"type":"user","message":{"type":"custom-title","customTitle":"DO_NOT_SHOW"}}
{"type":"custom-title","sessionId":"wrong","customTitle":"DO_NOT_SHOW"}
`)
	save(t, home, ".claude/projects/project/subagents/agent-one.jsonl", ccStart+ccFirst+ccEnd+`{"type":"custom-title","customTitle":"DO_NOT_SHOW"}`+"\n")
	check(t, s.Enable(ctx, usage.Claude, filepath.Join(home, ".claude", "projects")))
	scan(t, s, usage.Claude)
	first := expectTitle(t, s, usage.Claude, "")
	appendText(t, path, `{"type":"ai-title","aiTitle":"AUTO_TITLE","sessionId":"session-secret"}
`)
	scan(t, s, usage.Claude)
	expectTitle(t, s, usage.Claude, "AUTO_TITLE")
	appendText(t, path, `{"type":"custom-title","customTitle":"OLD_TITLE","sessionId":"session-secret"}
{"type":"custom-title","customTitle":"MANUAL_TITLE"}
{"type":"ai-title","aiTitle":"AUTO_TITLE_2"}
`)
	scan(t, s, usage.Claude)
	latest := expectTitle(t, s, usage.Claude, "MANUAL_TITLE")
	out, err := json.Marshal(latest)
	check(t, err)
	if bytes.Contains(out, []byte("MANUAL_TITLE")) {
		t.Fatal("session title serialized")
	}
	latest.Title = ""
	if !reflect.DeepEqual(latest, first) {
		t.Fatal("title event affected timing or accounting")
	}
	dir := filepath.Join(home, "local # data")
	check(t, s.Close())
	files, err := os.ReadDir(dir)
	check(t, err)
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(dir, f.Name()))
		check(t, err)
		for _, secret := range []string{"AUTO_TITLE", "OLD_TITLE", "MANUAL_TITLE", "session-secret", "DO_NOT_SHOW"} {
			if bytes.Contains(b, []byte(secret)) {
				t.Fatal("title, id or message leaked to disk")
			}
		}
	}
	again, err := Open(dir, home)
	check(t, err)
	defer again.Close()
	expectTitle(t, again, usage.Claude, "")
	if p := scan(t, again, usage.Claude); p.Changed != 0 || !p.TitlesChanged {
		t.Fatal(p)
	}
	expectTitle(t, again, usage.Claude, "MANUAL_TITLE")
	appendText(t, path, `{"type":"custom-title","customTitle":""}`+"\n")
	scan(t, again, usage.Claude)
	expectTitle(t, again, usage.Claude, "AUTO_TITLE_2")
	save(t, home, log, ccStart+ccFirst+ccEnd)
	scan(t, again, usage.Claude)
	expectTitle(t, again, usage.Claude, "")
}

func TestClaudeTitleUpgradeKeepsAccounting(t *testing.T) {
	s, home := setup(t)
	save(t, home, ".claude/projects/project/session.jsonl", ccStart+ccFirst+ccEnd+`{"type":"custom-title","customTitle":"修正布局"}`+"\n")
	check(t, s.Enable(t.Context(), usage.Claude, ""))
	scan(t, s, usage.Claude)
	_, err := s.db.Exec(`UPDATE files SET version=5, cursor=json_remove(cursor,'$.ManualTitle');
		CREATE TRIGGER protect_events BEFORE DELETE ON events BEGIN SELECT RAISE(ABORT,'lost usage'); END;
		CREATE TRIGGER protect_times BEFORE DELETE ON generation_times BEGIN SELECT RAISE(ABORT,'lost clock'); END;`)
	check(t, err)
	s.setTitles(usage.Claude, nil)
	scan(t, s, usage.Claude)
	session := expectTitle(t, s, usage.Claude, "修正布局")
	if speed, ok := session.Generation(); !ok || speed != 60 || session.Total() != 320 {
		t.Fatal("lost usage or timings during title backfill")
	}
}

func TestGravityTitleFollowsGrantAndIgnoresSummary(t *testing.T) {
	s, home := setup(t)
	ctx := t.Context()
	gravitySession(t, home, "example", false)
	db := catalogDB(t, home)
	addCatalogRow(t, db, "example", exampleRoots, "")
	addCatalogRow(t, db, "unknown", exampleRoots, "")
	check(t, s.Enable(ctx, usage.Gravity, ""))
	scan(t, s, usage.Gravity)
	expectTitle(t, s, usage.Gravity, "PRIVATE_TITLE")
	if len(s.titles[usage.Gravity]) != 1 {
		t.Fatal("unmatched titles")
	}
	_, err := db.Exec(`UPDATE conversation_summaries SET title='交互设计',summary='DO_NOT_SHOW'`)
	check(t, err)
	if p := scan(t, s, usage.Gravity); p.Changed != 0 || !p.TitlesChanged {
		t.Fatal(p)
	}
	expectTitle(t, s, usage.Gravity, "交互设计")
	check(t, s.SetNativeTiming(ctx, false))
	expectTitle(t, s, usage.Gravity, "交互设计")
	check(t, s.SetProjectLinks(ctx, false))
	expectTitle(t, s, usage.Gravity, "")
	scan(t, s, usage.Gravity)
	expectTitle(t, s, usage.Gravity, "")
	check(t, s.SetProjectLinks(ctx, true))
	_, err = db.Exec(`ALTER TABLE conversation_summaries DROP COLUMN title`)
	check(t, err)
	scan(t, s, usage.Gravity)
	if session := expectTitle(t, s, usage.Gravity, ""); session.Home.Name != "Example" {
		t.Fatal("optional column broke project matching")
	}
}
