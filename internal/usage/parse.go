package usage

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
	"time"
)

// Errors returned to callers contain no bytes from the original input.
var (
	ErrIncomplete   = errors.New("incomplete or unsupported usage record")
	ErrForkBaseline = errors.New("inherited Codex counter baseline")
	ErrCounterReset = errors.New("Codex counter decreased")
)

type tokens struct {
	Input      *int64 `json:"input_tokens"`
	Output     *int64 `json:"output_tokens"`
	Cached     *int64 `json:"cached_input_tokens"`
	Read       *int64 `json:"cache_read_input_tokens"`
	Write      *int64 `json:"cache_creation_input_tokens"`
	CacheWrite *int64 `json:"cache_write_input_tokens"`
	CacheRead  *int64 `json:"cache_read_tokens"`
	Reason     *int64 `json:"reasoning_output_tokens"`
	Thinking   *int64 `json:"thinking_tokens"`
	Total      *int64 `json:"total_tokens"`
}

func valid(c Counts) bool {
	return c.Input >= 0 && c.Output >= 0 && c.Input < 1<<50 && c.Output < 1<<50 &&
		c.Read >= 0 && c.Write >= 0 && c.Read <= c.Input && c.Write <= c.Input-c.Read &&
		c.Reason >= 0 && c.Reason <= c.Output
}

func (t tokens) counts(tool Tool) (Counts, bool) {
	if t.Input == nil || t.Output == nil || *t.Input < 0 || *t.Output < 0 || *t.Input >= 1<<50 {
		return Counts{}, false
	}
	c := Counts{Input: *t.Input, Output: *t.Output}
	optional := func(v *int64, field Missing) int64 {
		if v == nil {
			c.Missing |= field
			return 0
		}
		return *v
	}
	switch tool {
	case Codex:
		c.Read = optional(t.Cached, NoRead)
		c.Write = optional(t.CacheWrite, NoWrite)
		c.Reason = optional(t.Reason, NoReason)
	case Claude:
		c.Read = optional(t.Read, NoRead)
		c.Write = optional(t.Write, NoWrite)
		c.Missing |= NoReason
		if c.Read < 0 || c.Write < 0 || c.Read >= 1<<50 || c.Write >= 1<<50 {
			return Counts{}, false
		}
		c.Input += c.Read + c.Write
	case Gravity:
		c.Read = optional(t.CacheRead, NoRead)
		c.Missing |= NoWrite
		c.Reason = optional(t.Thinking, NoReason)
		// A recognized, flat transcript splits new and cached input. Some
		// clients explicitly report an inclusive total. Never add both.
		if t.Total == nil || *t.Total != c.Total() {
			c.Input += c.Read
		}
		if t.Total != nil && *t.Total != c.Total() {
			return Counts{}, false
		}
	}
	return c, valid(c)
}

func timestamp(s string) int64 {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil || t.Year() < 2000 || t.Year() > 2200 {
		return 0
	}
	return t.UnixMilli()
}

func (p *Parser) Parse(line []byte) (*Event, error) {
	p.Origin = nil
	p.Timing = nil
	p.Message = nil
	p.Boundary = nil
	p.Step = nil
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return nil, nil
	}
	switch p.Tool {
	case Codex:
		if bytes.Contains(line, []byte("item_completed")) && p.messageTiming(line) {
			return nil, nil
		}
		p.rejectToolActivity(line)
		event, err := p.codex(line)
		if err != nil {
			p.Cursor.Window = nil
			p.Cursor.Item = nil
		}
		p.observe(event)
		return event, err
	case Claude:
		return p.claude(line)
	case Gravity:
		return p.gravity(line)
	}
	return nil, ErrIncomplete
}

type codexLine struct {
	Type      string `json:"type"`
	Timestamp string `json:"timestamp"`
	Payload   struct {
		ID       string          `json:"id"`
		Type     string          `json:"type"`
		CWD      string          `json:"cwd"`
		Model    string          `json:"model"`
		Tier     json.RawMessage `json:"service_tier"`
		Settings *struct {
			Tier  json.RawMessage `json:"service_tier"`
			Model string          `json:"model"`
		} `json:"thread_settings"`
		Fork       string      `json:"forked_from_id"`
		ResponseID string      `json:"response_id"`
		TurnID     string      `json:"turn_id"`
		RootTurnID string      `json:"root_turn_id"`
		Duration   *int64      `json:"duration_ms"`
		First      *int64      `json:"time_to_first_token_ms"`
		Error      *struct{}   `json:"error"`
		Usage      tokens      `json:"usage"`
		TurnUsage  *turnTotals `json:"turn_token_usage"`
		Info       *struct {
			Total tokens `json:"total_token_usage"`
			Last  tokens `json:"last_token_usage"`
		} `json:"info"`
	} `json:"payload"`
}

