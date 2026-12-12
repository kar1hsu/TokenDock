package usage

import (
	"math"
	"strings"
	"time"
)

// PriceDate is the snapshot date of the offline standard text API rates.
// Sources, assumptions and limitations are documented in docs/pricing.md.
// No lookup ever needs a local path, provider credentials or a network call.
const PriceDate = "2026-12-12"

// Estimate stores nanodollars, so tiny requests add up before rounding for display.
// Only measured usage can contribute to cost. An unpriced request is not free.
type Estimate struct {
	Input, Read, Write, Output     int64
	Priced, Unpriced               int
	Partial, MissingRead, Overflow bool
}

func (e Estimate) NanoUSD() int64 { return e.Input + e.Read + e.Write + e.Output }

func (e Estimate) Plus(v Estimate) Estimate {
	if e.Overflow || v.Overflow || e.NanoUSD() > math.MaxInt64-v.NanoUSD() {
		return Estimate{Overflow: true}
	}
	return Estimate{
		Input: e.Input + v.Input, Read: e.Read + v.Read, Write: e.Write + v.Write, Output: e.Output + v.Output,
		Priced: e.Priced + v.Priced, Unpriced: e.Unpriced + v.Unpriced,
		Partial: e.Partial || v.Partial, MissingRead: e.MissingRead || v.MissingRead,
	}
}

// Totals keeps the token and estimated cost breakdowns together across filters.
// Price each response before combining time slots, projects, models or answers.
type Totals struct {
	Counts
	Cost Estimate
}

func (t Totals) Plus(v Totals) Totals {
	return Totals{Counts: t.Counts.Plus(v.Counts), Cost: t.Cost.Plus(v.Cost)}
}

type prices struct{ input, read, write, output int64 }

// usd accepts USD per million tokens and converts once to nanodollars per token.
func usd(input, read, write, output float64) prices {
	unit := func(n float64) int64 { return int64(math.Round(n * 1000)) }
	return prices{unit(input), unit(read), unit(write), unit(output)}
}

type tariff struct {
	standard, long prices
	threshold      int64
}

func fixed(p prices) tariff { return tariff{standard: p} }

func tiered(p prices, threshold int64) tariff {
	return tariff{p, prices{p.input * 2, p.read * 2, p.write * 2, p.output * 3 / 2}, threshold}
}

// Columns: uncached input, cache read, short cache write, output.
// When a model has no separate write price, the write is ordinary input.
var tariffs = func() map[string]tariff {
	m := make(map[string]tariff)
	add := func(t tariff, ids ...string) {
		for _, id := range ids {
			m[id] = t
		}
	}
	add(tiered(usd(8, .4, 10, 40), 272000), "gpt-6.3-astra", "gpt-6.2-astra")
	add(tiered(usd(10, 1, 12.5, 50), 272000), "gpt-6-astra")
	add(tiered(usd(2, .1, 2.5, 10), 272000), "gpt-6.2-sol", "gpt-6.1-sol")
	add(tiered(usd(2, .2, 2.5, 10), 272000), "gpt-6-sol")
	add(tiered(usd(1, .05, 1.25, 5), 272000), "gpt-6.1-terra")
	add(tiered(usd(.1, .01, .125, .5), 272000), "gpt-6-luna")
	add(tiered(usd(5, .5, 5, 30), 272000), "gpt-5.5")
	add(tiered(usd(2.5, .25, 2.5, 15), 272000), "gpt-5.4")
	add(fixed(usd(.75, .075, .75, 4.5)), "gpt-5.4-mini")
	add(fixed(usd(.2, .02, .2, 1.25)), "gpt-5.4-nano")
	add(fixed(usd(1.75, .175, 1.75, 14)), "gpt-5.3-codex", "gpt-5.2-codex", "gpt-5.2")
	add(fixed(usd(1.25, .125, 1.25, 10)), "gpt-5.1", "gpt-5.1-codex", "gpt-5.1-codex-max", "gpt-5", "gpt-5-codex")
	add(fixed(usd(.25, .025, .25, 2)), "gpt-5.1-codex-mini", "gpt-5-mini")
	add(fixed(usd(.05, .005, .05, .4)), "gpt-5-nano")

	add(fixed(usd(8, .2, 10, 40)), "claude-fable-5-2", "claude-mythos-5-2")
	add(fixed(usd(10, .25, 12.5, 50)), "claude-fable-5-1", "claude-mythos-5-1")
	add(fixed(usd(10, 1, 12.5, 50)), "claude-fable-5", "claude-mythos-5")
	add(fixed(usd(4, .2, 5, 20)), "claude-opus-5-5")
	add(fixed(usd(2, .1, 2.5, 10)), "claude-sonnet-5-5")
	add(tariff{usd(.1, .01, .125, .5), usd(.5, .05, .625, 2.5), 100000}, "claude-haiku-5-5")
	add(fixed(usd(5, .5, 6.25, 25)), "claude-opus-5", "claude-opus-4-8", "claude-opus-4-7", "claude-opus-4-6", "claude-opus-4-5")
	add(fixed(usd(15, 1.5, 18.75, 75)), "claude-opus-4-1", "claude-opus-4")
	add(fixed(usd(2, .2, 2.5, 10)), "claude-sonnet-5")
	add(fixed(usd(3, .3, 3.75, 15)), "claude-sonnet-4-6", "claude-sonnet-4-5", "claude-sonnet-4")
	add(fixed(usd(1, .1, 1.25, 5)), "claude-haiku-4-5")

	add(fixed(usd(4, .2, 4, 20)), "gemini-4-carbon", "gemini-4-argon")
	add(fixed(usd(3, .15, 3, 15)), "gemini-4-neon")
	add(fixed(usd(1.5, .075, 1.5, 7.5)), "gemini-4-hydrogen")
	add(fixed(usd(.75, .075, .75, 3.75)), "gemini-3.8-flash", "gemini-3.6-flash")
	add(fixed(usd(.3, .03, .3, 2.5)), "gemini-3.5-flash-lite", "gemini-2.5-flash")
	add(fixed(usd(.25, .025, .25, 1.5)), "gemini-3.1-flash-lite")
	add(tiered(usd(2, .2, 2, 12), 200000), "gemini-3.1-pro-preview", "gemini-3.1-pro", "gemini-3-pro-preview", "gemini-3-pro")
	add(tiered(usd(1.25, .125, 1.25, 10), 200000), "gemini-2.5-pro")
	return m
}()

