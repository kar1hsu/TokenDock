package index

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/kar1hsu/TokenDock/internal/usage"
	"github.com/klauspost/compress/zstd"
)

// v4 adds parent links for Codex. Other sources keep their v3 cursors.
func parserVersion(tool usage.Tool) int {
	if tool == usage.Codex {
		return 4
	}
	return 3
}

const maxLine = 12 << 20

type Progress struct {
	Done, Total, Skipped, Changed int
	Missing                       bool
}

type fileState struct {
	size, modified, offset int64
	signature              string
	cursor                 string
	issues, version        int
}

func (s *Store) states(ctx context.Context, t usage.Tool) (map[string]fileState, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT file_id,size,modified,consumed,signature,cursor,issues,version FROM files WHERE tool=?", t)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	old := map[string]fileState{}
	for rows.Next() {
		var id string
		var f fileState
		if err := rows.Scan(&id, &f.size, &f.modified, &f.offset, &f.signature, &f.cursor, &f.issues, &f.version); err != nil {
			return nil, err
		}
		old[id] = f
	}
	return old, rows.Err()
}

// Scan is run on the single writer worker. A live client can rotate or append a
// file between directory enumeration and reading. Keep the last good version
// until a complete replacement and its cursor can commit together.
func (s *Store) Scan(ctx context.Context, t usage.Tool, notify func(Progress)) (Progress, error) {
	var p Progress
	st, err := s.Status(ctx, t)
	if err != nil || !st.Enabled {
		return p, err
	}
	old, err := s.states(ctx, t)
	if err != nil {
		return p, err
	}
	var files []candidate
	var found bool
	for _, root := range s.Roots(st) {
		if ctx.Err() != nil {
			return p, ctx.Err()
		}
		list, err := listRoot(ctx, root, s.salt)
		if ctx.Err() != nil {
			return p, ctx.Err()
		}
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			p.Skipped++
			continue
		}
		found = true
		files = append(files, list...)
	}
	if !found {
		p.Missing = p.Skipped == 0
		return p, nil
	}
	sort.Slice(files, func(i, j int) bool { return files[i].info.ModTime().After(files[j].info.ModTime()) })
	p.Total = len(files)
	if notify != nil {
		notify(p)
	}
	for _, item := range files {
		if err := ctx.Err(); err != nil {
			return p, err
		}
		prev, exists := old[item.id]
		delete(old, item.id)
		if !exists || prev.version != parserVersion(t) || prev.size != item.info.Size() || prev.modified != item.info.ModTime().UnixNano() {
			if err := s.readFile(ctx, item, prev); err != nil {
				if ctx.Err() != nil {
					return p, ctx.Err()
				}
				p.Skipped++
			} else {
				p.Changed++
			}
		}
		p.Done++
		if notify != nil {
			notify(p)
		}
	}
	if p.Skipped == 0 && len(old) > 0 {
		// Only reconcile vanished paths after a successful directory scan.
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return p, err
		}
		defer tx.Rollback()
		for key := range old {
			if _, err = tx.ExecContext(ctx, "DELETE FROM files WHERE tool=? AND file_id=?", t, key); err != nil {
				return p, err
			}
			p.Changed++
		}
		if err := tx.Commit(); err != nil {
			return p, err
		}
	}
	if p.Skipped == 0 && (p.Changed != 0 || st.Updated == 0) {
		_, err = s.db.ExecContext(ctx, "UPDATE sources SET updated=? WHERE tool=?", time.Now().Unix(), t)
	}
	return p, err
}

// Fingerprint both ends of the old prefix. File length alone can't distinguish
// a normal append from truncate-and-rewrite or a replaced session.
func prefixSignature(f *os.File, size int64) (string, error) {
	h := sha256.New()
	n := min(size, int64(4096))
	if _, err := io.CopyN(h, io.NewSectionReader(f, 0, n), n); err != nil {
		return "", err
	}
	if size > n {
		if _, err := io.CopyN(h, io.NewSectionReader(f, size-n, n), n); err != nil {
			return "", err
		}
	}
	return string(h.Sum(nil)), nil
}