func fastTier(raw json.RawMessage) bool {
	return bytes.Equal(raw, []byte(`"fast"`)) || bytes.Equal(raw, []byte(`"priority"`))
}

func (p *Parser) codex(line []byte) (*Event, error) {
	// The prefilter skips large messages. Only typed, top-level fields below
	// can yield records, even if a user pasted a transcript inside a prompt.
	if !bytes.Contains(line, []byte("token_count")) && !bytes.Contains(line, []byte("token_usage_record")) &&
		!bytes.Contains(line, []byte("session_meta")) && !bytes.Contains(line, []byte("turn_context")) &&
		!bytes.Contains(line, []byte("thread_settings_applied")) &&
		!bytes.Contains(line, []byte("task_started")) && !bytes.Contains(line, []byte("turn_started")) &&
		!bytes.Contains(line, []byte("task_complete")) && !bytes.Contains(line, []byte("turn_complete")) {
		return nil, nil
	}
	var l codexLine
	if json.Unmarshal(line, &l) != nil {
		return nil, ErrIncomplete
	}
	v := l.Payload
	c := &p.Cursor
	switch l.Type {
	case "session_meta":
		// An appended session header starts a fresh accounting context.
		*c = Cursor{Session: c.Session}
		if v.ID != "" {
			c.Session = Digest(p.Salt, "codex", v.ID)
		}
		c.RootSession = p.codexRoot(line)
		c.Project = p.project(v.CWD)
		if c.RootSession == "" {
			p.setOrigin(v.CWD, false)
		}
		c.Fork = v.Fork != ""
		c.Start = !c.Fork
		return nil, nil
	case "turn_context":
		// A partial context can omit the tier. Explicit null clears it.
		if v.Tier != nil {
			c.Fast = fastTier(v.Tier)
		}
		if v.CWD != "" {
			c.Project = p.project(v.CWD)
		}
		if v.Model != "" {
			c.Model = modelName(v.Model)
		}
	case "event_msg":
		switch v.Type {
		case "thread_settings_applied":
			if v.Settings != nil {
				// A full settings snapshot omits the tier after switching back.
				c.Fast = fastTier(v.Settings.Tier)
				if v.Settings.Model != "" {
					c.Model = modelName(v.Settings.Model)
				}
			}
			return nil, nil
		case "task_started", "turn_started", "task_complete", "turn_complete", "token_count":
		default:
			return nil, nil
		}
	case "token_usage_record":
	default:
		return nil, nil
	}
	if v.TurnID != "" {
		c.Turn = Digest(p.Salt, c.Session, v.TurnID)
		if c.Window != nil && c.Window.Turn != c.Turn {
			c.Window = nil
		}
		if c.Item != nil && c.Item.Turn != c.Turn {
			c.Item = nil
		}
	}
	if c.Turn == "" {
		c.Turn = c.Session
	}
	boundary := Boundary{Turn: c.Turn, RootSession: c.RootSession}
	if c.RootSession != "" && v.TurnID != "" && v.RootTurnID != "" {
		// A context or usage record can supply the link after the clock
		// or message has arrived. Never reuse it on the next child turn.
		boundary.RootTurn = Digest(p.Salt, c.RootSession, v.RootTurnID)
		p.Boundary = &boundary
	}
	if l.Type == "event_msg" && (v.Type == "task_started" || v.Type == "turn_started") {
		// Never carry an earlier turn across a new task lacking an ID.
		if v.TurnID == "" {
			c.Turn = c.Session
		}
		c.Window = nil
		c.Item = nil
		if start := timestamp(l.Timestamp); start > 0 && v.TurnID != "" {
			boundary.Start = start
			p.Boundary = &boundary
			c.Window = &TurnWindow{Turn: c.Turn, Start: start}
		}
		return nil, nil
	}
	if l.Type == "event_msg" && (v.Type == "task_complete" || v.Type == "turn_complete") {
		c.Item = nil
		if v.TurnID != "" && v.Error == nil {
			if end := timestamp(l.Timestamp); end > 0 {
				boundary.End = end
				p.Boundary = &boundary
				if v.Duration != nil && *v.Duration > 0 && *v.Duration <= end {
					p.Boundary.Duration = *v.Duration
					if v.First != nil && *v.First > 0 && *v.First < *v.Duration && *v.First <= 3600000 {
						p.Boundary.FirstMS = *v.First
					}
				}
			}
		}
		p.finishTurn(l)
		return nil, nil
	}
	if l.Type == "turn_context" {
		return nil, nil
	}
	at := timestamp(l.Timestamp)
	if l.Type == "token_usage_record" {
		count, ok := v.Usage.counts(Codex)
		if !ok || at == 0 || v.ResponseID == "" {
			return nil, ErrIncomplete
		}
		if c.Window != nil {
			if v.TurnID == "" {
				c.Window = nil
			}
			if v.TurnUsage != nil && !v.TurnUsage.matches(count) {
				c.Window = nil
			}
		}
		e := p.event(at, Digest(p.Salt, "response", v.ResponseID), count)
		if v.Tier != nil {
			e.Fast = fastTier(v.Tier)
		}
		p.finishItems(e, v.TurnID != "")
		if v.Model != "" {
			e.Model = modelName(v.Model)
		}
		return e, nil
	}
	if v.Info == nil {
		return nil, nil
	} // rate-limit update only
	total, ok := v.Info.Total.counts(Codex)
	if !ok {
		return nil, ErrIncomplete
	}
	delta := total
	prev := c.Previous
	c.Previous = &total
	if at == 0 {
		return nil, ErrIncomplete
	}
	if prev != nil {
		delta = total.minus(*prev)
		if delta.Input < 0 || delta.Output < 0 {
			return nil, ErrCounterReset
		}
	} else if c.Fork {
		return nil, ErrForkBaseline
	} else if !c.Start {
		// Never assign an inherited balance to a new turn or date.
		if last, known := v.Info.Last.counts(Codex); !known || last.Input != total.Input || last.Output != total.Output {
			return nil, ErrIncomplete
		}
	}
	if !valid(delta) {
		return nil, ErrIncomplete
	}
	if delta.Total() == 0 {
		return nil, nil
	}
	if c.Window != nil && c.Window.Modern == "" {
		last, known := v.Info.Last.counts(Codex)
		if !known || delta.Input != last.Input || delta.Output != last.Output {
			c.Window = nil
		}
	}
	key := Digest(p.Salt, "legacy", c.Session, strconv.FormatInt(at, 10), strconv.FormatInt(total.Input, 10), strconv.FormatInt(total.Output, 10))
	e := p.event(at, key, delta)
	e.Legacy = true
	last, known := v.Info.Last.counts(Codex)
	p.finishItems(e, known && last.Input == delta.Input && last.Output == delta.Output)
	return e, nil
}

