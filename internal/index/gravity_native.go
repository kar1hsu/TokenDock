package index

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kar1hsu/TokenDock/internal/usage"
	"modernc.org/sqlite/vfs"
)

// The native database is never a directory source. A granted, default brain
// transcript can nominate just its own sibling database in the same client.
func (s *Store) nativePath(item candidate) string {
	if item.root.Tool != usage.Gravity || !item.root.Allow(item.rel, false) {
		return ""
	}
	switch item.root.Variant {
	case "antigravity", "antigravity-ide", "antigravity-cli":
	default:
		return ""
	}
	base := filepath.Join(s.home, ".gemini", item.root.Variant)
	if item.root.Path != filepath.Join(base, "brain") {
		return ""
	}
	id, _, _ := strings.Cut(filepath.ToSlash(item.rel), "/")
	if len(id) == 0 || len(id) > 128 {
		return ""
	}
	for _, ch := range id {
		if !(ch >= '0' && ch <= '9' || ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch == '-' || ch == '_') {
			return ""
		}
	}
	if !filepath.IsLocal(id + ".db") {
		return ""
	}
	return filepath.Join(base, "conversations", id+".db")
}

type dbStamp struct{ size, modified int64 }

func stamp(info fs.FileInfo) dbStamp { return dbStamp{info.Size(), info.ModTime().UnixNano()} }

// Immutable readers must never see a partially committed native write.
// Defer the optional lookup until the next scan if there is an active log.
func nativeStat(path string) (fs.FileInfo, error) {
	if path == "" || checkDir(filepath.Dir(path)) != nil {
		return nil, ErrFolder
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || !localEntry(path, info) || info.Size() < 100 {
		return nil, ErrFolder
	}
	for _, suffix := range []string{"-wal", "-journal"} {
		side, err := os.Lstat(path + suffix)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !side.Mode().IsRegular() || !localEntry(path+suffix, side) || side.Size() != 0 {
			return nil, ErrFolder
		}
	}
	return info, nil
}

// SQLite sees a single, already-verified read-only file handle. It cannot
// resolve another filename, open a sidecar, or write even a journal.
type clockFS struct {
	file *os.File
	info fs.FileInfo
}

type clockFile struct {
	*io.SectionReader
	info fs.FileInfo
}

func (f clockFile) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f clockFile) Close() error               { return nil }

func (v clockFS) Open(name string) (fs.File, error) {
	if name != "clock.db" {
		return nil, fs.ErrNotExist
	}
	return clockFile{io.NewSectionReader(v.file, 0, v.info.Size()), v.info}, nil
}

// Native payloads can contain much more than timing. Request only bounded
// metadata for confirmed transcript steps and skip unrecognised encodings.
func nativeClocks(ctx context.Context, path string, before fs.FileInfo, steps []plannerResponse) ([]usage.Timing, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(filepath.Base(path))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !os.SameFile(before, info) || stamp(info) != stamp(before) || !singleLink(f, info) {
		return nil, ErrFolder
	}

	name, fsys, err := vfs.New(clockFS{f, info})
	if err != nil {
		return nil, err
	}
	defer fsys.Close()
	db, err := sql.Open("sqlite", "file:clock.db?mode=ro&immutable=1&vfs="+name+"&_pragma=query_only(1)&_pragma=trusted_schema(0)&_pragma=temp_store(2)&_pragma=busy_timeout(0)")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var tables int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_list WHERE schema='main' AND type='table' AND name IN ('steps','gen_metadata')`).Scan(&tables); err != nil {
		return nil, err
	}
	if tables != 2 {
		return nil, ErrFolder
	}
	step, err := db.PrepareContext(ctx, `SELECT metadata FROM main.steps WHERE idx=? AND step_type=15 AND typeof(metadata)='blob' AND length(metadata) BETWEEN 1 AND 1048576`)
	if err != nil {
		return nil, err
	}
	defer step.Close()
	generation, err := db.PrepareContext(ctx, `SELECT data FROM main.gen_metadata WHERE idx=? AND typeof(data)='blob' AND length(data) BETWEEN 1 AND 4194304`)
	if err != nil {
		return nil, err
	}
	defer generation.Close()
	var clocks []usage.Timing
	seen := make(map[int64]int)
	for _, p := range steps {
		var blob []byte
		err = step.QueryRowContext(ctx, p.step).Scan(&blob)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		id, ok := p.generation(blob)
		if !ok {
			continue
		}
		if prev, found := seen[id]; found {
			// An ambiguous link cannot time either response. Discard
			// the earlier match as well, independent of transcript order.
			if prev >= 0 {
				clocks[prev].Millis = 0
			}
			continue
		}
		seen[id] = -1
		err = generation.QueryRowContext(ctx, id).Scan(&blob)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if timing, ok := p.timing(blob); ok {
			seen[id] = len(clocks)
			clocks = append(clocks, timing)
		}
	}
	after, err := nativeStat(path)
	if err != nil || !os.SameFile(before, after) || stamp(before) != stamp(after) {
		return nil, ErrFolder
	}
	return slices.DeleteFunc(clocks, func(c usage.Timing) bool { return c.Millis == 0 }), nil
}
