package desktop

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

func TestToolOrderBreaksTiesBySourceOrder(t *testing.T) {
	got := toolsByUsage(map[usage.Tool]usage.Counts{
		usage.Gravity: {}, usage.Claude: {},
	})
	if !slices.Equal(got, []usage.Tool{usage.Claude, usage.Gravity, usage.Codex}) ||
		usage.Tools != [...]usage.Tool{usage.Codex, usage.Claude, usage.Gravity} {
		t.Fatal(got, usage.Tools)
	}
}

func TestToolRowsFollowPeriodAndUsage(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 4, 0, 0, time.Local)
	d := demo(now)
	d.Rows = slices.DeleteFunc(d.Rows, func(b usage.Bucket) bool {
		return b.Tool == usage.Claude && b.Day == now.Format(time.DateOnly)
	})
	d.Recent = slices.DeleteFunc(d.Recent, func(v usage.Sample) bool { return v.Tool == usage.Claude })
	v := newView()
	v.apply(d)
	tt := ui.NewTester(v.main, 1024, 700)
	checkOrder := func(want ...usage.Tool) {
		t.Helper()
		texts := tt.Texts()
		prev := -1
		for _, tool := range want {
			i := slices.Index(texts, tool.Name())
			if i <= prev {
				t.Fatalf("expected %v, got %v", want, texts)
			}
			prev = i
		}
	}
	checkOrder(usage.Codex, usage.Gravity, usage.Claude)
	snapshot(t, "tool-order", tt.Image())
	tap(t, tt, "查看 Antigravity")
	if v.tabs[trends].filter.Peek().Tool != usage.Gravity {
		t.Fatal("second row filtered the wrong tool")
	}
	next := *d
	next.Rows = append(slices.Clone(d.Rows),
		usage.Record{Tool: usage.Gravity, Model: "gemini-3-pro", Counts: usage.Counts{Output: 10_000_000}}.Bucket(now),
		usage.Record{Tool: usage.Claude, Model: "claude-sonnet-4-6", Counts: usage.Counts{Input: 100_000_000}}.Bucket(now.AddDate(0, 0, -1)))
	v.apply(&next)
	tt.Frame()
	if v.tabs[trends].filter.Peek().Tool != usage.Gravity {
		t.Fatal("active filter changed when usage order changed")
	}
	tap(t, tt, "查看 Antigravity")
	if v.tabs[trends].filter.Peek().Tool != "" {
		t.Fatal("moved row did not clear its filter")
	}
	checkOrder(usage.Gravity, usage.Codex, usage.Claude)
	tap(t, tt, "今日")
	checkOrder(usage.Gravity, usage.Codex, usage.Claude)
	tap(t, tt, "近 7 天")
	checkOrder(usage.Claude, usage.Gravity, usage.Codex)
}