const putEvent = `INSERT INTO events
(tool,file_id,event_id,turn_id,at,rank,legacy,model,project_id,project_name,input,output,cache_read,cache_write,reasoning,missing,partial)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(tool,file_id,event_id) DO UPDATE SET
 at=excluded.at,rank=excluded.rank,model=excluded.model,project_id=excluded.project_id,project_name=excluded.project_name,
 input=excluded.input,output=excluded.output,cache_read=excluded.cache_read,cache_write=excluded.cache_write,
 reasoning=excluded.reasoning,missing=excluded.missing,partial=excluded.partial
 WHERE (excluded.rank,excluded.at,excluded.output)>=(events.rank,events.at,events.output)`

// Only child threads need new information from the body of a v3 file.
// For an unchanged, single-thread main rollout the header and existing
// cursor suffice. Mixed, forked, oversized or unreadable headers take
// the normal transactional replay path.
func (s *Store) upgradeMain(ctx context.Context, f *os.File, id string, prev fileState) (bool, error) {
	var old usage.Cursor
	if json.Unmarshal([]byte(prev.cursor), &old) != nil || old.Session == "" || old.Fork {
		return false, nil
	}
	first, err := bufio.NewReaderSize(io.NewSectionReader(f, 0, prev.offset), 128<<10).ReadSlice('\n')
	if err != nil {
		return false, nil
	}
	p := usage.Parser{Tool: usage.Codex, Salt: s.salt}
	if _, err = p.Parse(first); err != nil || !p.Cursor.Start || p.Cursor.Session != old.Session || p.Cursor.RootSession != "" {
		return false, nil
	}
	result, err := s.db.ExecContext(ctx, `UPDATE files SET version=? WHERE tool='codex' AND file_id=? AND version=3
        AND NOT EXISTS(SELECT 1 FROM turn_info WHERE tool='codex' AND file_id=? AND session_id<>?)`,
		parserVersion(usage.Codex), id, id, old.Session)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}

