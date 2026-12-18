package usage

import (
	"math"
	"testing"
	"time"
)

func TestPriceComponentsAndAliases(t *testing.T) {
	for _, tc := range []struct {
		model string
		want  Estimate
	}{
		{"gpt-6.2-astra", Estimate{Input: 80_000, Read: 32_000, Write: 100_000, Output: 800_000, Priced: 1}},
		{"openai/gpt-6.3-astra-2026-12-01", Estimate{Input: 80_000, Read: 32_000, Write: 100_000, Output: 800_000, Priced: 1}},
		{"gpt-5.3-codex", Estimate{Input: 17_500, Read: 14_000, Write: 17_500, Output: 280_000, Priced: 1}},
		{"claude-opus-5-5", Estimate{Input: 40_000, Read: 16_000, Write: 50_000, Output: 400_000, Priced: 1}},
		{"Anthropic/claude-sonnet-4.5-20250929", Estimate{Input: 30_000, Read: 24_000, Write: 37_500, Output: 300_000, Priced: 1}},
		{"models/gemini-4-hydrogen-tiered-high", Estimate{Input: 15_000, Read: 6_000, Write: 15_000, Output: 150_000, Priced: 1}},
		{"gemini-4-hydrogen-tiered-xhigh", Estimate{Input: 15_000, Read: 6_000, Write: 15_000, Output: 150_000, Priced: 1}},
		{"gemini-4-hydrogen-tiered", Estimate{Input: 15_000, Read: 6_000, Write: 15_000, Output: 150_000, Priced: 1}},
		{"gemini-4-hydrogen-orchestrator", Estimate{Unpriced: 1}},
		{"gemini-4-neon-high", Estimate{Input: 30_000, Read: 12_000, Write: 30_000, Output: 300_000, Priced: 1}},
		{"codex-auto-review", Estimate{Unpriced: 1}},
		{"gpt-5.3-codex-other", Estimate{Unpriced: 1}},
		{"gpt-5.4-2026-02-31", Estimate{Unpriced: 1}},
		{"vendor/gpt-6.2-astra", Estimate{Unpriced: 1}},
		{"", Estimate{Unpriced: 1}},
	} {
		r := Record{Model: tc.model, Counts: Counts{Input: 100, Read: 80, Write: 10, Output: 20, Reason: 12}}
		if got := r.Totals(); got.Cost != tc.want || got.Counts != r.Counts {
			t.Errorf("%s: %+v", tc.model, got)
		}
	}
}

func TestPriceTiersCountAllInputPerResponse(t *testing.T) {
	for _, tc := range []struct {
		id                                                      string
		cut, standardRead, longRead, standardOutput, longOutput int64
	}{
		{"gpt-6.2-sol", 272000, 100, 200, 10000, 15000},
		{"gpt-5.4", 272000, 250, 500, 15000, 22500},
		{"gemini-3.1-pro-preview", 200000, 200, 400, 12000, 18000},
		{"claude-haiku-5-5", 100000, 10, 50, 500, 2500},
		{"claude-opus-5-5", 200000, 200, 200, 20000, 20000},
	} {
		r := Record{Model: tc.id, Counts: Counts{Input: tc.cut, Read: tc.cut, Output: 10}}
		one := r.Totals()
		if one.Cost.NanoUSD() != tc.cut*tc.standardRead+10*tc.standardOutput {
			t.Fatal(tc.id, one.Cost)
		}
		both := one.Plus(one)
		if both.Cost.NanoUSD() != 2*one.Cost.NanoUSD() {
			t.Fatal("repriced aggregate", tc.id)
		}
		r.Input++
		r.Read++
		if got := r.Totals().Cost.NanoUSD(); got != (tc.cut+1)*tc.longRead+10*tc.longOutput {
			t.Fatal(tc.id, got)
		}
	}
}

