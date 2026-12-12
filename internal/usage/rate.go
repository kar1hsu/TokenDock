package usage

import "time"

// We have log timestamps, not the client's token stream. Consumption counts
// observed inputs (including cached tokens) plus outputs in (now-60s, now].
// Message clocks and the older single-response approximation are separate
// measurements. Prefer native message clocks whenever a bucket has them.
const RatePoints = 15
const RateHistory = RatePoints * time.Minute

type Sample struct {
	Record
	GenerationMS  int64
	MessageTokens int64 // positive for a speed-only item, never consumption
}

type Rate struct {
	Counts
	Responses, Timed int
	FromMessages     bool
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
	r.Counts = r.Counts.Plus(v.Counts)
	r.Responses++
	if !r.FromMessages && !v.Partial && v.GenerationMS > 0 && v.Output > 1 {
		r.Timed++
		r.ms += v.GenerationMS
		r.generated += v.Output - 1
	}
}

type Rates struct {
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

func (f Filter) Rates(data []Sample, now time.Time) Rates {
	r := Rates{ByTool: map[Tool]Rate{}, ByModel: map[string]Rate{}, ByProject: map[Project]Rate{}}
	for _, v := range data {
		age := now.UnixMilli() - v.At
		if age < 0 || age >= RateHistory.Milliseconds() ||
			f.Tool != "" && f.Tool != v.Tool || f.Model != "" && f.Model != v.Model || f.Project != "" && f.Project != v.Project.ID {
			continue
		}
		i := RatePoints - 1 - int(age/time.Minute.Milliseconds())
		r.Points[i].add(v)
		if i == RatePoints-1 {
			addSample(r.ByTool, v.Tool, v)
			addSample(r.ByModel, v.Model, v)
			addSample(r.ByProject, v.Project, v)
		}
	}
	return r
}

// NextRateChange returns the first time a sample will enter or leave a
// displayed minute. An idle app with no live data needs no rate timer.
func NextRateChange(data []Sample, now time.Time) time.Time {
	var next time.Time
	const minuteMS = int64(time.Minute / time.Millisecond)
	for _, v := range data {
		age := now.UnixMilli() - v.At
		if age >= RateHistory.Milliseconds() {
			continue
		}
		at := v.At
		if age >= 0 {
			at += (age/minuteMS + 1) * minuteMS
		}
		if next.IsZero() || at < next.UnixMilli() {
			next = time.UnixMilli(at)
		}
	}
	return next
}