func (p *Parser) claude(line []byte) (*Event, error) {
	if bytes.Contains(line, []byte("relocatedCwd")) {
		var move struct {
			Type    string `json:"type"`
			Session string `json:"sessionId"`
			CWD     string `json:"relocatedCwd"`
		}
		if json.Unmarshal(line, &move) == nil && move.Type == "relocated" {
			p.claudeSession(move.Session)
			p.setOrigin(move.CWD, true)
			return nil, nil
		}
	}
	if (bytes.Contains(line, []byte(`"user"`)) || bytes.Contains(line, []byte(`"api-request"`)) ||
		bytes.Contains(line, []byte(`"attachment"`)) || bytes.Contains(line, []byte(`"system"`))) && p.claudeStart(line) {
		return nil, nil
	}
	if !bytes.Contains(line, []byte("assistant")) || !bytes.Contains(line, []byte("usage")) {
		return nil, nil
	}
	var l struct {
		claudeBlock
		Type      string `json:"type"`
		CWD       string `json:"cwd"`
		Timestamp string `json:"timestamp"`
		Request   string `json:"requestId"`
		Session   string `json:"sessionId"`
		Prompt    string `json:"promptId"`
		Message   struct {
			ID      string     `json:"id"`
			Model   string     `json:"model"`
			Stop    string     `json:"stop_reason"`
			Content firstBlock `json:"content"`
			Usage   tokens     `json:"usage"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &l) != nil {
		return nil, ErrIncomplete
	}
	m := l.Message
	if l.Type != "assistant" || m.Model == "<synthetic>" {
		return nil, nil
	}
	id := m.ID
	if id == "" && l.Request != "" {
		id = "req/" + l.Request
	}
	at := timestamp(l.Timestamp)
	if at == 0 || id == "" || m.Usage.Input == nil {
		return nil, ErrIncomplete
	}
	partial := m.Usage.Output == nil
	if partial {
		m.Usage.Output = new(int64)
	}
	count, ok := m.Usage.counts(Claude)
	if !ok {
		return nil, ErrIncomplete
	}
	p.claudeSession(l.Session)
	if l.Prompt != "" {
		p.Cursor.Turn = Digest(p.Salt, p.Cursor.Session, "prompt", l.Prompt)
	}
	if l.CWD != "" {
		p.Cursor.Project = p.project(l.CWD)
		p.setOrigin(l.CWD, false)
	}
	e := p.event(at, Digest(p.Salt, "message", id), count)
	e.Model = modelName(m.Model)
	e.Partial = partial
	if !partial {
		e.Rank = 1
	}
	if m.Stop != "" && !partial {
		e.Rank = 2
		if (m.Stop == "end_turn" || m.Stop == "stop_sequence" || m.Stop == "max_tokens") && p.Cursor.Turn != "" {
			p.Boundary = &Boundary{Turn: e.Turn, End: at}
		}
	}
	if m.ID != "" {
		p.claudeTiming(e, l.claudeBlock, m.Content, m.Stop)
	}
	return e, nil
}

func (p *Parser) gravity(line []byte) (*Event, error) {
	if !bytes.Contains(line, []byte("PLANNER_RESPONSE")) && !bytes.Contains(line, []byte("CHECKPOINT")) && !bytes.Contains(line, []byte("USER_INPUT")) {
		return nil, nil
	}
	var l struct {
		tokens
		Type      string `json:"type"`
		Status    string `json:"status"`
		Source    string `json:"source"`
		Step      *int64 `json:"step_index"`
		At        string `json:"created_at"`
		Timestamp string `json:"timestamp"`
		Model     string `json:"model"`
		CWD       string `json:"cwd"`
	}
	if json.Unmarshal(line, &l) != nil {
		return nil, ErrIncomplete
	}
	if l.At == "" {
		l.At = l.Timestamp
	}
	if l.Type == "USER_INPUT" {
		p.setOrigin(l.CWD, false)
		p.Cursor.Turn = ""
		if l.Step != nil && *l.Step >= 0 && p.Cursor.Session != "" {
			p.Cursor.Turn = Digest(p.Salt, p.Cursor.Session, "user_input", strconv.FormatInt(*l.Step, 10))
			p.Boundary = &Boundary{Turn: p.Cursor.Turn, Start: timestamp(l.At)}
		}
		return nil, nil
	}
	if l.Type != "PLANNER_RESPONSE" && l.Type != "CHECKPOINT" || l.Source != "" && l.Source != "MODEL" {
		return nil, nil
	}
	if l.Status != "DONE" {
		if l.Status == "" {
			return nil, ErrIncomplete
		}
		return nil, nil
	}
	// The short transcript often has no counters. The full transcript is
	// read independently; the source remains unavailable if neither does.
	if l.Input == nil && l.Output == nil {
		return nil, nil
	}
	at := timestamp(l.At)
	count, ok := l.tokens.counts(Gravity)
	if !ok || at == 0 || l.Step == nil || *l.Step < 0 || p.Cursor.Session == "" {
		return nil, ErrIncomplete
	}
	e := p.event(at, Digest(p.Salt, "step", p.Cursor.Session, strconv.FormatInt(*l.Step, 10)), count)
	if l.Type == "PLANNER_RESPONSE" && l.Source == "MODEL" && count.Output > 1 {
		p.Step = &PlannerStep{Index: *l.Step, Input: *l.Input}
	}
	p.setOrigin(l.CWD, false)
	e.Project = p.project(l.CWD)
	e.Model = modelName(l.Model)
	if l.Total != nil || l.CacheRead != nil {
		e.Rank = 1
	}
	return e, nil
}
