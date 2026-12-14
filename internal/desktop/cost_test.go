package desktop

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

func TestCostLabels(t *testing.T) {
	for value, want := range map[int64]string{0: "$0.00", 1: "<$0.0001", 99_999: "<$0.0001", 100_000: "$0.0001", 650_000: "$0.0007", 300_000_000: "$0.30", 352_600_000: "$0.3526", 999_999_999: "$1.00", 1_005_000_000: "$1.01", 1_000_020_000_000: "$1,000.02", math.MaxInt64: "$9,223,372,036.85"} {
		if got := dollars(value); got != want {
			t.Errorf("dollars(%d)=%s want %s", value, got, want)
		}
	}
	for _, tc := range []struct {
		c           usage.Estimate
		label, hint string
	}{
		{usage.Estimate{}, "—", "等待"},
		{usage.Estimate{Unpriced: 2}, "—", "缺少"},
		{usage.Estimate{Priced: 1}, "$0.00", "美元"},
		{usage.Estimate{Priced: 1, Input: 500000000, Partial: true}, "$0.50*", "缺少完整用量"},
		{usage.Estimate{Priced: 3, Unpriced: 2, Input: 1230000000}, "$1.23*", "2 条未定价"},
		{usage.Estimate{Overflow: true}, "—", "超出"},
	} {
		if costText(tc.c) != tc.label || !strings.Contains(costHint(tc.c), tc.hint) {
			t.Error(tc, costText(tc.c), costHint(tc.c))
		}
	}
}

func TestCostsStayInSelectedScope(t *testing.T) {
	at := time.Date(2026, 12, 12, 17, 21, 45, 0, time.Local)
	d := demo(at)
	v := newView()
	v.apply(d)
	tt := ui.NewTester(v.main, 1040, 712)
	tray := ui.NewTester(v.panel, popW, popH)
	period := func(days usage.Interval, tool usage.Tool) {
		t.Helper()
		filter := usage.Filter{Days: days, Tool: tool}
		r := filter.Report(d.Rows, at)
		if !tt.HasText(costText(r.Cost)) {
			t.Fatalf("missing selected total %s (%+v)", costText(r.Cost), filter)
		}
	}
	period(usage.Today, "")
	tap(t, tt, "近 30 天")
	period(usage.Month, "")
	tap(t, tt, "查看 Claude Code")
	period(usage.Month, usage.Claude)
	if tt.HasText(costText(usage.Filter{Days: usage.Month}.Report(d.Rows, at).Cost)) {
		t.Fatal("filtered summary includes all tools")
	}
	for _, label := range []string{"模型分析", "项目统计"} {
		clicks(t, tt, label, "近 7 天")
		period(usage.Week, "")
	}
	tap(t, tt, "用量总览")
	for _, scope := range []usage.Scope{usage.Latest, usage.Conversation, usage.Global} {
		tap(t, tt, scopeNames[scope])
		tray.Frame()
		cost := costText(d.Activity.Resolve(v.focus.Peek()).Cost)
		if !tt.HasText(cost) || !tray.HasText(cost) {
			t.Fatalf("scope %d: missing %s", scope, cost)
		}
	}
	// The demo splits ordinary subagent work out of the foreground record.
	// Check the amount, not the number of individual events.
	if x, y := d.Activity.Total.Cost, (usage.Filter{Days: usage.Month}).Report(d.Rows, at).Cost; x.NanoUSD() != y.NanoUSD() || x.Unpriced != 0 || y.Unpriced != 0 {
		t.Fatalf("example dashboard totals disagree: %+v, %+v", x, y)
	}
	if x, y := d.Activity.Total.System, (usage.Filter{Days: usage.Month}).Report(d.Rows, at).System; x.Total() == 0 || x != y {
		t.Fatalf("example approval subtotals disagree: %+v, %+v", x, y)
	}
}

func TestUnpricedIsNotFree(t *testing.T) {
	at := time.Date(2026, 12, 12, 17, 21, 45, 0, time.Local)
	d := demo(at)
	record := usage.Record{Tool: usage.Codex, Model: "unknown-new", Counts: usage.Counts{Input: 100000}, Project: usage.Project{ID: "test", Name: "Local"}}
	d.Rows = []usage.Bucket{record.Bucket(at)}
	d.Recent = nil
	v := newView()
	v.apply(d)
	tt := ui.NewTester(v.main, 880, 610)
	if !tt.HasText("未定价") || tt.HasText("$0.00") {
		t.Fatal(tt.Texts())
	}
	next := *d
	record.Model = "gpt-6.2-sol"
	next.Rows = append(next.Rows, record.Bucket(at))
	v.apply(&next)
	tt.Frame()
	if !tt.HasText("部分") || !tt.HasText("$0.20*") {
		t.Fatal(tt.Texts())
	}
	snapshot(t, "cost-partial", tt.Image())
	tap(t, tt, "模型分析")
	if !tt.HasText("$0.20") || tt.HasText("$0.00") {
		t.Fatal("missing per-model prices")
	}
}

func TestCoverageHintsDistinguishQuestionsFromUsageRecords(t *testing.T) {
	m := usage.Metrics{Questions: 7, TimedQuestions: 4, Rate: usage.Rate{Timed: 19, Responses: 22}}
	if hint := genHint(m); !strings.Contains(hint, "4 / 7 问") || !strings.Contains(hint, "19 条") {
		t.Fatal(hint)
	}
	m.TimedQuestions, m.Timed = 0, 0
	if hint := genHint(m); !strings.Contains(hint, "0 / 7 问") || !strings.Contains(hint, "缺少") {
		t.Fatal(hint)
	}
	if hint := costHint(usage.Estimate{Priced: 17, Unpriced: 5}); !strings.Contains(hint, "17 / 22 条用量记录已定价") || !strings.Contains(hint, "5 条未定价") {
		t.Fatal(hint)
	}
}