func TestPriceSurvivesGroupingAndTiming(t *testing.T) {
	var builder ActivityBuilder
	var recent []Sample
	var buckets []Bucket
	now := time.Date(2026, 12, 12, 6, 8, 0, 0, time.UTC)
	project := Project{"p", "Studio"}
	add := func(session, model string, clock Boundary, tokens int64) {
		v := Sample{Record: Record{At: now.UnixMilli(), Tool: Codex, Model: model, Project: project, Counts: Counts{Input: tokens, Output: 100}}}
		builder.Add(session, clock, v)
		recent = append(recent, v)
		buckets = append(buckets, v.Record.Bucket(now))
	}
	main := Boundary{Turn: "answer", Duration: 3000}
	add("s", "gpt-6.2-astra", main, 150000)
	add("s", "gpt-6.2-astra", main, 150000)
	add("s", "gpt-6.2-sol", main, 10000)
	add("child", "gpt-5.3-codex", Boundary{Turn: "c", RootSession: "s", RootTurn: "answer"}, 10000)
	add("review", "codex-auto-review", Boundary{Turn: "auto", RootSession: "s", RootTurn: "answer"}, 50000)
	clockOnly := Sample{Record: Record{At: now.UnixMilli(), Tool: Codex, Model: "gpt-6.2-astra", Project: project}, GenerationMS: 3000, MessageTokens: 10}
	builder.Add("s", main, clockOnly)
	recent = append(recent, clockOnly)
	a := builder.Build()
	r := Filter{Days: Week}.Report(buckets, now)
	live := Filter{}.Rates(recent, now)
	want := Estimate{Input: 2*150000*8000 + 10000*2000 + 10000*1750, Output: 100 * (40000*2 + 10000 + 14000), Priced: 4, Excluded: 1}
	for _, cost := range []Estimate{a.Total.Cost, a.ByTool[Codex].Cost, a.Sessions[0].Cost, a.Sessions[0].Answers[0].Cost,
		r.Cost, r.Slots[6].Cost, r.ByProject[project].Cost, r.ByTool[Codex].Cost, live.Current().Cost, live.ByProject[project].Cost} {
		if cost != want {
			t.Fatalf("expected %+v, got %+v", want, cost)
		}
	}
	f := Filter{Days: Today, Model: "gpt-6.2-astra", Tool: Codex, Project: "p"}
	if cost := f.Report(buckets, now).Cost; cost.Priced != 2 || cost.Unpriced != 0 || cost.NanoUSD() != 2_408_000_000 || cost != r.ByModel[f.Model].Cost || cost != live.ByModel[f.Model].Cost {
		t.Fatal(cost)
	}
	if cost := (Filter{Model: "unused"}).Report(buckets, now).Cost; cost != (Estimate{}) {
		t.Fatal(cost)
	}
	builder.Forget(Codex, "review", "auto")
	want.Excluded = 0
	if next := builder.Build(); next.Total.Cost != want || next.Total.System.Total() != 0 || a.Total.System.Total() != 50100 {
		t.Fatal("replaying approval usage changed user costs or an earlier snapshot")
	}
}

func TestEstimateMissingDataAndOverflow(t *testing.T) {
	r := Record{Model: "claude-sonnet-4-6", Partial: true, Counts: Counts{Input: 1, Missing: NoRead}}
	if got := r.Totals().Cost; !got.Partial || !got.MissingRead || got.Input != 3000 {
		t.Fatal(got)
	}
	r.Read = 2
	if got := r.Totals().Cost; got.Unpriced != 1 || got.Priced != 0 {
		t.Fatal("negative fresh input", got)
	}
	r.Counts = Counts{}
	if got := r.Totals().Cost; got.Priced != 1 || got.NanoUSD() != 0 {
		t.Fatal("explicit zero", got)
	}
	r.Counts = Counts{Output: 1 << 49}
	r.Model = "gpt-6-astra"
	if got := r.Totals().Cost; !got.Overflow {
		t.Fatal("wrapped large input", got)
	}
	if got := (Estimate{Input: math.MaxInt64}).Plus(Estimate{Read: 1}).Plus(Estimate{Output: 1}); !got.Overflow || got.NanoUSD() != 0 {
		t.Fatal(got)
	}
}

func TestPricingExampleIncludesCacheAndReasoningOnce(t *testing.T) {
	r := Record{Model: "gpt-5.3-codex", Counts: Counts{Input: 10000, Read: 8000, Output: 1000, Reason: 600}}
	totals := r.Totals()
	if totals.Total() != 11000 || totals.Cost != (Estimate{Input: 3500000, Read: 1400000, Output: 14000000, Priced: 1}) {
		t.Fatal(totals)
	}
	more := Record{Model: "unknown", Counts: Counts{Input: 500}}
	totals = totals.Plus(more.Totals())
	if totals.Total() != 11500 || totals.Cost.Priced != 1 || totals.Cost.Unpriced != 1 || totals.Cost.NanoUSD() != 18900000 {
		t.Fatal(totals)
	}
}
