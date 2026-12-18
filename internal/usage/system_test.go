package usage

import (
	"testing"
	"time"
)

func TestApprovalFiltersAndRates(t *testing.T) {
	now := time.Date(2026, 12, 14, 0, 0, 30, 0, time.Local)
	rec := Record{At: now.UnixMilli(), Tool: Codex, Model: AutoReviewModel, Project: Project{"p", "Studio"},
		Counts: Counts{Input: 120, Output: 10, Read: 90, Missing: NoReason}, Partial: true}
	for _, tc := range []struct {
		tool   Tool
		model  string
		system bool
	}{
		{Codex, "codex-auto-review", true}, {Codex, "OpenAI/CODEX-auto-review", true},
		{Codex, "codex-auto-review-other", false}, {Codex, "vendor/codex-auto-review", false},
		{Codex, "", false}, {Claude, AutoReviewModel, false}, {Gravity, AutoReviewModel, false},
	} {
		v := rec
		v.Tool, v.Model = tc.tool, tc.model
		r := Filter{Days: Today}.Report([]Bucket{v.Bucket(now)}, now)
		if (r.System.Total() == 130) != tc.system || r.Total() != 130 || (r.Cost.Excluded == 1) != tc.system ||
			!r.Recorded[0] || !r.Partial || r.System.Partial != tc.system {
			t.Fatalf("%s %q: user %+v, system %+v", tc.tool, tc.model, r.Totals, r.System)
		}
	}
	primary := Record{At: now.UnixMilli(), Tool: Codex, Model: "gpt-5.3-codex", Project: rec.Project,
		Counts: Counts{Input: 100, Output: 21, Read: 42}}
	rows := []Bucket{primary.Bucket(now), rec.Bucket(now), rec.Bucket(now.AddDate(0, 0, -1)), rec.Bucket(now.AddDate(0, 0, -9))}
	for _, tc := range []struct {
		f    Filter
		want int64
	}{
		{Filter{Days: Today}, 130}, {Filter{Days: Week, Tool: Codex}, 260},
		{Filter{Days: Month, Project: "p"}, 390}, {Filter{Days: Week, Model: primary.Model}, 0},
		{Filter{Days: Month, Project: "other"}, 0}, {Filter{Days: Month, Tool: Claude}, 0},
	} {
		r := tc.f.Report(rows, now)
		if r.System.Total() != tc.want {
			t.Fatalf("%+v: got %d, want %d", tc.f, r.System.Total(), tc.want)
		}
		base := tc.f.Report(rows[:1], now)
		if r.Total() != base.Total()+tc.want || r.ByModel[AutoReviewModel].Total() != tc.want || r.Cost.NanoUSD() != base.Cost.NanoUSD() || r.Cost.Unpriced != 0 {
			t.Fatalf("wrong usage or cost for %+v", tc.f)
		}
	}
	recent := []Sample{
		{Record: rec, GenerationMS: 100}, {Record: rec, GenerationMS: 100, MessageTokens: 999},
		{Record: primary, GenerationMS: 1000},
	}
	f := Filter{}
	live := f.Rates(recent, now).Current()
	speed, ok := live.Generation()
	if !ok || speed != 20 || live.Total() != 251 || live.Timed != 1 || NextRateChange(recent[:2], now).IsZero() {
		t.Fatal("approval timing affected live speed, user totals or the next tick")
	}
}

func TestApprovalDoesNotCreateOrReplaceAnswers(t *testing.T) {
	var b ActivityBuilder
	review := Sample{Record: Record{Tool: Codex, Model: AutoReviewModel, At: 3000, Counts: Counts{Input: 1000, Output: 1}, Partial: true}}
	b.Add("unlinked", Boundary{Turn: "orphan"}, review)
	b.Add("linked", Boundary{Turn: "approval", RootSession: "s", RootTurn: "q"}, review)
	b.Add("timer", Boundary{Turn: "tick"}, Sample{Record: review.Record, GenerationMS: 10, MessageTokens: 34})
	early := b.Build()
	if len(early.Sessions) != 0 || len(early.ByTool) != 1 || early.Total.Total() != 2002 || early.Total.Responses != 0 || early.Resolve(Focus{Scope: Global}).System.Total() != 2002 {
		t.Fatal("approval created a session or lost its separate subtotal", early)
	}
	user := Sample{Record: Record{At: 1000, Tool: Codex, Model: "gpt-5.3-codex", Counts: Counts{Input: 100, Output: 21}}, GenerationMS: 1000}
	b.Add("s", Boundary{Turn: "q", Duration: 1000}, user)
	b.Add("subtask", Boundary{Turn: "task", RootSession: "s", RootTurn: "q"}, user)
	b.Add("linked", Boundary{Turn: "approval2", RootSession: "s"}, review)
	a := b.Build()
	if len(a.Sessions) != 1 || a.Sessions[0].BackgroundThreads != 1 || a.Total.Unassigned != 0 || len(early.Sessions) != 0 {
		t.Fatal("counted system approvals as ordinary background work")
	}
	for _, tc := range []struct {
		scope Scope
		want  int64
	}{{Latest, 1001}, {Conversation, 2002}, {Global, 3003}} {
		x := a.Resolve(Focus{Scope: tc.scope})
		if x.Total() != 242+tc.want || x.System.Total() != tc.want || !x.System.Partial || x.Partial || x.BackgroundTokens != 121 ||
			x.Cost.Priced != 2 || x.Cost.Unpriced != 0 || x.Questions != 1 || x.Last != 1000 || x.Timed != 1 || x.DurationMS != 1000 || x.Model != user.Model {
			t.Fatalf("scope %d: %+v", tc.scope, x.Metrics)
		}
	}
	if a.ByTool[Codex].System != a.Total.System {
		t.Fatal("tool-level system subtotal omitted an orphan")
	}
	b.Forget(Codex, "linked", "approval")
	if next := b.Build(); next.Resolve(Focus{}).System.Total() != 0 || next.Total.System.Total() != 2002 || a.Total.System.Total() != 3003 {
		t.Fatal("stale system totals or mutated snapshot")
	}
}
