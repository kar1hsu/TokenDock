package usage

import "time"

// Calendar minutes are used ONLY by trend and ranking views. Do not slide
// historical points by a few seconds with each background refresh. The
// right edge is still accumulating and never projected to a full minute.
const RatePoints = 15
const RateHistory = RatePoints * time.Minute

type Sample struct {
	Record
	GenerationMS  int64
	MessageTokens int64 // positive for a speed-only item, never consumption
}

type Rate struct {
	Totals
	Responses, Timed int
	FromMessages     bool
	Partial          bool
	generated, ms    int64
}

// Generation is time weighted. A message spans its own start and completion.
// The fallback begins at the first token, leaving only N-1 tokens to count.
func (r Rate) Generation() (float64, bool) {
	if r.ms <= 0 || r.generated <= 0 {
		return 0, false
	}
	return float64(r.generated) * 1000 / float64(r.ms), true
}
func (r *Rate) add(v Sample) {
	if v.MessageTokens > 0 {
		if v.GenerationMS > 0 {
			if !r.FromMessages {
				r.FromMessages = true
				r.Timed, r.generated, r.ms = 0, 0, 0
			}
			r.Timed++
			r.generated += v.MessageTokens
			r.ms += v.GenerationMS
		}
		return
	}
	r.Totals = r.Totals.Plus(v.Record.Totals())
	r.Partial = r.Partial || v.Partial
	r.Responses++
	if !r.FromMessages && !v.Partial && v.GenerationMS > 0 && v.Output > 1 {
		r.Timed++
		r.ms += v.GenerationMS
		r.generated += v.Output - 1
	}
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
		if v.At < start || v.At > now.UnixMilli() ||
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
		if v.At < from {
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
