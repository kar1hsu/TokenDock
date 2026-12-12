// Package index owns TokenDock's private database. No client databases are opened.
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
	"time"

	"github.com/kar1hsu/TokenDock/internal/usage"
	_ "modernc.org/sqlite"
)

const schema = `
PRAGMA foreign_keys = ON;
PRAGMA busy_timeout = 3000;
PRAGMA journal_mode = WAL;
PRAGMA secure_delete = ON;
CREATE TABLE IF NOT EXISTS meta(key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS sources(
 tool TEXT PRIMARY KEY, enabled INTEGER NOT NULL, folder TEXT NOT NULL, updated INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS files(
 tool TEXT NOT NULL REFERENCES sources(tool) ON DELETE CASCADE, file_id TEXT NOT NULL,
 size INTEGER NOT NULL, modified INTEGER NOT NULL, consumed INTEGER NOT NULL,
 signature BLOB NOT NULL, cursor TEXT NOT NULL, issues INTEGER NOT NULL, version INTEGER NOT NULL,
 PRIMARY KEY(tool,file_id)
);
CREATE TABLE IF NOT EXISTS events(
 tool TEXT NOT NULL, file_id TEXT NOT NULL, event_id TEXT NOT NULL, turn_id TEXT NOT NULL,
 at INTEGER NOT NULL, rank INTEGER NOT NULL, legacy INTEGER NOT NULL,
 model TEXT NOT NULL, project_id TEXT NOT NULL, project_name TEXT NOT NULL,
 input INTEGER NOT NULL, output INTEGER NOT NULL, cache_read INTEGER NOT NULL,
 cache_write INTEGER NOT NULL, reasoning INTEGER NOT NULL, missing INTEGER NOT NULL, partial INTEGER NOT NULL,
 PRIMARY KEY(tool,file_id,event_id),
 FOREIGN KEY (tool,file_id) REFERENCES files(tool,file_id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS events_date ON events(at);
CREATE INDEX IF NOT EXISTS events_tool_date ON events(tool,at);
CREATE INDEX IF NOT EXISTS modern_turns ON events(turn_id) WHERE tool='codex' AND legacy=0;
CREATE TABLE IF NOT EXISTS message_times(
 tool TEXT NOT NULL, file_id TEXT NOT NULL, message_id TEXT NOT NULL, turn_id TEXT NOT NULL, at INTEGER NOT NULL,
 elapsed_ms INTEGER NOT NULL CHECK(elapsed_ms>0), content_tokens INTEGER NOT NULL CHECK(content_tokens>0),
 model TEXT NOT NULL, project_id TEXT NOT NULL, project_name TEXT NOT NULL,
 PRIMARY KEY(tool,file_id,message_id),
 FOREIGN KEY(tool,file_id) REFERENCES files(tool,file_id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS message_times_date ON message_times(at);
CREATE TABLE IF NOT EXISTS generation_times(
 tool TEXT NOT NULL, file_id TEXT NOT NULL, event_id TEXT NOT NULL, elapsed_ms INTEGER NOT NULL CHECK(elapsed_ms>0),
 PRIMARY KEY(tool,file_id,event_id),
 FOREIGN KEY(tool,file_id,event_id) REFERENCES events(tool,file_id,event_id) ON DELETE CASCADE
);
CREATE TRIGGER IF NOT EXISTS expire_timing AFTER UPDATE OF at,input,output ON events
WHEN OLD.tool='codex' AND (OLD.at<>NEW.at OR OLD.input<>NEW.input OR OLD.output<>NEW.output)
BEGIN
 DELETE FROM generation_times WHERE tool=OLD.tool AND file_id=OLD.file_id AND event_id=OLD.event_id;
END;
CREATE TABLE IF NOT EXISTS aliases(id TEXT PRIMARY KEY, title TEXT NOT NULL);
`

type Store struct {
	db         *sql.DB
	home, salt string
}

type Status struct {
	Tool                usage.Tool
	Authorized, Enabled bool
	Folder              string
	Updated             int64
	Files, Issues       int
	LastEvent           int64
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
	uri := url.URL{Scheme: "file", Path: path}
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
	if _, err := s.db.Exec(schema); err != nil {
		return err
	}
	if _, err := s.db.Exec("INSERT OR IGNORE INTO meta VALUES('salt',?)", rand.Text()); err != nil {
		return err
	}
	return s.db.QueryRow("SELECT value FROM meta WHERE key='salt'").Scan(&s.salt)
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Status(ctx context.Context, tool usage.Tool) (Status, error) {
	st := Status{Tool: tool}
	err := s.db.QueryRowContext(ctx, `SELECT enabled,folder,updated,
        (SELECT COUNT(*) FROM files WHERE tool=s.tool),
        (SELECT COALESCE(SUM(issues),0) FROM files WHERE tool=s.tool),
        (SELECT COALESCE(MAX(at),0) FROM events WHERE tool=s.tool)
        FROM sources s WHERE tool=?`, tool).Scan(&st.Enabled, &st.Folder, &st.Updated, &st.Files, &st.Issues, &st.LastEvent)
	if errors.Is(err, sql.ErrNoRows) {
		return st, nil
	}
	st.Authorized = err == nil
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
	if _, err = tx.ExecContext(ctx, "DELETE FROM aliases WHERE NOT EXISTS(SELECT 1 FROM events WHERE project_id=aliases.id)"); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	return err
}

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
      WHERE EXISTS (SELECT 1 FROM events WHERE project_id=?)
      ON CONFLICT(id) DO UPDATE SET title=excluded.title`, id, title, id)
	return err
}

type Alias struct {
	Project usage.Project
	Title   string
}

func (s *Store) Aliases(ctx context.Context) ([]Alias, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT project_id, MAX(project_name), COALESCE(a.title,'')
        FROM events LEFT JOIN aliases a ON project_id=a.id WHERE project_id<>'' GROUP BY project_id ORDER BY 2,1`)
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

