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
	Input, Read, Write, Output                       int64
	Priced, Unpriced, Excluded, Fast, Custom, Synced int
	FastExtra                                        int64 // the additional charge, already included in the four components
	Partial, MissingRead, Overflow                   bool
}

func (e Estimate) NanoUSD() int64 { return e.Input + e.Read + e.Write + e.Output }

func (e Estimate) Plus(v Estimate) Estimate {
	if e.Overflow || v.Overflow || e.NanoUSD() > math.MaxInt64-v.NanoUSD() {
		return Estimate{Overflow: true}
	}
	return Estimate{
		Input: e.Input + v.Input, Read: e.Read + v.Read, Write: e.Write + v.Write, Output: e.Output + v.Output,
		Priced: e.Priced + v.Priced, Unpriced: e.Unpriced + v.Unpriced,
		Excluded: e.Excluded + v.Excluded, Fast: e.Fast + v.Fast, Custom: e.Custom + v.Custom, Synced: e.Synced + v.Synced, FastExtra: e.FastExtra + v.FastExtra,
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

// Prices are in thousandths of a USD per million tokens, or nanodollars per token.
type Prices struct{ Input, Read, Write, Output int64 }

// usd accepts USD per million tokens and converts once to nanodollars per token.
func usd(input, read, write, output float64) Prices {
	unit := func(n float64) int64 { return int64(math.Round(n * 1000)) }
	return Prices{unit(input), unit(read), unit(write), unit(output)}
}

type tariff struct {
	standard    Prices
	threshold   int64
	codexFast   bool // Fast doubles the applicable tier for these models
	allFivefold bool // this tier scales all four components uniformly
}

func fixed(p Prices) tariff { return tariff{standard: p} }

func tiered(p Prices, threshold int64) tariff {
	return tariff{standard: p, threshold: threshold}
}

func codexFast(p Prices) tariff {
	return tariff{standard: p, threshold: 272000, codexFast: true}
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
	add(codexFast(usd(8, .4, 10, 40)), "gpt-6.3-astra", "gpt-6.2-astra")
	add(codexFast(usd(10, 1, 12.5, 50)), "gpt-6-astra")
	add(codexFast(usd(2, .1, 2.5, 10)), "gpt-6.2-sol", "gpt-6.1-sol")
	add(codexFast(usd(2, .2, 2.5, 10)), "gpt-6-sol")
	add(codexFast(usd(1, .05, 1.25, 5)), "gpt-6.1-terra")
	add(codexFast(usd(.1, .01, .125, .5)), "gpt-6-luna")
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
	add(tariff{standard: usd(.1, .01, .125, .5), threshold: 100000, allFivefold: true}, "claude-haiku-5-5")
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
func priceID(model string) string {
	id := strings.ToLower(strings.TrimSpace(model))
	if _, ok := tariffs[id]; ok {
		return id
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
	return id
}

func (r Record) Totals() Totals {
	return Totals{Counts: r.Counts, Cost: r.estimate()}
}

func (r Record) estimate() Estimate {
	if IsSystemReview(r.Tool, r.Model) {
		return Estimate{Excluded: 1}
	}
	id := priceID(r.Model)
	t, ok := tariffs[id]
	if r.custom != nil {
		t.standard, ok = *r.custom, true
	} else if p := r.synced; p != nil {
		// A published context tier has explicit prices, not a multiplier
		// to apply on top of the bundled tier. Fast remains independent.
		t.standard, t.threshold, ok = p.Prices, 0, true
		if p.Threshold > 0 && r.Input > p.Threshold {
			t.standard = p.Long
		}
	}
	if !ok || !valid(r.Counts) {
		return Estimate{Unpriced: 1}
	}
	p := t.standard
	long := t.threshold > 0 && r.Input > t.threshold
	fast := r.Fast && r.Tool == Codex && t.codexFast
	// Bound all products including the long-context tier. A price
	// of zero is a valid explicit override.
	mult := int64(1)
	if long {
		mult = 3
		if t.allFivefold {
			mult = 5
		}
	}
	if fast {
		mult *= 2
	}
	if r.Total() > math.MaxInt64/max(1, max(p.Input, p.Read, p.Write, p.Output)*mult) {
		return Estimate{Overflow: true}
	}
	e := Estimate{
		Input: (r.Input - r.Read - r.Write) * p.Input, Read: r.Read * p.Read,
		Write: r.Write * p.Write, Output: r.Output * p.Output,
		Priced: 1, Partial: r.Partial, MissingRead: r.Input > 0 && r.Missing&NoRead != 0,
	}
	if r.custom != nil {
		e.Custom = 1
	} else if r.synced != nil {
		e.Synced = 1
	}
	if long {
		if t.allFivefold {
			e.Input, e.Read, e.Write, e.Output = e.Input*5, e.Read*5, e.Write*5, e.Output*5
		} else {
			e.Input, e.Read, e.Write, e.Output = e.Input*2, e.Read*2, e.Write*2, e.Output*3/2
		}
	}
	if fast {
		e.Fast, e.FastExtra = 1, e.NanoUSD()
		e.Input, e.Read, e.Write, e.Output = e.Input*2, e.Read*2, e.Write*2, e.Output*2
	}
	return e
}
