package usage

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

// A completed assistant message has its own clock. A turn may contain
// several such messages interleaved with reasoning and tool execution.
// Its native content token count is already included in the usage ledger.
type MessageTiming struct {
	ID, Turn           string
	At, Millis, Tokens int64
	Model              string
	Project            Project
}

// Some clients record completed reasoning/answer items but omit the
// per-message content count. Only a matching response can supply tokens.
type ItemWindow struct {
	Turn              string
	Start, End        int64
	Reasoning, Answer bool
}

func (p *Parser) finishItems(e *Event, confirmed bool) {
	w := p.Cursor.Item
	p.Cursor.Item = nil
	if w == nil || !confirmed || w.Turn != e.Turn || !w.Answer || e.Partial ||
		(e.Reason > 0 && !w.Reasoning) || e.At < w.End || e.At-w.End > 1000 ||
		!ValidStream(e.Output, w.End-w.Start) {
		return
	}
	p.Timing = &Timing{EventID: e.ID, Millis: w.End - w.Start, Clock: ItemClock}
	// A later task_complete may include work outside this response.
	p.Cursor.Window = nil
}

func (p *Parser) messageTiming(line []byte) bool {
	var l struct {
		Type      string `json:"type"`
		Timestamp string `json:"timestamp"`
		Payload   struct {
			Type   string `json:"type"`
			TurnID string `json:"turn_id"`
			Item   struct {
				Type string `json:"type"`
				ID   string `json:"id"`
			} `json:"item"`
			Start  int64 `json:"started_at_ms"`
			End    int64 `json:"completed_at_ms"`
			Tokens int64 `json:"content_token_count"`
		} `json:"payload"`
	}
	if json.Unmarshal(line, &l) != nil || l.Type != "event_msg" || l.Payload.Type != "item_completed" {
		return false
	}
	v := l.Payload
	if v.Item.Type != "AgentMessage" && v.Item.Type != "Reasoning" {
		// Command executions and other non-output items make a whole
		// turn unsuitable even when no function_call record was logged.
		p.Cursor.Window = nil
		p.Cursor.Item = nil
		return true
	}
	if v.Start <= 0 || v.End <= v.Start {
		p.Cursor.Item = nil
		return true
	}
	at := timestamp(l.Timestamp)
	elapsed := v.End - v.Start
	if at == 0 || v.End > at+1000 || v.End < at-60000 || elapsed > 24*60*60*1000 {
		p.Cursor.Item = nil
		return true
	}
	if v.Item.Type == "Reasoning" || v.Tokens == 0 {
		turn := Digest(p.Salt, p.Cursor.Session, v.TurnID)
		w := p.Cursor.Item
		if v.TurnID == "" || turn != p.Cursor.Turn || v.End < at-1000 ||
			p.Cursor.Window != nil && v.Start < p.Cursor.Window.Start ||
			w != nil && (w.Turn != turn || v.Start < w.End || v.Start-w.End > 1000) {
			p.Cursor.Item = nil
			return true
		}
		if w == nil {
			w = &ItemWindow{Turn: turn, Start: v.Start}
			p.Cursor.Item = w
		}
		w.End = v.End
		w.Reasoning = w.Reasoning || v.Item.Type == "Reasoning"
		w.Answer = w.Answer || v.Item.Type == "AgentMessage"
		return true
	}
	p.Cursor.Item = nil
	if v.Tokens < 0 || v.Tokens >= 1<<50 || elapsed < 100 {
		return true
	}
	id := Digest(p.Salt, "codex-message", v.Item.ID)
	if v.Item.ID == "" {
		id = Digest(p.Salt, "codex-interval", strconv.FormatInt(v.Start, 10), strconv.FormatInt(v.End, 10))
	}
	m := &MessageTiming{ID: id, At: v.End, Millis: elapsed, Tokens: v.Tokens}
	m.Turn = p.group()
	if v.TurnID != "" {
		m.Turn = Digest(p.Salt, p.Cursor.Session, v.TurnID)
	}
	if m.Turn == "" || p.Cursor.Turn == "" || p.Cursor.Turn == p.Cursor.Session || m.Turn == p.Cursor.Turn {
		m.Model, m.Project = p.Cursor.Model, p.Cursor.Project
		// Never also assign the duration of the whole turn to the response.
		p.Cursor.Window = nil
	}
	p.Message = m
	return true
}

// An unfamiliar optional total can disqualify the time estimate, but
// must not discard a valid per-response token count.
type turnTotals struct{ tokens }