// Both charts must agree on the winning response, including archives and
// the older cumulative events that overlap a per-response Codex record.
const eligible = `WITH eligible AS (
        SELECT e.*, ROW_NUMBER() OVER (PARTITION BY tool,event_id
          ORDER BY rank DESC, at DESC, output DESC, file_id) AS winner
        FROM events e WHERE at>=?1 AND at<?2
        AND (legacy=0 OR NOT EXISTS(SELECT 1 FROM events m
            WHERE m.tool='codex' AND m.legacy=0 AND m.turn_id=e.turn_id))
    ) `

func namedProject(project usage.Project, alias string) usage.Project {
	if alias != "" {
		return usage.Project{ID: "alias/" + alias, Name: alias}
	}
	if project.ID == "" {
		project.ID = "unknown"
	}
	if project.Name == "" {
		project.Name = "未归属项目"
	}
	return project
}

// Recent retains response timestamps without request, session or file IDs.
// Paused sources are still part of history, but never part of a live rate.
func (s *Store) Recent(ctx context.Context, now time.Time) ([]usage.Sample, error) {
	rows, err := s.db.QueryContext(ctx, eligible+`, messages AS (
		SELECT m.*,ROW_NUMBER() OVER (PARTITION BY tool,message_id ORDER BY at DESC,
			(project_id<>'') DESC,(model<>'') DESC,file_id) AS winner
		FROM message_times m WHERE at>=?1 AND at<?2
	)
		SELECT e.at,e.tool,e.model,e.project_id,e.project_name,COALESCE(a.title,''),
			e.input,e.output,e.cache_read,e.cache_write,e.reasoning,e.missing,e.partial,COALESCE(g.elapsed_ms,0),0
		FROM eligible e
		JOIN sources s ON s.tool=e.tool AND s.enabled=1
		LEFT JOIN aliases a ON a.id=e.project_id
		LEFT JOIN generation_times g ON (g.tool,g.file_id,g.event_id)=(e.tool,e.file_id,e.event_id)
            -- A recovered message can precede the original 0.1.1 estimate by a
            -- minute boundary. Do not show that turn's estimate a second time.
            AND NOT EXISTS (SELECT 1 FROM messages m WHERE m.turn_id=e.turn_id AND m.turn_id<>'')
		WHERE e.winner=1
		UNION ALL
		SELECT m.at,m.tool,m.model,m.project_id,m.project_name,COALESCE(a.title,''),
			0,0,0,0,0,0,0,m.elapsed_ms,m.content_tokens
		FROM messages m
		JOIN sources s ON s.tool=m.tool AND s.enabled=1
		LEFT JOIN aliases a ON a.id=m.project_id
		WHERE m.winner=1 ORDER BY 1`, now.Add(-usage.RateHistory).UnixMilli()+1, now.UnixMilli()+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []usage.Sample
	for rows.Next() {
		var a string
		var v usage.Sample
		if err := rows.Scan(&v.At, &v.Tool, &v.Model, &v.Project.ID, &v.Project.Name, &a, &v.Input, &v.Output, &v.Read, &v.Write, &v.Reason, &v.Missing, &v.Partial, &v.GenerationMS, &v.MessageTokens); err != nil {
			return nil, err
		}
		v.Project = namedProject(v.Project, a)
		if v.Model == "" {
			v.Model = "未知模型"
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// Buckets returns at most 30 local calendar days. Keep time zone conversion in
// Go so DST transitions and user time zone changes do not need a reindex.
func (s *Store) Buckets(ctx context.Context, now time.Time) ([]usage.Bucket, error) {
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	rows, err := s.db.QueryContext(ctx, eligible+`SELECT at,tool,model,project_id,project_name,COALESCE(a.title,''),
        input,output,cache_read,cache_write,reasoning,missing,partial
        FROM eligible LEFT JOIN aliases a ON a.id=project_id WHERE winner=1`,
		midnight.AddDate(0, 0, -29).UnixMilli(), midnight.AddDate(0, 0, 1).UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type key struct {
		tool       usage.Tool
		project    usage.Project
		model, day string
		hour       int
	}
	indices := make(map[key]int)
	var result []usage.Bucket
	for rows.Next() {
		var at int64
		var a string
		var b usage.Bucket
		if err := rows.Scan(&at, &b.Tool, &b.Model, &b.Project.ID, &b.Project.Name, &a, &b.Input, &b.Output, &b.Read, &b.Write, &b.Reason, &b.Missing, &b.Partial); err != nil {
			return nil, err
		}
		t := time.UnixMilli(at).In(now.Location())
		b.Day, b.Hour = t.Format(time.DateOnly), t.Hour()
		b.Project = namedProject(b.Project, a)
		if b.Model == "" {
			b.Model = "未知模型"
		}
		k := key{b.Tool, b.Project, b.Model, b.Day, b.Hour}
		if i, ok := indices[k]; ok {
			result[i].Counts = result[i].Counts.Plus(b.Counts)
			result[i].Partial = result[i].Partial || b.Partial
		} else {
			indices[k] = len(result)
			result = append(result, b)
		}
	}
	return result, rows.Err()
}