// Only remove recognized provider decorations, dated snapshots and effort
// labels. In particular, never guess a price from a similar model or tool.
func tariffFor(model string) (tariff, bool) {
	id := strings.ToLower(strings.TrimSpace(model))
	if p, ok := tariffs[id]; ok {
		return p, true
	}
	for _, prefix := range []string{"openai/", "anthropic/", "google/", "models/"} {
		if strings.HasPrefix(id, prefix) {
			id = strings.TrimPrefix(id, prefix)
			break
		}
	}
	switch {
	case strings.HasPrefix(id, "claude-"):
		if n := len(id); n > 9 && id[n-9] == '-' && id[n-8:n-6] == "20" {
			if _, err := time.Parse("20060102", id[n-8:]); err == nil {
				id = id[:n-9]
			}
		}
		id = strings.ReplaceAll(strings.TrimSuffix(id, "-thinking"), ".", "-")
	case strings.HasPrefix(id, "gpt-"):
		if n := len(id); n > 11 && id[n-11] == '-' && id[n-10:n-8] == "20" {
			if _, err := time.Parse(time.DateOnly, id[n-10:]); err == nil {
				id = id[:n-11]
			}
		}
	case strings.HasPrefix(id, "gemini-"):
		for _, s := range []string{"-xhigh", "-high", "-medium", "-low", "-minimal"} {
			if strings.HasSuffix(id, s) {
				id = strings.TrimSuffix(id, s)
				break
			}
		}
		if id == "gemini-4-hydrogen-tiered" {
			id = "gemini-4-hydrogen"
		}
	}
	p, ok := tariffs[id]
	return p, ok
}

func (r Record) Totals() Totals {
	return Totals{Counts: r.Counts, Cost: r.estimate()}
}

func (r Record) estimate() Estimate {
	t, ok := tariffFor(r.Model)
	if !ok || !valid(r.Counts) {
		return Estimate{Unpriced: 1}
	}
	p := t.standard
	if t.threshold > 0 && r.Input > t.threshold {
		p = t.long
	}
	if r.Total() > math.MaxInt64/max(p.input, p.read, p.write, p.output) {
		return Estimate{Overflow: true}
	}
	return Estimate{
		Input: (r.Input - r.Read - r.Write) * p.input, Read: r.Read * p.read,
		Write: r.Write * p.write, Output: r.Output * p.output,
		Priced: 1, Partial: r.Partial, MissingRead: r.Input > 0 && r.Missing&NoRead != 0,
	}
}
