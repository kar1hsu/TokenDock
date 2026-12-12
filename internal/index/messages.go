package index

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"io"
	"os"
	"strings"
	"time"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

// Version 2 only adds optional Codex message clocks. Version 1 cursors and
// accounting events remain usable, including those in large older archives.
const messageVersion = 2

func fileVersion(t usage.Tool) int {
	if t == usage.Codex {
		return messageVersion
	}
	return parserVersion
}

func (old fileState) compatible(t usage.Tool) bool {
	return old.version == parserVersion || old.version == fileVersion(t)
}

func (old fileState) needsMessageTimes(item candidate, since time.Time) bool {
	return old.version == parserVersion && item.root.Tool == usage.Codex && !strings.HasSuffix(item.rel, ".zst") &&
		old.modified >= since.UnixNano()
}

func saveMessage(ctx context.Context, tx *sql.Tx, fileID string, m *usage.MessageTiming) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO message_times
		(tool,file_id,message_id,turn_id,at,elapsed_ms,content_tokens,model,project_id,project_name)
		VALUES('codex',?,?,?,?,?,?,?,?,?)
		ON CONFLICT(tool,file_id,message_id) DO UPDATE SET
			turn_id=excluded.turn_id,at=excluded.at,elapsed_ms=excluded.elapsed_ms,content_tokens=excluded.content_tokens,
			model=excluded.model,project_id=excluded.project_id,project_name=excluded.project_name
		WHERE excluded.at>=message_times.at`, fileID, m.ID, m.Turn, m.At, m.Millis, m.Tokens, m.Model, m.Project.ID, m.Project.Name)
	return err
}

// On upgrade, replay only the tail of a recently active plain log. Never
// feed this pass into the usage ledger or advance the saved file cursor.
func recoverMessages(ctx context.Context, tx *sql.Tx, f *os.File, fileID string, end int64, parser usage.Parser, since time.Time) error {
	const tail = 16 << 20
	start := max(int64(0), end-tail)
	if start > 0 {
		// Skip the first fragment when the byte limit splits a JSON line.
		r := bufio.NewReader(io.NewSectionReader(f, start-1, end-start+1))
		start--
		for {
			fragment, err := r.ReadSlice('\n')
			start += int64(len(fragment))
			if err == bufio.ErrBufferFull {
				continue
			}
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
			break
		}
	}
	parser.Cursor.Window = nil
	if start == 0 {
		parser.Cursor = usage.Cursor{Session: parser.Cursor.Session}
	}
	_, err := readLines(ctx, io.NewSectionReader(f, start, end-start), true, func(line []byte) error {
		if !bytes.Contains(line, []byte("content_token_count")) && !bytes.Contains(line, []byte("turn_context")) &&
			!bytes.Contains(line, []byte("session_meta")) {
			return nil
		}
		_, _ = parser.Parse(line)
		if m := parser.Message; m != nil && m.At > since.UnixMilli() {
			return saveMessage(ctx, tx, fileID, m)
		}
		return nil
	})
	return err
}