func (t *turnTotals) UnmarshalJSON(raw []byte) error {
	if err := json.Unmarshal(raw, &t.tokens); err != nil {
		t.tokens = tokens{}
	}
	return nil
}

func (t turnTotals) matches(count Counts) bool {
	total, ok := t.counts(Codex)
	return ok && total.Input == count.Input && total.Output == count.Output
}

// Without a message clock, narrow the turn-based estimate to one
// observed response with no intervening tools. Keep only
// hashed keys, counts and millisecond timestamps in the incremental cursor.
type TurnWindow struct {
	Turn               string
	Start              int64
	Modern, Legacy     string
	ModernAt, LegacyAt int64
	Input, Output      int64
}

type Timing struct {
	EventID string
	Millis  int64
	Clock   ClockKind
	FirstMS int64
}

// Avoid interpreting flushes, tiny bursts and stale links as decode clocks.
func ValidStream(tokens, millis int64) bool {
	return tokens > 1 && tokens < 1<<50 && millis >= 100 && millis <= 3600000 &&
		tokens*1000 <= 1500*millis
}

func (p *Parser) observe(e *Event) {
	w := p.Cursor.Window
	if w == nil || e == nil {
		return
	}
	if w.Turn != e.Turn || e.At < w.Start || e.Partial {
		p.Cursor.Window = nil
		return
	}
	// A legacy delta alongside a modern record must describe the very
	// same response. A larger delta could include a missing model call.
	if (w.Modern != "" || w.Legacy != "") && (w.Input != e.Input || w.Output != e.Output) {
		p.Cursor.Window = nil
		return
	}
	w.Input, w.Output = e.Input, e.Output
	id, at := &w.Modern, &w.ModernAt
	if e.Legacy {
		id, at = &w.Legacy, &w.LegacyAt
	}
	if *id != "" && *id != e.ID {
		p.Cursor.Window = nil
		return
	}
	*id, *at = e.ID, e.At
}

// Only the structural discriminator is needed to rule out a tool call. No
// arguments, text or command output are interpreted as measurements.
func (p *Parser) rejectToolActivity(line []byte) {
	if p.Cursor.Window == nil && p.Cursor.Item == nil {
		return
	}
	if !bytes.Contains(line, []byte("call")) && !bytes.Contains(line, []byte("exec_command")) &&
		!bytes.Contains(line, []byte("tool_")) && !bytes.Contains(line, []byte("compacted")) &&
		!bytes.Contains(line, []byte("aborted")) && !bytes.Contains(line, []byte("error")) {
		return
	}
	var kind struct {
		Type    string `json:"type"`
		Payload struct {
			Type string `json:"type"`
		} `json:"payload"`
	}
	if json.Unmarshal(line, &kind) != nil {
		p.Cursor.Window = nil
		p.Cursor.Item = nil
		return
	}
	t := kind.Payload.Type
	if kind.Type == "compacted" || (kind.Type == "event_msg" || kind.Type == "response_item") &&
		(strings.Contains(t, "call") || strings.Contains(t, "tool_") || strings.HasPrefix(t, "exec_command") || strings.HasSuffix(t, "aborted") || strings.HasSuffix(t, "error")) {
		p.Cursor.Window = nil
		p.Cursor.Item = nil
	}
}

func (p *Parser) finishTurn(l codexLine) {
	w := p.Cursor.Window
	p.Cursor.Window = nil
	v := l.Payload
	if w == nil || v.TurnID == "" || w.Turn != p.Cursor.Turn || v.Error != nil ||
		v.Duration == nil || v.First == nil || *v.First < 0 || *v.Duration <= *v.First || *v.Duration > 24*60*60*1000 {
		return
	}
	end := timestamp(l.Timestamp)
	id, at := w.Modern, w.ModernAt
	if id == "" {
		id, at = w.Legacy, w.LegacyAt
	}
	if id == "" || w.Output < 2 || at <= w.Start+*v.First || end < at {
		return
	}
	duration := *v.Duration - *v.First
	// Flush delays, retries or post-response work can dwarf a short
	// generation. Require both independent time intervals to agree.
	tolerance := min(int64(1000), duration/10)
	errorMS := end - w.Start - *v.Duration
	if duration < 100 || end-at > tolerance || errorMS < -tolerance || errorMS > tolerance {
		return
	}
	p.Timing = &Timing{EventID: id, Millis: duration}
}
