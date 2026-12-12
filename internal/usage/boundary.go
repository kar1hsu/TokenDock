package usage

import "encoding/json"

// Boundary is the clock of a question including tool calls. It never
// supplies the generation clock, which belongs to individual messages.
type Boundary struct {
	Turn                 string
	Start, End, Duration int64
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

type promptBlocks struct{ tool bool }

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
	for _, part := range blocks {
		if part.Type == "tool_result" {
			b.tool = true
		}
	}
	return nil
}

func (p *Parser) claudePrompt(line []byte) bool {
	var l struct {
		Type    string       `json:"type"`
		ID      string       `json:"uuid"`
		Session string       `json:"sessionId"`
		Prompt  string       `json:"promptId"`
		At      string       `json:"timestamp"`
		Meta    bool         `json:"isMeta"`
		Compact bool         `json:"isCompactSummary"`
		Result  fieldPresent `json:"toolUseResult"`
		Message struct {
			Content promptBlocks `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &l) != nil || l.Type != "user" {
		return false
	}
	if l.Meta || l.Compact || l.Message.Content.tool || bool(l.Result) {
		return true
	}
	p.claudeSession(l.Session)
	p.Cursor.Turn = ""
	switch {
	case l.Prompt != "":
		p.Cursor.Turn = Digest(p.Salt, p.Cursor.Session, "prompt", l.Prompt)
	case l.ID != "":
		p.Cursor.Turn = Digest(p.Salt, p.Cursor.Session, "user", l.ID)
	default:
		return true
	}
	p.Boundary = &Boundary{Turn: p.Cursor.Turn, Start: timestamp(l.At)}
	return true
}
