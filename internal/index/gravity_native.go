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
	id := s.nativeSession(item)
	if id == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(item.root.Path), "conversations", id+".db")
}

func (s *Store) nativeSession(item candidate) string {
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
	return id
}

type dbStamp struct{ size, modified int64 }

func stamp(info fs.FileInfo) dbStamp { return dbStamp{info.Size(), info.ModTime().UnixNano()} }

// Immutable readers must never see a partially committed native write.
// Defer the optional lookup until the next scan if there is an active log.
func nativeStat(path string) (fs.FileInfo, error) {
	info, _, err := nativeFiles(path, false)
	return info, err
}

func nativeFiles(path string, allowWAL bool) (fs.FileInfo, fs.FileInfo, error) {
	if path == "" || checkDir(filepath.Dir(path)) != nil {
		return nil, nil, ErrFolder
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || !localEntry(path, info) || info.Size() < 100 {
		return nil, nil, ErrFolder
	}
	var wal fs.FileInfo
	for _, suffix := range []string{"-wal", "-journal"} {
		side, err := os.Lstat(path + suffix)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !side.Mode().IsRegular() || !localEntry(path+suffix, side) {
			return nil, nil, ErrFolder
		}
		if side.Size() != 0 {
			if !allowWAL || suffix != "-wal" || side.Size() < 32 || side.Size() > 64<<20 {
				return nil, nil, ErrFolder
			}
			wal = side
		}
	}
	return info, wal, nil
}

// Only handles explicitly opened and checked by TokenDock are visible to
// SQLite. No other file (including a shared memory file) can be opened.
type nativeFS map[string]nativeHandle

type nativeHandle struct {
	file *os.File
	info fs.FileInfo
}

type nativeFile struct {
	*io.SectionReader
	info fs.FileInfo
}

func (f nativeFile) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f nativeFile) Close() error               { return nil }

func (v nativeFS) Open(name string) (fs.File, error) {
	h, ok := v[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return nativeFile{io.NewSectionReader(h.file, 0, h.info.Size()), h.info}, nil
}

func sameNativeFile(a, b fs.FileInfo) bool {
	return a == nil && b == nil || a != nil && b != nil && os.SameFile(a, b) && stamp(a) == stamp(b)
}

func readNativeDB(ctx context.Context, path string, before, wal fs.FileInfo, read func(context.Context, *sql.DB) error) error {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer root.Close()
	handles := nativeFS{}
	for suffix, expected := range map[string]fs.FileInfo{"": before, "-wal": wal} {
		if expected == nil {
			continue
		}
		f, err := root.Open(filepath.Base(path) + suffix)
		if err != nil {
			return err
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil || !sameNativeFile(expected, info) || !singleLink(f, info) {
			return ErrFolder
		}
		handles["source.db"+suffix] = nativeHandle{f, info}
	}

	name, fsys, err := vfs.New(handles)
	if err != nil {
		return err
	}
	defer fsys.Close()
	mode := "&immutable=1"
	if wal != nil {
		// On this private read-only VFS, exclusive mode keeps SQLite's
		// WAL index in memory. VFS locks are no-ops on the host files.
		mode = "&_pragma=locking_mode(EXCLUSIVE)"
	}
	db, err := sql.Open("sqlite", "file:source.db?mode=ro&vfs="+name+mode+"&_pragma=query_only(1)&_pragma=trusted_schema(0)&_pragma=temp_store(2)&_pragma=busy_timeout(0)")
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := read(ctx, db); err != nil {
		return err
	}
	after, nextWAL, err := nativeFiles(path, wal != nil)
	if err != nil || !sameNativeFile(before, after) || !sameNativeFile(wal, nextWAL) {
		return ErrFolder
	}
	return ctx.Err()
}

// Native payloads can contain much more than timing. Request only bounded
// metadata for confirmed transcript steps and skip unrecognised encodings.
func nativeClocks(ctx context.Context, path string, before fs.FileInfo, steps []plannerResponse) ([]usage.Timing, error) {
	var clocks []usage.Timing
	err := readNativeDB(ctx, path, before, nil, func(ctx context.Context, db *sql.DB) error {
		var err error
		clocks, err = readClocks(ctx, db, steps)
		return err
	})
	if err != nil {
		return nil, err
	}
	return clocks, nil
}

func readClocks(ctx context.Context, db *sql.DB, steps []plannerResponse) ([]usage.Timing, error) {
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
	return slices.DeleteFunc(clocks, func(c usage.Timing) bool { return c.Millis == 0 }), nil
}
