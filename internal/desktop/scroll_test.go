package desktop

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/index"
	"github.com/kar1hsu/TokenDock/internal/monitor"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

func longReport() *monitor.Snapshot {
	now := time.Date(2026, 12, 12, 17, 21, 0, 0, time.Local)
	d := demo(now)
	d.Rows, d.Recent = nil, nil
	for i := 1; i <= 14; i++ {
		name := fmt.Sprintf("Item %02d", i)
		project := usage.Project{ID: fmt.Sprintf("id%04d", i), Name: name}
		d.Rows = append(d.Rows, usage.Bucket{Tool: usage.Codex, Day: now.Format(time.DateOnly), Model: name, Project: project, Totals: usage.Totals{Counts: usage.Counts{Input: int64(15-i) * 1000, Output: 10}}})
		d.Aliases = append(d.Aliases, index.Alias{Project: project})
	}
	return d
}

func rowY(t *testing.T, tt *ui.Tester, label string) float32 {
	t.Helper()
	box, ok := tt.Find(label)
	if !ok {
		t.Fatalf("row %q missing", label)
	}
	return box.Y
}

func TestRankingScrollSurvivesRefresh(t *testing.T) {
	for _, tab := range []string{"模型分析", "项目统计"} {
		t.Run(tab, func(t *testing.T) {
			d := longReport()
			v := newView()
			v.apply(d)
			tt := ui.NewTester(v.main, 1040, 712)
			for _, label := range []string{tab, "近 30 天"} {
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
			}
			const last = "展开 Item 14"
			start := rowY(t, tt, last)
			p := ui.Point{X: 365, Y: 431}
			tt.Scroll(p, 0, 2400)
			bottom := rowY(t, tt, last)
			if bottom >= start || bottom+54 > 712 {
				t.Fatal("did not reach last row", start, bottom)
			}
			tt.Scroll(p, 0, 120)
			tt.Advance(time.Second)
			if y := rowY(t, tt, last); y != bottom {
				t.Fatalf("continued wheel moved the end from %.1f to %.1f", bottom, y)
			}

			// The rate clock publishes a new snapshot even when the visible
			// historical report has not changed.
			next := *d
			next.RateTime = d.Now().Add(time.Second)
			v.apply(&next)
			tt.Frame()

			if y := rowY(t, tt, last); y != bottom {
				t.Fatalf("last row y: start %.1f, bottom %.1f, after rate tick %.1f", start, bottom, y)
			}
			// A changed total must render without replacing the viewport.
			tt.Scroll(p, 0, -125)
			middle := rowY(t, tt, last)
			if middle <= bottom || middle >= start {
				t.Fatal("not in the middle", middle)
			}
			update := *d
			update.Rows = append([]usage.Bucket(nil), d.Rows...)
			update.Rows[13].Output = 37
			update.Time = d.Time.Add(time.Minute)
			v.apply(&update)
			tt.Frame()
			if y := rowY(t, tt, last); y != middle || !tt.HasText("1,037") {
				t.Fatalf("after usage refresh y=%.1f, want %.1f and a new total", y, middle)
			}
			if err := tt.Click("近 7 天"); err != nil {
				t.Fatal(err)
			}
			if y := rowY(t, tt, last); y != start {
				t.Fatalf("new period should start at the top, got %.1f", y)
			}
			tt.Scroll(p, 0, 2400)
			v.tabs[v.page.Peek()].setFilter(usage.Filter{Tool: usage.Codex})
			tt.Frame()
			if y := rowY(t, tt, last); y != start {
				t.Fatalf("new filter should start at the top, got %.1f", y)
			}
		})
	}
}

func TestAliasScrollSurvivesRefresh(t *testing.T) {
	d := longReport()
	v := newView()
	v.apply(d)
	v.navigate(projects)
	tt := ui.NewTester(v.main, 880, 610)
	if err := tt.Click("项目别名"); err != nil {
		t.Fatal(err)
	}
	const label = "编辑 Item 14"
	before := rowY(t, tt, label)
	tt.Scroll(ui.Point{X: 370, Y: 350}, 0, 1500)
	at := rowY(t, tt, label)
	if at >= before {
		t.Fatal("no scroll")
	}
	next := *d
	next.RateTime = d.Now().Add(time.Second)
	v.apply(&next)
	tt.Frame()
	if y := rowY(t, tt, label); y != at {
		t.Fatal("alias list jumped", at, y)
	}
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	if y := rowY(t, tt, "编辑别名"); y < 400 || y >= 610 {
		t.Fatalf("input went off screen: %.1f", y)
	}
}
