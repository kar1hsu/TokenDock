// Package index owns TokenDock's private database. Native clocks and workspace
// metadata use a read-only filesystem and cannot create accounting events.
package index

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/kar1hsu/TokenDock/internal/usage"
	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS meta(key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS model_prices(
 model TEXT PRIMARY KEY, input INTEGER NOT NULL, output INTEGER NOT NULL,
 cache_read INTEGER NOT NULL, cache_write INTEGER NOT NULL
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS sources(
 tool TEXT PRIMARY KEY, enabled INTEGER NOT NULL, folder TEXT NOT NULL, updated INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS native_sources(
 tool TEXT PRIMARY KEY REFERENCES sources(tool) ON DELETE CASCADE CHECK(tool='antigravity')
);
CREATE TABLE IF NOT EXISTS workspace_sources(
 tool TEXT PRIMARY KEY REFERENCES sources(tool) ON DELETE CASCADE CHECK(tool='antigravity')
);
-- The default source includes both types of metadata. Resuming is an
-- UPDATE, so it never resets either preference. Custom folders are log-only.
CREATE TRIGGER IF NOT EXISTS gravity_defaults AFTER INSERT ON sources
 WHEN NEW.tool='antigravity' AND NEW.folder='' BEGIN
 INSERT INTO native_sources VALUES(NEW.tool);
 INSERT INTO workspace_sources VALUES(NEW.tool);
END;
CREATE TABLE IF NOT EXISTS gravity_projects(
 session_id TEXT PRIMARY KEY,
 tool TEXT NOT NULL REFERENCES workspace_sources(tool) ON DELETE CASCADE,
 project_id TEXT NOT NULL, project_name TEXT NOT NULL, root_session TEXT NOT NULL
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS files(
 tool TEXT NOT NULL REFERENCES sources(tool) ON DELETE CASCADE, file_id TEXT NOT NULL,
 size INTEGER NOT NULL, modified INTEGER NOT NULL, consumed INTEGER NOT NULL,
 signature BLOB NOT NULL, cursor TEXT NOT NULL, issues INTEGER NOT NULL, version INTEGER NOT NULL,
 PRIMARY KEY(tool,file_id)
);
CREATE TABLE IF NOT EXISTS file_notes(
 tool TEXT NOT NULL, file_id TEXT NOT NULL,
 fork_bases INTEGER NOT NULL, resets INTEGER NOT NULL, non_usage INTEGER NOT NULL,
 PRIMARY KEY(tool,file_id),
 FOREIGN KEY(tool,file_id) REFERENCES files(tool,file_id) ON DELETE CASCADE
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS session_projects(
 tool TEXT NOT NULL, file_id TEXT NOT NULL, session_id TEXT NOT NULL,
 project_id TEXT NOT NULL, project_name TEXT NOT NULL, relocated INTEGER NOT NULL,
 PRIMARY KEY(tool,file_id,session_id),
 FOREIGN KEY(tool,file_id) REFERENCES files(tool,file_id) ON DELETE CASCADE
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS events(
 tool TEXT NOT NULL, file_id TEXT NOT NULL, event_id TEXT NOT NULL, turn_id TEXT NOT NULL,
 at INTEGER NOT NULL, rank INTEGER NOT NULL, legacy INTEGER NOT NULL,
 model TEXT NOT NULL, project_id TEXT NOT NULL, project_name TEXT NOT NULL,
 input INTEGER NOT NULL, output INTEGER NOT NULL, cache_read INTEGER NOT NULL,
 cache_write INTEGER NOT NULL, reasoning INTEGER NOT NULL, missing INTEGER NOT NULL, partial INTEGER NOT NULL,
 fast INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(tool,file_id,event_id),
 FOREIGN KEY (tool,file_id) REFERENCES files(tool,file_id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS events_by_turn ON events(turn_id);
CREATE INDEX IF NOT EXISTS events_by_key ON events(tool,event_id);
CREATE INDEX IF NOT EXISTS events_date ON events(at);
CREATE INDEX IF NOT EXISTS events_tool_date ON events(tool,at);
CREATE INDEX IF NOT EXISTS modern_turns ON events(turn_id) WHERE tool='codex' AND legacy=0;
CREATE TABLE IF NOT EXISTS turn_info(
 tool TEXT NOT NULL, file_id TEXT NOT NULL, turn_id TEXT NOT NULL, session_id TEXT NOT NULL,
 started INTEGER NOT NULL, finished INTEGER NOT NULL, duration INTEGER NOT NULL,
 first_ms INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(tool,file_id,turn_id),
 FOREIGN KEY(tool,file_id) REFERENCES files(tool,file_id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS gravity_by_session ON turn_info(session_id) WHERE tool='antigravity';
CREATE TABLE IF NOT EXISTS turn_links(
 tool TEXT NOT NULL, file_id TEXT NOT NULL, turn_id TEXT NOT NULL,
 root_session TEXT NOT NULL, root_turn TEXT,
 PRIMARY KEY(tool,file_id,turn_id),
 FOREIGN KEY(tool,file_id,turn_id) REFERENCES turn_info(tool,file_id,turn_id) ON DELETE CASCADE
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS links_by_turn ON turn_links(turn_id);
CREATE TABLE IF NOT EXISTS message_times(
 tool TEXT NOT NULL, file_id TEXT NOT NULL, message_id TEXT NOT NULL, turn_id TEXT NOT NULL, at INTEGER NOT NULL,
 elapsed_ms INTEGER NOT NULL CHECK(elapsed_ms>0), content_tokens INTEGER NOT NULL CHECK(content_tokens>0),
 model TEXT NOT NULL, project_id TEXT NOT NULL, project_name TEXT NOT NULL,
 PRIMARY KEY(tool,file_id,message_id),
 FOREIGN KEY(tool,file_id) REFERENCES files(tool,file_id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS messages_by_key ON message_times(tool,message_id);
CREATE INDEX IF NOT EXISTS message_times_date ON message_times(at);
CREATE INDEX IF NOT EXISTS message_times_turn ON message_times(turn_id);
CREATE TABLE IF NOT EXISTS generation_times(
 tool TEXT NOT NULL, file_id TEXT NOT NULL, event_id TEXT NOT NULL, elapsed_ms INTEGER NOT NULL CHECK(elapsed_ms>0),
 clock INTEGER NOT NULL DEFAULT 0, first_ms INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(tool,file_id,event_id),
 FOREIGN KEY(tool,file_id,event_id) REFERENCES events(tool,file_id,event_id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS clocks_by_key ON generation_times(tool,event_id);
CREATE TRIGGER IF NOT EXISTS expire_timing AFTER UPDATE OF at,input,output ON events
WHEN OLD.tool='codex' AND (OLD.at<>NEW.at OR OLD.input<>NEW.input OR OLD.output<>NEW.output)
BEGIN
 DELETE FROM generation_times WHERE tool=OLD.tool AND file_id=OLD.file_id AND event_id=OLD.event_id;
END;
CREATE TRIGGER IF NOT EXISTS expire_response_clock AFTER UPDATE OF at,input,output,cache_read,partial ON events
WHEN OLD.tool<>'codex' AND (OLD.at<>NEW.at OR OLD.input<>NEW.input OR OLD.output<>NEW.output
 OR OLD.cache_read<>NEW.cache_read OR OLD.partial<>NEW.partial)
BEGIN
 DELETE FROM generation_times WHERE tool=OLD.tool AND file_id=OLD.file_id AND event_id=OLD.event_id;
END;
CREATE TABLE IF NOT EXISTS gravity_steps(
 tool TEXT NOT NULL REFERENCES native_sources(tool) ON DELETE CASCADE,
 file_id TEXT NOT NULL, event_id TEXT NOT NULL, ordinal INTEGER NOT NULL, raw_input INTEGER NOT NULL,
 PRIMARY KEY(tool,file_id,event_id),
 FOREIGN KEY(tool,file_id,event_id) REFERENCES events(tool,file_id,event_id) ON DELETE CASCADE
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS gravity_sync(
 tool TEXT NOT NULL REFERENCES native_sources(tool) ON DELETE CASCADE,
 file_id TEXT NOT NULL, size INTEGER NOT NULL, modified INTEGER NOT NULL,
 PRIMARY KEY(tool,file_id),
 FOREIGN KEY(tool,file_id) REFERENCES files(tool,file_id) ON DELETE CASCADE
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS aliases(id TEXT PRIMARY KEY, title TEXT NOT NULL);
`

type Store struct {
	db         *sql.DB
	home, salt string
	reportMu   sync.Mutex
	titles     map[usage.Tool]map[string]string // immutable per-source snapshots, in memory only
	reports    *reportCache                     // only the single indexing worker refreshes this view
}

type Status struct {
	Tool                usage.Tool
	Authorized, Enabled bool
	Folder              string
	Updated             int64
	Files, Issues       int
	Notes
	LastEvent                   int64
	NeedsRegroup                bool
	NativeTiming                bool
	TimedSteps, EligibleSteps   int
	ProjectLinks                bool
	LinkedSessions, LinkedTasks int
}

func Open(dir, home string) (*Store, error) {
	if !filepath.IsAbs(dir) || !filepath.IsAbs(home) {
		return nil, errors.New("absolute paths required")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	path := filepath.ToSlash(filepath.Join(dir, "usage.sqlite"))
	if runtime.GOOS == "windows" {
		path = "/" + path
	}
	// URI escaping keeps spaces, # and ? in a user's path intact.
	// Apply connection-local constraints on every reopen, including after
	// cancellation. Revocation relies on cascading deletes.
	opts := url.Values{"_pragma": {"foreign_keys(1)", "busy_timeout(3000)", "secure_delete(1)"}}
	uri := url.URL{Scheme: "file", Path: path, RawQuery: opts.Encode()}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db, home: home}
	if err = s.init(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) init() error {
	if _, err := s.db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Only default features the previous version could not configure.
	// In particular an empty native_sources in 0.4.0 can mean a user
	// explicitly disabled timing. Migrate each choice once, atomically.
	var hadTiming, hadProjects bool
	if err := tx.QueryRow(`SELECT
		EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='native_sources'),
		EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='workspace_sources')`).Scan(&hadTiming, &hadProjects); err != nil {
		return err
	}
	if _, err := tx.Exec(schema + reportTracking); err != nil {
		return err
	}
	if !hadTiming {
		if _, err := tx.Exec(`INSERT INTO native_sources SELECT tool FROM sources WHERE tool='antigravity' AND folder=''`); err != nil {
			return err
		}
	}
	if !hadProjects {
		if _, err := tx.Exec(`INSERT INTO workspace_sources SELECT tool FROM sources WHERE tool='antigravity' AND folder=''`); err != nil {
			return err
		}
	}
	// Upgrade clocks and the optional service tier in place. Existing turn clocks use kind
	// zero, so even paused sources remain readable before the next scan.
	for _, col := range [][2]string{{"turn_info", "first_ms"}, {"generation_times", "clock"}, {"generation_times", "first_ms"}, {"events", "fast"}} {
		var exists bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM pragma_table_info(?) WHERE name=?)", col[0], col[1]).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			if _, err := tx.Exec("ALTER TABLE " + col[0] + " ADD COLUMN " + col[1] + " INTEGER NOT NULL DEFAULT 0"); err != nil {
				return err
			}
		}
	}
	if _, err := tx.Exec("INSERT OR IGNORE INTO meta VALUES('salt',?)", rand.Text()); err != nil {
		return err
	}
	if err := tx.QueryRow("SELECT value FROM meta WHERE key='salt'").Scan(&s.salt); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Status(ctx context.Context, tool usage.Tool) (Status, error) {
	st := Status{Tool: tool}
	err := s.db.QueryRowContext(ctx, `SELECT enabled,folder,updated,
        (SELECT COUNT(*) FROM files WHERE tool=s.tool),
        (SELECT COALESCE(SUM(issues),0) FROM files WHERE tool=s.tool),
        (SELECT COALESCE(MAX(at),0) FROM events WHERE tool=s.tool),
        EXISTS(SELECT 1 FROM files WHERE tool=s.tool AND version<?),
        COALESCE(SUM(n.fork_bases),0), COALESCE(SUM(n.resets),0), COALESCE(SUM(n.non_usage),0),
        EXISTS(SELECT 1 FROM native_sources WHERE tool=s.tool),
        EXISTS(SELECT 1 FROM workspace_sources WHERE tool=s.tool)
        FROM sources s LEFT JOIN file_notes n ON n.tool=s.tool WHERE s.tool=? GROUP BY s.tool`,
		groupingVersion(tool), tool).Scan(&st.Enabled, &st.Folder, &st.Updated, &st.Files, &st.Issues, &st.LastEvent,
		&st.NeedsRegroup, &st.ForkBases, &st.Resets, &st.NonUsage, &st.NativeTiming, &st.ProjectLinks)
	if errors.Is(err, sql.ErrNoRows) {
		return st, nil
	}
	st.Authorized = err == nil
	if err == nil && st.ProjectLinks {
		err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FILTER(WHERE root_session=''), COUNT(*) FILTER(WHERE root_session<>'') FROM gravity_projects`).Scan(&st.LinkedSessions, &st.LinkedTasks)
	}
	if err == nil && st.NativeTiming {
		err = s.db.QueryRowContext(ctx, `SELECT COUNT(DISTINCT g.event_id),COUNT(DISTINCT p.event_id)
			FROM gravity_steps p LEFT JOIN generation_times g USING(tool,file_id,event_id)`).Scan(&st.TimedSteps, &st.EligibleSteps)
	}
	return st, err
}

func (s *Store) Enable(ctx context.Context, tool usage.Tool, folder string) error {
	if !tool.Valid() {
		return ErrFolder
	}
	if folder != "" {
		folder = filepath.Clean(folder)
		if !validFolder(tool, folder) || checkDir(folder) != nil {
			return ErrFolder
		}
	}
	// A folder change requires explicit removal of the previous grant.
	res, err := s.db.ExecContext(ctx, `INSERT INTO sources(tool,enabled,folder) VALUES(?,1,?)
      ON CONFLICT(tool) DO UPDATE SET enabled=1 WHERE sources.folder=excluded.folder`, tool, folder)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrFolder
	}
	return nil
}

func (s *Store) Pause(ctx context.Context, t usage.Tool) error {
	_, err := s.db.ExecContext(ctx, "UPDATE sources SET enabled=0 WHERE tool=?", t)
	if err == nil {
		s.setTitles(t, nil)
	}
	return err
}

func (s *Store) Clear(ctx context.Context, t usage.Tool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM sources WHERE tool=?", t); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, pruneProjectAliases); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	s.reportMu.Lock()
	delete(s.titles, t)
	s.reports = nil
	s.reportMu.Unlock()
	_, err = s.db.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	return err
}

const pruneProjectAliases = `DELETE FROM aliases WHERE NOT EXISTS(SELECT 1 FROM events WHERE project_id=aliases.id)
	AND NOT EXISTS(SELECT 1 FROM session_projects WHERE project_id=aliases.id)
	AND NOT EXISTS(SELECT 1 FROM gravity_projects WHERE project_id=aliases.id)`

// Equal non-empty aliases intentionally group worktrees and client-specific
// working directories. Removing an alias restores the original grouping.
func (s *Store) SetAlias(ctx context.Context, id, title string) error {
	if id == "" || len([]rune(title)) > 48 {
		return ErrFolder
	}
	if title == "" {
		_, err := s.db.ExecContext(ctx, "DELETE FROM aliases WHERE id=?", id)
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO aliases(id,title) SELECT ?,?
      WHERE EXISTS (SELECT 1 FROM events WHERE project_id=?) OR EXISTS (SELECT 1 FROM session_projects WHERE project_id=?)
         OR EXISTS (SELECT 1 FROM gravity_projects WHERE project_id=?)
      ON CONFLICT(id) DO UPDATE SET title=excluded.title`, id, title, id, id, id)
	return err
}

type Alias struct {
	Project usage.Project
	Title   string
}

func (s *Store) Aliases(ctx context.Context) ([]Alias, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT project_id, MAX(project_name), COALESCE(a.title,'')
        FROM (SELECT project_id,project_name FROM events UNION ALL SELECT project_id,project_name FROM session_projects
              UNION ALL SELECT project_id,project_name FROM gravity_projects)
        LEFT JOIN aliases a ON project_id=a.id WHERE project_id<>'' GROUP BY project_id ORDER BY 2,1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Alias
	for rows.Next() {
		var a Alias
		if err := rows.Scan(&a.Project.ID, &a.Project.Name, &a.Title); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
