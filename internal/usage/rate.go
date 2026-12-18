package usage

import "time"

// Calendar minutes are used ONLY by trend and ranking views. Do not slide
// historical points by a few seconds with each background refresh. The
// right edge is still accumulating and never projected to a full minute.
const RatePoints = 15
const RateHistory = RatePoints * time.Minute

// ClockKind describes what the elapsed time actually measures. Zero is the
// original Codex single-response clock, including in pre-upgrade indexes.
type ClockKind uint8

const (
	TurnClock     ClockKind = iota // first token to last token on a single-call turn
	ItemClock                      // timed output items correlated with one Codex response
	ThinkingClock                  // Claude's first thinking block to last block
	StreamClock                    // Antigravity native first token to last token
	RequestClock                   // request to completion, including the initial wait
)

type Sample struct {
	Record
	GenerationMS  int64
	MessageTokens int64 // positive for a speed-only item, never consumption
	Clock         ClockKind
	FirstMS       int64 // wait until the first output, when independently observed
}

type clockSum struct {
	tokens, ms int64
	count      int
}

func (c *clockSum) add(tokens, ms int64) {
	c.tokens += tokens
	c.ms += ms
	c.count++
}

func (c *clockSum) merge(other clockSum) {
	c.tokens += other.tokens
	c.ms += other.ms
	c.count += other.count
}

func (c clockSum) speed() (float64, bool) {
	if c.ms <= 0 || c.tokens <= 0 {
		return 0, false
	}
	return float64(c.tokens) * 1000 / float64(c.ms), true
}

type Rate struct {
	Totals
	Responses, Timed          int
	FromMessages              bool
	Partial                   bool
	generation, turn, request clockSum
	firstTotalMS              int64
	FirstSamples              int
}

// Generation never folds in time spent waiting for the first token.
func (r Rate) Generation() (float64, bool) {
	r.generation.merge(r.turn)
	return r.generation.speed()
}

// Speed prefers measured generation intervals. Callers display the fallback
// as response throughput and must label that it includes the initial wait.
func (r Rate) Speed() (float64, bool) {
	if r.Timed > 0 {
		return r.Generation()
	}
	return r.request.speed()
}

func (r Rate) IncludesWait() bool  { return r.Timed == 0 && r.request.count > 0 }
func (r Rate) RequestSamples() int { return r.request.count }
func (r Rate) HasSpeed() bool      { return r.Timed > 0 || r.request.count > 0 }

func (r Rate) FirstTokenMS() (float64, bool) {
	if r.FirstSamples == 0 {
		return 0, false
	}
	return float64(r.firstTotalMS) / float64(r.FirstSamples), true
}

func (r *Rate) addFirst(ms int64) {
	r.firstTotalMS += ms
	r.FirstSamples++
}

func (r *Rate) add(v Sample) {
	if v.MessageTokens > 0 {
		if v.GenerationMS > 0 {
			if !r.FromMessages {
				r.FromMessages = true
				// A Codex message replaces only a whole-turn fallback.
				// Keep independent streams from other providers in this minute.
				r.Timed -= r.turn.count
				r.turn = clockSum{}
			}
			r.Timed++
			r.generation.add(v.MessageTokens, v.GenerationMS)
		}
		return
	}
	r.Totals = r.Totals.Plus(v.Record.Totals())
	r.Partial = r.Partial || v.Partial
	r.Responses++
	if IsSystemReview(v.Tool, v.Model) || v.Partial || v.GenerationMS <= 0 || v.Output < 2 {
		return
	}
	switch v.Clock {
	case RequestClock:
		r.request.add(v.Output, v.GenerationMS)
		return
	case TurnClock:
		if r.FromMessages {
			return
		}
		r.turn.add(v.Output-1, v.GenerationMS)
	case StreamClock, ThinkingClock:
		// The native stream starts after token one. A block timer starts
		// before its content, and includes the entire thinking block.
		tokens := v.Output
		if v.Clock == StreamClock {
			tokens--
		}
		r.generation.add(tokens, v.GenerationMS)
		if v.FirstMS >= 0 {
			r.addFirst(v.FirstMS)
		}
	case ItemClock:
		r.generation.add(v.Output, v.GenerationMS)
	default:
		return
	}
	r.Timed++
}

type Rates struct {
	Minute    time.Time // start of the rightmost point, in the display time zone
	Points    [RatePoints]Rate
	ByTool    map[Tool]Rate
	ByModel   map[string]Rate
	ByProject map[Project]Rate
}

func (r Rates) Current() Rate { return r.Points[RatePoints-1] }

func addSample[K comparable](groups map[K]Rate, key K, v Sample) {
	part := groups[key]
	part.add(v)
	groups[key] = part
}

func TrendStart(now time.Time) time.Time {
	return now.Truncate(time.Minute).Add(-(RatePoints - 1) * time.Minute)
}

func (f Filter) Rates(data []Sample, now time.Time) Rates {
	r := Rates{Minute: now.Truncate(time.Minute), ByTool: map[Tool]Rate{}, ByModel: map[string]Rate{}, ByProject: map[Project]Rate{}}
	start := TrendStart(now).UnixMilli()
	for _, v := range data {
		if v.At < start || v.At > now.UnixMilli() || v.MessageTokens > 0 && IsSystemReview(v.Tool, v.Model) ||
			f.Tool != "" && f.Tool != v.Tool || f.Model != "" && f.Model != v.Model || f.Project != "" && f.Project != v.Project.ID {
			continue
		}
		i := int((v.At - start) / time.Minute.Milliseconds())
		r.Points[i].add(v)
		if i == RatePoints-1 {
			addSample(r.ByTool, v.Tool, v)
			addSample(r.ByModel, v.Model, v)
			addSample(r.ByProject, v.Project, v)
		}
	}
	return r
}

// NextRateChange wakes the trend once at the next minute boundary. A
// record dated slightly in the future becomes eligible at its timestamp.
func NextRateChange(data []Sample, now time.Time) time.Time {
	var next time.Time
	from := TrendStart(now).UnixMilli()
	for _, v := range data {
		if v.At < from || v.MessageTokens > 0 && IsSystemReview(v.Tool, v.Model) {
			continue
		}
		at := now.Truncate(time.Minute).Add(time.Minute)
		if v.At > now.UnixMilli() {
			at = time.UnixMilli(v.At)
		}
		if next.IsZero() || at.Before(next) {
			next = at
		}
	}
	return next
}
