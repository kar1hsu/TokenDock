package usage

import "encoding/json"

// Boundary is the clock of a question including tool calls. It never
// supplies the generation clock, which belongs to individual messages.
type Boundary struct {
	Turn                  string
	RootSession, RootTurn string // salted keys, separate from the thread's own clock
	Start, End, Duration  int64
	FirstMS               int64 // Codex reports the wait once per foreground task
}

// Codex writes session_meta.id per thread. Keep that key for accounting,
// including legacy deltas, even when the UI groups it under another thread.
// A fork is a history source, not evidence of a background task.
func (p *Parser) codexRoot(line []byte) string {
	var header struct {
		Payload struct {
			Session string          `json:"session_id"`
			Parent  string          `json:"parent_thread_id"`
			Kind    string          `json:"thread_source"`
			Source  json.RawMessage `json:"source"`
		} `json:"payload"`
	}
	if json.Unmarshal(line, &header) != nil {
		return ""
	}
	v := header.Payload
	if v.Parent == "" && len(v.Source) > 0 && v.Source[0] == '{' {
		// Older clients nested the parent under the subagent source.
		var source struct {
			Subagent struct {
				Spawn struct {
					Parent string `json:"parent_thread_id"`
				} `json:"thread_spawn"`
			} `json:"subagent"`
		}
		if json.Unmarshal(v.Source, &source) == nil {
			v.Parent = source.Subagent.Spawn.Parent
		}
	}
	if v.Parent == "" && v.Kind != "guardian_review" && v.Kind != "subagent" {
		return ""
	}
	// The session ID points directly to the root even for nested agents.
	for _, id := range []string{v.Session, v.Parent} {
		if id != "" {
			if key := Digest(p.Salt, "codex", id); key != p.Cursor.Session {
				return key
			}
		}
	}
	return ""
}

// A session key in the turn column means there was no reliable question
// boundary. Keep the tokens in session totals without inventing an answer.
func (p *Parser) group() string {
	if p.Cursor.Turn != "" {
		return p.Cursor.Turn
	}
	return p.Cursor.Session
}

func (p *Parser) claudeSession(raw string) {
	if raw == "" {
		return
	}
	key := Digest(p.Salt, string(Claude), raw)
	if key != p.Cursor.Session {
		p.Cursor = Cursor{Session: key}
	}
}

// Only inspect block types, never the text of a Claude prompt or tool output.
type fieldPresent bool

func (f *fieldPresent) UnmarshalJSON(raw []byte) error {
	*f = string(raw) != "null"
	return nil
}

type promptBlocks struct{ tool, thinkingFirst bool }

func (b *promptBlocks) UnmarshalJSON(raw []byte) error {
	if len(raw) == 0 || raw[0] != '[' {
		return nil
	}
	var blocks []struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return err
	}
	b.thinkingFirst = len(blocks) > 0 && blocks[0].Type == "thinking"
	for _, part := range blocks {
		if part.Type == "tool_result" {
			b.tool = true
		}
	}
	return nil
}

func (p *Parser) claudeStart(line []byte) bool {
	var l struct {
		Type    string       `json:"type"`
		ID      string       `json:"uuid"`
		Request clockText    `json:"id"`
		Parent  clockText    `json:"parentUuid"`
		Subtype string       `json:"subtype"`
		Session string       `json:"sessionId"`
		CWD     string       `json:"cwd"`
		Prompt  string       `json:"promptId"`
		At      string       `json:"timestamp"`
		Meta    bool         `json:"isMeta"`
		Compact bool         `json:"isCompactSummary"`
		Result  fieldPresent `json:"toolUseResult"`
		Message struct {
			Content promptBlocks `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &l) != nil {
		return false
	}
	switch l.Type {
	case "api-request", "attachment", "system", "user":
	default:
		return false
	}
	if l.Type == "system" && l.Subtype != "api_error" && l.Subtype != "retry" {
		return true
	}
	if l.Type == "user" && (l.Meta || l.Compact) {
		return true
	}
	p.claudeSession(l.Session)
	at := timestamp(l.At)
	switch l.Type {
	case "api-request":
		p.rememberStart("send", string(l.Request), at)
		return true
	case "attachment":
		// Collapse the parent link now. The attachment timestamp is not
		// a clock and its payload is never part of the cursor.
		p.rememberStart("node", l.ID, p.claudeTime("node", string(l.Parent)))
		return true
	}
	p.rememberStart("node", l.ID, at)
	if l.Type != "user" || l.Message.Content.tool || bool(l.Result) {
		return true
	}
	p.setOrigin(l.CWD, false)
	p.Cursor.Turn = ""
	switch {
	case l.Prompt != "":
		p.Cursor.Turn = Digest(p.Salt, p.Cursor.Session, "prompt", l.Prompt)
	case l.ID != "":
		p.Cursor.Turn = Digest(p.Salt, p.Cursor.Session, "user", l.ID)
	default:
		return true
	}
	p.Boundary = &Boundary{Turn: p.Cursor.Turn, Start: at}
	return true
}
