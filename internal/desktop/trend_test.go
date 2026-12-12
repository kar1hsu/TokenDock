package desktop

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/monitor"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

// -1 is an unreported date. 0 is a record with explicitly zero usage.
func sparseCalendar() *monitor.Snapshot {
	now := time.Date(2026, 12, 12, 20, 39, 0, 0, time.Local)
	d := demo(now)
	d.Rows, d.Recent = nil, nil
	amounts := []int64{
		-1, -1, -1, 8, 6, 18, -1, 121, 21, 0, 78, 46, 128, 38, 556,
		394, 39, 44, 190, 345, 308, 56, 12, -1, -1, 94, -1, 135, -1, -1,
	}
	for i, n := range amounts {
		if n < 0 {
			continue
		}
		day := now.AddDate(0, 0, i+1-len(amounts))
		record := usage.Record{
			Tool: usage.Codex, Model: "gpt-5.3-codex", Project: usage.Project{ID: "studio", Name: "Nova Studio"},
			Counts: usage.Counts{Input: n * 980000, Output: n * 20000, Read: n * 860000},
		}
		d.Rows = append(d.Rows, record.Bucket(day))
	}
	return d
}

// All series use saturated strokes on a neutral canvas. Check the actual
// painted baseline, not just the data passed into the chart.
func hasStroke(img *image.RGBA, x, y int) bool {
	for dy := -2; dy <= 2; dy++ {
		c := img.RGBAAt(x, y+dy)
		if max(c.R, c.G, c.B)-min(c.R, c.G, c.B) > 48 {
			return true
		}
	}
	return false
}

func TestDailyLineAcrossEmptyDates(t *testing.T) {
	d := sparseCalendar()
	for _, page := range []int{trends, models, projects} {
		t.Run(sections[page], func(t *testing.T) {
			v := newView()
			v.apply(d)
			v.navigate(page)
			tt := ui.NewTester(v.main, 1040, 712)
			tap(t, tt, "近 30 天")
			if page == models {
				tap(t, tt, "展开 gpt-5.3-codex")
			}
			if page == projects {
				tap(t, tt, "展开 Nova Studio")
			}
			for _, period := range []usage.Interval{usage.Month, usage.Week} {
				if period == usage.Week {
					tap(t, tt, "近 7 天")
				}
				report := usage.Filter{Days: period}.Report(d.Rows, d.Time)
				for _, m := range []measure{totalView, inputView, outputView, readView} {
					if page == trends {
						if m == totalView && period == usage.Week {
							tap(t, tt, "返回总量")
						}
						if m != totalView {
							tap(t, tt, "查看"+m.title()+"趋势")
						}
					} else {
						tap(t, tt, "明细"+[]string{"总量", "输入", "输出", "缓存读取"}[m])
					}
					rect, ok := tt.Find(m.title() + "趋势")
					if !ok {
						t.Fatal("missing plot", m)
					}
					img := tt.Image()
					if m == totalView && period == usage.Month {
						name := []string{"", "daily-trend", "daily-model", "daily-project"}[page]
						snapshot(t, name, img)
						if page == projects {
							tt.SetScale(2)
							snapshot(t, name+"@2x", tt.Image())
							tt.SetScale(1)
						}
					}
					x0, base := rect.X+46, rect.Y+rect.H-28
					dx := (rect.W - 66) / float32(period-1)
					// Missing days between active days need both slopes.
					// Each interval must have a line halfway across it.
					for i := 1; i < len(report.Recorded); i++ {
						x := int(x0 + (float32(i)-.5)*dx)
						solid := false
						for y := int(rect.Y); y <= int(base); y++ {
							if hasStroke(img, x, y) {
								solid = true
								break
							}
						}
						if !solid {
							t.Fatalf("%d days, %s: broken interval ending at %d", period, m.title(), i)
						}
					}
					for i, ok := range report.Recorded {
						if ok {
							continue
						}
						if !hasStroke(img, int(x0+float32(i)*dx), int(base)) {
							t.Fatalf("%d days, %s: no baseline at date %d", period, m.title(), i)
						}
						if i > 0 && !report.Recorded[i-1] && !hasStroke(img, int(x0+(float32(i)-.5)*dx), int(base)) {
							t.Fatalf("%d days, %s: broken baseline before date %d", period, m.title(), i)
						}
					}
					if page == projects && period == usage.Month && m == totalView {
						if report.Recorded[6] || !report.Recorded[9] || report.Slots[9].Total() != 0 {
							t.Fatal("missing and explicitly empty dates were conflated")
						}
						for i, label := range map[int]string{6: "daily-missing", 9: "daily-zero"} {
							tt.MoveTo(ui.Point{X: x0 + float32(i)*dx, Y: rect.Y + rect.H*.4})
							snapshot(t, label, tt.Image())
						}
						tt.MoveTo(ui.Point{})
					}
				}
			}
		})
	}
}

func TestDailySparklineAcrossEmptyDates(t *testing.T) {
	d := sparseCalendar()
	r := usage.Filter{Days: usage.Week}.Report(d.Rows, d.Time)
	tt := ui.NewTester(func() { sparkline(r, inputView) }, 94, 36)
	for _, x := range []int{8, 47, 86} {
		if !hasStroke(tt.Image(), x, 34) {
			t.Fatalf("broken miniature chart at %d", x)
		}
	}
}