func (s *Store) readFile(ctx context.Context, item candidate, prev fileState) error {
	root, err := os.OpenRoot(item.root.Path)
	if err != nil {
		return err
	}
	defer root.Close()
	f, err := root.Open(item.rel)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || !os.SameFile(info, item.info) || info.Size() < item.info.Size() {
		return ErrFolder
	}
	size := item.info.Size()
	sig, err := prefixSignature(f, size)
	if err != nil {
		return err
	}
	plain := !strings.HasSuffix(item.rel, ".zst")
	version := parserVersion(item.root.Tool)
	if item.root.Tool == usage.Codex && plain && prev.version == 3 && prev.size == size && prev.modified == item.info.ModTime().UnixNano() && prev.signature == sig {
		if done, err := s.upgradeMain(ctx, f, item.id, prev); err != nil || done {
			return err
		}
	}
	resume := plain && prev.version == version && size > prev.size && prev.offset <= prev.size && prev.offset >= 0
	parser := usage.Parser{Tool: item.root.Tool, Salt: s.salt, Cursor: usage.Cursor{Session: item.session}}
	if resume {
		oldSig, err := prefixSignature(f, prev.size)
		resume = err == nil && oldSig == prev.signature && json.Unmarshal([]byte(prev.cursor), &parser.Cursor) == nil
	}
	var offset int64
	var issues int
	if resume {
		offset, issues = prev.offset, prev.issues
	}
	var stream io.Reader = io.NewSectionReader(f, offset, size-offset)
	if !plain {
		decoder, err := zstd.NewReader(stream, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(128<<20))
		if err != nil {
			return err
		}
		defer decoder.Close()
		stream = decoder
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	tool := item.root.Tool
	if !resume {
		if _, err = tx.ExecContext(ctx, "DELETE FROM files WHERE tool=? AND file_id=?", tool, item.id); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO files VALUES(?,?,0,0,0,X'','{}',0,?)`, tool, item.id, version); err != nil {
			return err
		}
	}
	stmt, err := tx.PrepareContext(ctx, putEvent)
	if err != nil {
		return err
	}
	defer stmt.Close()
	group, err := tx.PrepareContext(ctx, putTurn)
	if err != nil {
		return err
	}
	defer group.Close()
	var registered string
	n, err := readLines(ctx, stream, !plain, func(line []byte) error {
		if line == nil {
			parser.Cursor.Window = nil
			issues++
			return nil
		}
		e, err := parser.Parse(line)
		if err != nil {
			issues++
			return nil
		}
		var boundary usage.Boundary
		switch {
		case parser.Boundary != nil:
			boundary = *parser.Boundary
		case e != nil:
			boundary.Turn = e.Turn
		case parser.Message != nil:
			boundary.Turn = parser.Message.Turn
		}
		if boundary.Turn != "" && (parser.Boundary != nil || registered != boundary.Turn) {
			if _, err := group.ExecContext(ctx, tool, item.id, boundary.Turn, parser.Cursor.Session, boundary.Start, boundary.End, boundary.Duration); err != nil {
				return err
			}
			if root := parser.Cursor.RootSession; tool == usage.Codex && root != "" {
				if _, err := tx.ExecContext(ctx, putLink, item.id, boundary.Turn, root, boundary.RootTurn); err != nil {
					return err
				}
			}
			registered = boundary.Turn
		}
		if m := parser.Message; m != nil {
			return saveMessage(ctx, tx, item.id, m)
		}
		if timing := parser.Timing; timing != nil {
			_, err = tx.ExecContext(ctx, `INSERT OR REPLACE INTO generation_times(tool,file_id,event_id,elapsed_ms) VALUES(?,?,?,?)`,
				tool, item.id, timing.EventID, timing.Millis)
			return err
		}
		if e == nil {
			return nil
		}
		_, err = stmt.ExecContext(ctx, tool, item.id, e.ID, e.Turn, e.At, e.Rank, e.Legacy, e.Model, e.Project.ID, e.Project.Name,
			e.Input, e.Output, e.Read, e.Write, e.Reason, e.Missing, e.Partial)
		return err
	})
	if err != nil {
		return err
	}
	offset += n
	if !plain {
		offset = size
	}
	data, err := json.Marshal(parser.Cursor)
	if err != nil {
		return err
	}
	after, err := f.Stat()
	if err != nil || after.Size() < size {
		return io.ErrUnexpectedEOF
	}
	if after.Size() != size || !after.ModTime().Equal(item.info.ModTime()) {
		check, err := prefixSignature(f, size)
		if err != nil || check != sig {
			return io.ErrUnexpectedEOF
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE files SET size=?,modified=?,consumed=?,signature=?,cursor=?,issues=?,version=?
      WHERE tool=? AND file_id=?`, size, item.info.ModTime().UnixNano(), offset, []byte(sig), string(data), issues, version, tool, item.id)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// A partial last line of a live file remains pending until the next append.
// Bound memory even when a transcript contains large inline binary data.
func readLines(ctx context.Context, stream io.Reader, sealed bool, visit func([]byte) error) (int64, error) {
	r := bufio.NewReaderSize(stream, 128<<10)
	var offset, n int64
	var scratch []byte
	for {
		if err := ctx.Err(); err != nil {
			return offset, err
		}
		fragment, err := r.ReadSlice('\n')
		n += int64(len(fragment))
		if err == bufio.ErrBufferFull {
			if n <= maxLine {
				scratch = append(scratch, fragment...)
			}
			continue
		}
		if err != nil && err != io.EOF {
			return offset, err
		}
		if err == io.EOF && n == 0 {
			return offset, nil
		}
		line := fragment
		if n > maxLine {
			line = nil
		} else if len(scratch) > 0 {
			line = append(scratch, fragment...)
		}
		if err == io.EOF && !sealed && !json.Valid(line) {
			return offset, nil
		}
		if err := visit(line); err != nil {
			return offset, err
		}
		offset += n
		n = 0
		scratch = scratch[:0]
		if err == io.EOF {
			return offset, nil
		}
	}
}
