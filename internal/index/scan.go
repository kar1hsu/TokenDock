package index

import (
	"bufio"
	"context"
	"crypto/sha256"
	"database/sql"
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

// Only a change in accounting or grouping needs to hold back the first
// snapshot. Timing-only upgrades keep the previous reports visible.
func groupingVersion(tool usage.Tool) int {
	if tool == usage.Codex {
		return 5
	}
	return 4
}

func parserVersion(tool usage.Tool, native bool) int {
	if tool == usage.Codex {
		return 7 // v6 plus per-response Fast tier
	}
	if tool == usage.Claude {
		return 6 // v5 plus byte positions of explicit title records
	}
	if tool == usage.Gravity && !native {
		return groupingVersion(tool)
	}
	return groupingVersion(tool) + 1
}

const maxLine = 12 << 20

type Progress struct {
	Done, Total, Skipped, Changed int
	Missing                       bool
	TitlesChanged                 bool
}

type fileState struct {
	size, modified, offset int64
	signature              string
	cursor                 string
	issues, version        int
	native                 dbStamp
}

func (s *Store) states(ctx context.Context, t usage.Tool) (map[string]fileState, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT file_id,f.size,f.modified,consumed,signature,cursor,issues,version,
	    COALESCE(g.size,0),COALESCE(g.modified,0) FROM files f LEFT JOIN gravity_sync g USING(tool,file_id) WHERE f.tool=?`, t)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	old := map[string]fileState{}
	for rows.Next() {
		var id string
		var f fileState
		if err := rows.Scan(&id, &f.size, &f.modified, &f.offset, &f.signature, &f.cursor, &f.issues, &f.version, &f.native.size, &f.native.modified); err != nil {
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
		p.TitlesChanged = s.setTitles(t, nil)
		return p, nil
	}
	sort.Slice(files, func(i, j int) bool { return files[i].info.ModTime().After(files[j].info.ModTime()) })
	p.Total = len(files)
	if notify != nil {
		notify(p)
	}
	var claude map[string]string
	if t == usage.Claude {
		claude = make(map[string]string)
	}
	for _, item := range files {
		if err := ctx.Err(); err != nil {
			return p, err
		}
		prev, exists := old[item.id]
		delete(old, item.id)
		changed, failed := false, false
		if !exists || prev.version != parserVersion(t, st.NativeTiming) || prev.size != item.info.Size() || prev.modified != item.info.ModTime().UnixNano() {
			if err := s.readFile(ctx, item, &prev, st.NativeTiming); err != nil {
				if ctx.Err() != nil {
					return p, ctx.Err()
				}
				p.Skipped++
				failed = true
			} else {
				changed = true
				prev.native = dbStamp{}
			}
		}
		if t == usage.Claude && !failed {
			s.claudeTitle(item, prev.cursor, changed, claude)
		}
		if st.NativeTiming && !failed {
			updated, err := s.syncNative(ctx, item, prev.native)
			if err != nil {
				return p, err
			}
			changed = changed || updated
		}
		if changed {
			p.Changed++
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
	switch {
	case t == usage.Claude:
		p.TitlesChanged = s.setTitles(t, claude)
	case t == usage.Codex && st.Folder == "":
		p.TitlesChanged = s.syncCodexTitles(ctx)
	case t == usage.Gravity && st.ProjectLinks && st.Folder == "" && p.Skipped == 0:
		titles := make(map[string]string)
		changed, err := s.syncProjects(ctx, files, titles)
		if err != nil {
			return p, err
		}
		if changed && p.Changed == 0 {
			p.Changed = 1
		}
		p.TitlesChanged = s.setTitles(t, titles)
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
(tool,file_id,event_id,turn_id,at,rank,legacy,model,project_id,project_name,input,output,cache_read,cache_write,reasoning,missing,partial,fast)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(tool,file_id,event_id) DO UPDATE SET
 at=excluded.at,rank=excluded.rank,model=excluded.model,project_id=excluded.project_id,project_name=excluded.project_name,
 input=excluded.input,output=excluded.output,cache_read=excluded.cache_read,cache_write=excluded.cache_write,
 reasoning=excluded.reasoning,missing=excluded.missing,partial=excluded.partial,fast=excluded.fast
 WHERE (excluded.rank,excluded.at,excluded.output)>=(events.rank,events.at,events.output)`

// Upgrade a clean single-thread rollout using its first header. Replaying
// is necessary for v3 child links, old warnings, or ambiguous headers.
func (s *Store) upgradeMain(ctx context.Context, f *os.File, id string, prev fileState) (bool, error) {
	var old usage.Cursor
	if json.Unmarshal([]byte(prev.cursor), &old) != nil || old.Session == "" || old.Fork || prev.issues != 0 {
		return false, nil
	}
	first, err := bufio.NewReaderSize(io.NewSectionReader(f, 0, prev.offset), 128<<10).ReadSlice('\n')
	if err != nil {
		return false, nil
	}
	p := usage.Parser{Tool: usage.Codex, Salt: s.salt}
	if _, err = p.Parse(first); err != nil || !p.Cursor.Start || p.Cursor.Session != old.Session ||
		p.Cursor.RootSession != old.RootSession || (prev.version == 3 && p.Cursor.RootSession != "") {
		return false, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE files SET version=? WHERE tool='codex' AND file_id=? AND version=?
        AND NOT EXISTS(SELECT 1 FROM turn_info WHERE tool='codex' AND file_id=? AND session_id<>?)`,
		groupingVersion(usage.Codex), id, prev.version, id, old.Session)
	if err != nil {
		return false, err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return false, err
	}
	if err := saveOrigin(ctx, tx, id, &p); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

const putTiming = `INSERT OR REPLACE INTO generation_times(tool,file_id,event_id,elapsed_ms,clock,first_ms) VALUES(?,?,?,?,?,?)`

func (s *Store) readFile(ctx context.Context, item candidate, prev *fileState, nativeTiming bool) error {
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
	tool := item.root.Tool
	version := parserVersion(tool, nativeTiming)
	unchanged := prev.size == size && prev.modified == item.info.ModTime().UnixNano() && prev.signature == sig
	if tool == usage.Codex && plain && (prev.version == 3 || prev.version == 4) && unchanged {
		if done, err := s.upgradeMain(ctx, f, item.id, *prev); err != nil {
			return err
		} else if done {
			prev.version = groupingVersion(tool)
		}
	}
	clocksOnly := unchanged && prev.version == groupingVersion(tool) && prev.version < version
	tierOnly := unchanged && tool == usage.Codex && prev.version == 6
	titlesOnly := unchanged && tool == usage.Claude && prev.version == 5
	resume := plain && prev.version == version && size > prev.size && prev.offset <= prev.size && prev.offset >= 0
	parser := usage.Parser{Tool: item.root.Tool, Salt: s.salt, Cursor: usage.Cursor{Session: item.session}}
	var cursor fileCursor
	if titlesOnly {
		titlesOnly = json.Unmarshal([]byte(prev.cursor), &cursor.Cursor) == nil
	} else if resume {
		oldSig, err := prefixSignature(f, prev.size)
		resume = err == nil && oldSig == prev.signature && json.Unmarshal([]byte(prev.cursor), &cursor) == nil
	}
	if resume || titlesOnly {
		parser.Cursor = cursor.Cursor
	} else {
		cursor = fileCursor{}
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
	if nativeTiming && resume {
		// Even if the database was flushed first or this scan is cancelled,
		// the newly appended step must be reconsidered on the next pass.
		if _, err = tx.ExecContext(ctx, `DELETE FROM gravity_sync WHERE tool=? AND file_id=?`, tool, item.id); err != nil {
			return err
		}
	}
	if !resume && !clocksOnly && !titlesOnly && !tierOnly {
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
	var upgradeTier *sql.Stmt
	if tool == usage.Codex && (tierOnly || clocksOnly) {
		// Model and tier come from the same settings snapshot. Match the
		// existing winner without replacing its counts, links or clocks.
		upgradeTier, err = tx.PrepareContext(ctx, `UPDATE events SET fast=?1,model=COALESCE(NULLIF(?2,''),model)
			WHERE tool='codex' AND file_id=?3 AND event_id=?4 AND rank=?5 AND at=?6
			AND input=?7 AND output=?8 AND cache_read=?9 AND cache_write=?10
			AND (fast<>?1 OR (?2<>'' AND model<>?2))`)
		if err != nil {
			return err
		}
		defer upgradeTier.Close()
	}
	var registered string
	var notes Notes
	trackTitles := tool == usage.Claude && primaryClaudeFile(item) && singleLink(f, info)
	n, err := readLines(ctx, stream, !plain, func(at int64, line []byte, oversized bool) error {
		if trackTitles && !oversized && cursor.recordTitle(line, offset+at, parser.Cursor.Session, s.salt) {
			return nil
		}
		if titlesOnly {
			return nil
		}
		if oversized {
			parser.Cursor.Window = nil
			parser.Cursor.Item = nil
			parser.Cursor.Claude = nil
			if knownNonUsage(tool, line) {
				notes.NonUsage++
			} else {
				issues++
			}
			return nil
		}
		e, err := parser.Parse(line)
		if err != nil {
			switch err {
			case usage.ErrForkBaseline:
				notes.ForkBases++
			case usage.ErrCounterReset:
				notes.Resets++
			default:
				issues++
			}
			return nil
		}
		if upgradeTier != nil && e != nil {
			if _, err := upgradeTier.ExecContext(ctx, e.Fast, e.Model, item.id, e.ID, e.Rank, e.At,
				e.Input, e.Output, e.Read, e.Write); err != nil {
				return err
			}
		}
		if tierOnly {
			return nil
		}
		if clocksOnly {
			return backfillClock(ctx, tx, item.id, &parser, e)
		}
		if parser.Origin != nil {
			if err := saveOrigin(ctx, tx, item.id, &parser); err != nil {
				return err
			}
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
			if _, err := group.ExecContext(ctx, tool, item.id, boundary.Turn, parser.Cursor.Session, boundary.Start, boundary.End, boundary.Duration, boundary.FirstMS); err != nil {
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
		if e != nil {
			result, err := stmt.ExecContext(ctx, tool, item.id, e.ID, e.Turn, e.At, e.Rank, e.Legacy, e.Model, e.Project.ID, e.Project.Name,
				e.Input, e.Output, e.Read, e.Write, e.Reason, e.Missing, e.Partial, e.Fast)
			if err != nil {
				return err
			}
			// Only attach timing to the winning block. Ignored duplicates
			// cannot change a newer record's clock.
			if n, err := result.RowsAffected(); err != nil || n == 0 {
				return err
			}
			if nativeTiming {
				err := savePlannerStep(ctx, tx, item.id, e, parser.Step)
				if err != nil {
					return err
				}
			}
		}
		if timing := parser.Timing; timing != nil {
			_, err = tx.ExecContext(ctx, putTiming, tool, item.id, timing.EventID, timing.Millis, timing.Clock, timing.FirstMS)
		}
		return err
	})
	if err != nil {
		return err
	}
	if clocksOnly || titlesOnly || tierOnly {
		issues = prev.issues
	} else if notes != (Notes{}) {
		if _, err = tx.ExecContext(ctx, addNotes, tool, item.id, notes.ForkBases, notes.Resets, notes.NonUsage); err != nil {
			return err
		}
	}
	offset += n
	if !plain {
		offset = size
	}
	cursor.Cursor = parser.Cursor
	data, err := json.Marshal(cursor)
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
	if err := tx.Commit(); err != nil {
		return err
	}
	prev.cursor = string(data)
	return nil
}

// A partial last line of a live file remains pending until the next append.
// For oversized records the visitor receives a short prefix, never a
// parseable record. Keep the same memory cap for inline binary data.
func readLines(ctx context.Context, stream io.Reader, sealed bool, visit func(at int64, line []byte, oversized bool) error) (int64, error) {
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
		oversized := n > maxLine
		if oversized {
			line = scratch[:min(2048, len(scratch))]
		} else if len(scratch) > 0 {
			line = append(scratch, fragment...)
		}
		if err == io.EOF && !sealed && (oversized || !json.Valid(line)) {
			return offset, nil
		}
		if err := visit(offset, line, oversized); err != nil {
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
