package usage

import (
	"encoding/json"
	"strconv"
)

// The clock cache survives partial appends. Only salted keys, timestamps and
// block ordinals are retained. An evicted link simply costs a timing sample.
type ClaudeClock struct {
	Starts  []requestStart
	Replies []replyStart
}

type requestStart struct {
	Key string
	At  int64
}

type replyStart struct {
	ID, Turn                string
	Sent, First, End, Index int64
}

func (p *Parser) claudeTime(kind, id string) int64 {
	c := p.Cursor.Claude
	if c == nil || id == "" {
		return 0
	}
	key := Digest(p.Salt, kind, id)
	for i := len(c.Starts) - 1; i >= 0; i-- {
		if c.Starts[i].Key == key {
			return c.Starts[i].At
		}
	}
	return 0
}

func (p *Parser) rememberStart(kind, id string, at int64) {
	if id == "" || at <= 0 {
		return
	}
	if p.Cursor.Claude == nil {
		p.Cursor.Claude = new(ClaudeClock)
	}
	c := p.Cursor.Claude
	const limit = 32
	if len(c.Starts) >= limit {
		c.Starts = c.Starts[len(c.Starts)-limit+1:]
	}
	c.Starts = append(c.Starts, requestStart{Digest(p.Salt, kind, id), at})
}

// Malformed optional timing fields must not invalidate a usage record.
type clockNumber int64

func (v *clockNumber) UnmarshalJSON(b []byte) error {
	n, err := strconv.ParseInt(string(b), 10, 64)
	if err != nil || n < 0 {
		n = -1
	}
	*v = clockNumber(n)
	return nil
}

type clockText string

func (s *clockText) UnmarshalJSON(b []byte) error {
	var v string
	if json.Unmarshal(b, &v) == nil && len(v) <= 512 {
		*s = clockText(v)
	}
	return nil
}

type firstBlock bool

func (v *firstBlock) UnmarshalJSON(raw []byte) error {
	var blocks promptBlocks
	*v = firstBlock(blocks.UnmarshalJSON(raw) == nil && blocks.thinkingFirst)
	return nil
}

// An unfamiliar error shape disqualifies only the timer. In particular,
// a provider's error object cannot make otherwise valid usage disappear.
type clockFailure bool

func (v *clockFailure) UnmarshalJSON(raw []byte) error {
	*v = string(raw) != "null" && string(raw) != "false"
	return nil
}

type claudeBlock struct {
	Parent   clockText    `json:"parentUuid"`
	Ref      clockText    `json:"requestRef"`
	Index    clockNumber  `json:"apiBlockIndex"`
	Thinking clockNumber  `json:"thinkingDurationMs"`
	Failed   clockFailure `json:"error"`
	APIError clockFailure `json:"isApiErrorMessage"`
}

// A Claude reply can be flushed as several blocks, each carrying the same
// usage. Its clock follows that same event ID, even across scan boundaries.
func (p *Parser) claudeTiming(e *Event, b claudeBlock, thinking firstBlock, stop string) {
	c := p.Cursor.Claude
	if c == nil || b.Index < 0 || bool(b.APIError || b.Failed) {
		return
	}
	var reply *replyStart
	for i := range c.Replies {
		if c.Replies[i].ID == e.ID {
			reply = &c.Replies[i]
			break
		}
	}
	if reply == nil {
		if b.Index != 0 {
			return // a later block alone has no trustworthy start
		}
		sent := max(p.claudeTime("send", string(b.Ref)), p.claudeTime("node", string(b.Parent)))
		if sent <= 0 || sent > e.At {
			return
		}
		start := replyStart{ID: e.ID, Turn: e.Turn, Sent: sent}
		if thinking && b.Thinking > 0 && int64(b.Thinking) <= e.At-sent {
			start.First = e.At - int64(b.Thinking)
		}
		const limit = 8
		if len(c.Replies) >= limit {
			c.Replies = c.Replies[len(c.Replies)-limit+1:]
		}
		c.Replies = append(c.Replies, start)
		reply = &c.Replies[len(c.Replies)-1]
	}
	if reply.Turn != e.Turn || e.At < reply.End || int64(b.Index) < reply.Index {
		return
	}
	reply.End, reply.Index = e.At, int64(b.Index)
	if e.Partial || e.Output < 2 {
		return
	}
	switch stop {
	case "end_turn", "stop_sequence", "max_tokens", "tool_use", "pause_turn":
	default:
		return
	}
	span := e.At - reply.Sent
	if span <= 0 || span > 3600000 {
		return
	}
	if reply.First > 0 {
		ms := e.At - reply.First
		if ValidStream(e.Output, ms) {
			p.Timing = &Timing{EventID: e.ID, Millis: ms, Clock: ThinkingClock, FirstMS: reply.First - reply.Sent}
		}
		return
	}
	// For text-first or old logs we only know end-to-end latency. Short
	// requests are dominated by queuing, so exclude them from this estimate.
	if span >= 1000 && e.Output >= 200 && e.Output*1000 <= 10000*span {
		p.Timing = &Timing{EventID: e.ID, Millis: span, Clock: RequestClock}
	}
}
