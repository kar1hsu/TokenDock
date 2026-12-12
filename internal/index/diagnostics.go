package index

import (
	"bytes"
	"encoding/json"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

// Notes count file-local observations. They are not answers or estimates
// of lost tokens. On append we add only the newly consumed observations.
type Notes struct {
	ForkBases, Resets, NonUsage int
}

const addNotes = `INSERT INTO file_notes(tool,file_id,fork_bases,resets,non_usage) VALUES(?,?,?,?,?)
 ON CONFLICT(tool,file_id) DO UPDATE SET
 fork_bases=fork_bases+excluded.fork_bases,
 resets=resets+excluded.resets,
 non_usage=non_usage+excluded.non_usage`

// Only inspect the outer discriminator at the start of an oversized
// Codex record. Stop at nested structures. A pasted transcript, a nested
// type or an unrecognised envelope must not suppress a real warning.
func knownNonUsage(tool usage.Tool, prefix []byte) bool {
	if tool != usage.Codex {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(prefix[:min(len(prefix), 2048)]))
	if start, err := dec.Token(); err != nil || start != json.Delim('{') {
		return false
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return false
		}
		value, err := dec.Token()
		if err != nil {
			return false
		}
		if key == "type" {
			return value == "compacted" || value == "response_item"
		}
		if _, nested := value.(json.Delim); nested {
			return false
		}
	}
	return false
}
