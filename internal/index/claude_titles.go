package index

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

// Only byte ranges, never the labels themselves, survive a restart.
// Embedding preserves the existing cursor format for incremental reads.
type fileCursor struct {
	usage.Cursor
	ManualTitle *titleRange `json:",omitempty"`
	AutoTitle   *titleRange `json:",omitempty"`
}

type titleRange struct {
	Offset int64
	Length int
}

const maxTitleLine = 16 << 10

func primaryClaudeFile(item candidate) bool {
	return strings.Count(filepath.ToSlash(item.rel), "/") == 1 && !strings.HasPrefix(filepath.Base(item.rel), "agent-")
}

// Project only the dedicated top-level records. In particular, a user
// message containing an example of a title record is never a title.
func claudeRecord(line []byte) (kind, id, title string) {
	if len(line) > maxTitleLine || !bytes.Contains(line, []byte(`-title"`)) {
		return
	}
	var row struct {
		Type   string  `json:"type"`
		ID     string  `json:"sessionId"`
		Manual *string `json:"customTitle"`
		Auto   *string `json:"aiTitle"`
	}
	if json.Unmarshal(line, &row) != nil {
		return
	}
	switch {
	case row.Type == "custom-title" && row.Manual != nil:
		return row.Type, row.ID, displayTitle(*row.Manual)
	case row.Type == "ai-title" && row.Auto != nil:
		return row.Type, row.ID, displayTitle(*row.Auto)
	}
	return
}

func (c *fileCursor) recordTitle(line []byte, offset int64, session, salt string) bool {
	kind, id, title := claudeRecord(line)
	if kind == "" {
		return false
	}
	if id != "" && usage.Digest(salt, string(usage.Claude), id) != session {
		return true
	}
	var ref *titleRange
	if title != "" {
		ref = &titleRange{offset, len(line)}
	}
	if kind == "custom-title" {
		c.ManualTitle = ref
	} else {
		c.AutoTitle = ref
	}
	return true
}

func (s *Store) claudeTitle(item candidate, raw string, changed bool, next map[string]string) {
	if !primaryClaudeFile(item) || !strings.Contains(raw, `Title"`) {
		return
	}
	var c fileCursor
	if json.Unmarshal([]byte(raw), &c) != nil || c.Session == "" || next[c.Session] != "" {
		return
	}
	ref, want := c.ManualTitle, "custom-title"
	if ref == nil {
		ref, want = c.AutoTitle, "ai-title"
	}
	if ref == nil || ref.Length <= 0 || ref.Length > maxTitleLine || ref.Offset < 0 || ref.Offset > item.info.Size()-int64(ref.Length) {
		return
	}
	if !changed {
		s.reportMu.Lock()
		cached := s.titles[usage.Claude][c.Session]
		s.reportMu.Unlock()
		if cached != "" {
			next[c.Session] = cached
			return
		}
	}
	f, err := openMetadata(item.root.Path, item.rel, item.info)
	if err != nil {
		return
	}
	defer f.Close()
	line := make([]byte, ref.Length)
	if _, err := f.ReadAt(line, ref.Offset); err != nil {
		return
	}
	kind, id, title := claudeRecord(line)
	if kind == want && title != "" && (id == "" || usage.Digest(s.salt, string(usage.Claude), id) == c.Session) {
		next[c.Session] = title
	}
}
