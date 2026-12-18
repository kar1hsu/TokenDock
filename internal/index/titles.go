package index

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

// Title maps are replaced as a whole. A rename must refresh the view even
// when there were no new tokens. Never attach a title to an accounting row.
func (s *Store) setTitles(tool usage.Tool, next map[string]string) bool {
	s.reportMu.Lock()
	defer s.reportMu.Unlock()
	if maps.Equal(s.titles[tool], next) {
		return false
	}
	if s.titles == nil {
		s.titles = make(map[usage.Tool]map[string]string)
	}
	s.titles[tool] = next
	return true
}

func displayTitle(raw string) string {
	if len(raw) > 4096 || !utf8.ValidString(raw) {
		return ""
	}
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == '\u200b' || r == '\ufeff' {
			return ' '
		}
		return r
	}, raw)
	clean = strings.Join(strings.Fields(clean), " ")
	if runes := []rune(clean); len(runes) > 160 {
		return string(runes[:159]) + "…"
	}
	return clean
}

// Limit metadata reads to a previously enumerated, local, regular file.
func openMetadata(dir, rel string, expected fs.FileInfo) (*os.File, error) {
	path := filepath.Join(dir, rel)
	if !expected.Mode().IsRegular() || !localEntry(path, expected) || checkDir(filepath.Dir(path)) != nil {
		return nil, ErrFolder
	}
	f, err := os.OpenInRoot(dir, rel)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !sameNativeFile(expected, info) || !singleLink(f, info) {
		f.Close()
		return nil, ErrFolder
	}
	return f, nil
}

// An explicit thread_name supersedes the database title. Never derive a
// fallback from a rollout, first message, prompt, or preview.
func (s *Store) syncCodexTitles(ctx context.Context) bool {
	dir := filepath.Join(s.home, ".codex")
	if checkDir(dir) != nil {
		return s.setTitles(usage.Codex, nil)
	}
	index, _ := os.Lstat(filepath.Join(dir, "session_index.jsonl"))
	path := filepath.Join(dir, "state_5.sqlite")
	info, wal, dbErr := nativeFiles(path, true)
	if index == nil && dbErr != nil {
		return s.setTitles(usage.Codex, nil)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT session_id FROM turn_info WHERE tool='codex'`)
	if err != nil {
		return false
	}
	known := make(map[string]bool)
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			rows.Close()
			return false
		}
		known[key] = true
	}
	if rows.Close() != nil || rows.Err() != nil {
		return false
	}
	if len(known) == 0 {
		return s.setTitles(usage.Codex, nil)
	}
	next := make(map[string]string)
	if index != nil {
		s.threadNames(ctx, dir, index, known, next)
	}
	if dbErr == nil && len(next) < len(known) {
		found := make(map[string]string)
		err = readNativeDB(ctx, path, info, wal, func(ctx context.Context, db *sql.DB) error {
			return s.threadTitles(ctx, db, known, next, found)
		})
		if err == nil {
			maps.Copy(next, found)
		}
	}
	return ctx.Err() == nil && s.setTitles(usage.Codex, next)
}

func (s *Store) threadNames(ctx context.Context, dir string, info fs.FileInfo, known map[string]bool, next map[string]string) {
	f, err := openMetadata(dir, "session_index.jsonl", info)
	if err != nil {
		return
	}
	defer f.Close()
	in := bufio.NewReaderSize(io.LimitReader(f, info.Size()), 64<<10)
	skip := false
	for ctx.Err() == nil {
		line, err := in.ReadSlice('\n')
		if err == bufio.ErrBufferFull {
			skip = true
			continue
		}
		var row struct {
			ID string `json:"id"`
		}
		if !skip && json.Unmarshal(line, &row) == nil && row.ID != "" && len(row.ID) <= 128 {
			key := usage.Digest(s.salt, string(usage.Codex), row.ID)
			var label struct {
				Name *string `json:"thread_name"`
			}
			if known[key] && json.Unmarshal(line, &label) == nil && label.Name != nil {
				if title := displayTitle(*label.Name); title != "" {
					next[key] = title
				} else {
					delete(next, key)
				}
			}
		}
		skip = false
		if err != nil {
			return
		}
	}
}

// Match hashed identities before fetching any database titles. The private
// read-only SQLite VFS exposes just the verified database and its WAL.
func (s *Store) threadTitles(ctx context.Context, db *sql.DB, known map[string]bool, named, found map[string]string) error {
	var table bool
	// table_info omits generated columns. A view or a computed copy of
	// a message must not be treated as an explicit title.
	if err := db.QueryRowContext(ctx, `SELECT
		EXISTS(SELECT 1 FROM pragma_table_list WHERE schema='main' AND name='threads' AND type='table')
		AND (SELECT COUNT(*) FROM pragma_table_info('threads') WHERE name IN ('id','title'))=2`).Scan(&table); err != nil || !table {
		return ErrFolder
	}
	rows, err := db.QueryContext(ctx, `SELECT id FROM main.threads WHERE typeof(id)='text' AND length(CAST(id AS blob)) BETWEEN 1 AND 128`)
	if err != nil {
		return err
	}
	defer rows.Close()
	matches := make(map[string]string)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		key := usage.Digest(s.salt, string(usage.Codex), id)
		if known[key] && named[key] == "" {
			matches[key] = id
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	query, err := db.PrepareContext(ctx, `SELECT title FROM main.threads WHERE id=? AND typeof(title)='text'
		AND length(CAST(title AS blob)) BETWEEN 1 AND 4096 GROUP BY id HAVING COUNT(*)=1`)
	if err != nil {
		return err
	}
	defer query.Close()
	for key, id := range matches {
		var title string
		if err := query.QueryRowContext(ctx, id).Scan(&title); errors.Is(err, sql.ErrNoRows) {
			continue
		} else if err != nil {
			return err
		}
		if title = displayTitle(title); title != "" {
			found[key] = title
		}
	}
	return nil
}
