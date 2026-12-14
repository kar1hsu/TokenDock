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

// MyGo overlays the vertical bar on the scroll viewport, including its
// invisible hit area. A hovered row and its button must end before it.
func checkScrollClearance(t *testing.T, tt *ui.Tester, list, label string) ui.Rect {
	t.Helper()
	view, ok := tt.Find(list)
	if !ok {
		t.Fatalf("missing scroll view %q", list)
	}
	cell, ok := tt.Find(label)
	if !ok {
		t.Fatalf("missing item %q", label)
	}
	if room := view.X + view.W - (cell.X + cell.W); room < 12 {
		t.Errorf("%s overlaps the track: %.1f pt available, want at least 12", label, room)
	}
	return view
}

func TestOverviewScrollTracks(t *testing.T) {
	d := longReport()
	var b usage.ActivityBuilder
	for i := 0; i < 32; i++ {
		p := usage.Project{ID: fmt.Sprint(i), Name: fmt.Sprintf("Studio %02d", i)}
		n := 1
		if i == 0 {
			n = 20
			p.Name = "TokenDock"
		}
		for j := 0; j < n; j++ {
			at := d.Time.Add(-time.Duration(i*60+j) * time.Minute).UnixMilli()
			b.Add(fmt.Sprintf("session-%d", i), usage.Boundary{Turn: fmt.Sprintf("turn-%d", j)}, usage.Sample{
				Record: usage.Record{Tool: usage.Codex, At: at, Model: "gpt-5.4", Project: p,
					Counts: usage.Counts{Input: int64(10310900 + j*320000), Read: int64(9125000 + j*215000),
						Output: int64(4600 + j*50)}}, GenerationMS: int64(68000 + j*125), FirstMS: int64(460 + 23*j), Clock: usage.StreamClock})
		}
	}
	d.Activity = b.Build()
	for _, w := range []int{880, 1040} {
		t.Run(fmt.Sprint(w), func(t *testing.T) {
			v := newView()
			v.apply(d)
			v.navigate(overview)
			screen := ui.NewTesterWith(v.main, float32(w), 712, ui.TesterOptions{Dark: w == 880})
			x := d.Activity.Sessions[0]
			session := "会话 TokenDock Codex " + localStamp(x.Last)
			if err := screen.Hover(session); err != nil {
				t.Fatal(err)
			}
			snapshot(t, fmt.Sprintf("scroll-project-%d", w), screen.Image())
			side := checkScrollClearance(t, screen, "会话列表", session)
			checkScrollClearance(t, screen, "会话列表", "收起项目 TokenDock")
			answers := checkScrollClearance(t, screen, "问答列表", answerLabel(x.Answers[0]))
			if err := screen.Hover(answerLabel(x.Answers[0])); err != nil {
				t.Fatal(err)
			}
			snapshot(t, fmt.Sprintf("scroll-answers-%d", w), screen.Image())
			pin := v.focus.Peek()
			for _, r := range []ui.Rect{side, answers} {
				x := r.X + r.W - 6
				screen.Drag(ui.Point{X: x, Y: r.Y + 10}, ui.Point{X: x, Y: r.Y + r.H - 2})
			}
			if v.focus.Peek() != pin || !screen.HasText("Studio 31") || !screen.HasText("第 1 问") {
				t.Fatal("drag missed the scroll track or changed selection", v.focus.Peek())
			}
			updated := *d
			updated.RateTime = d.Time.Add(time.Minute)
			v.apply(&updated)
			screen.Frame()
			checkScrollClearance(t, screen, "会话列表", "展开项目 Studio 31")
			checkScrollClearance(t, screen, "问答列表", answerLabel(x.Answers[len(x.Answers)-1]))
		})
	}
}

func TestScrollTrackClearsSourceActions(t *testing.T) {
	v := newView()
	v.apply(longReport())
	v.navigate(sources)
	tt := ui.NewTester(v.main, 880, 610)
	tt.Scroll(ui.Point{X: 347, Y: 465}, 0, 1500)
	checkScrollClearance(t, tt, "来源列表", "暂停 Antigravity")
	snapshot(t, "scroll-sources", tt.Image())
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
			list := map[string]string{"模型分析": "模型列表", "项目统计": "项目列表"}[tab]
			checkScrollClearance(t, tt, list, last)
			snapshot(t, "scroll-"+list, tt.Image())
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
	label := "编辑 Item 14 " + localTag("id0014")
	before := rowY(t, tt, label)
	tt.Scroll(ui.Point{X: 370, Y: 350}, 0, 1500)
	checkScrollClearance(t, tt, "项目别名列表", label)
	snapshot(t, "scroll-alias", tt.Image())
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
