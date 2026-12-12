package desktop

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

func trend(r usage.Report, days usage.Interval, now time.Time) {
	ui.Column().Style(surface, s.Padding(18, 21, 14, 21), s.Gap(16)).Children(func() {
		ui.Row().Style(row, s.Gap(16)).Children(func() {
			ui.Text("用量趋势").Style(section)
			ui.Spacer()
			for i, label := range []string{"其他输入", "缓存读取", "输出"} {
				ui.Row().Style(row, s.Gap(5)).Children(func() {
					dot([]s.Color{accent, turquoise, coral}[i], 8)
					word(label, 11, s.Regular, muted)
				})
			}
		})
		labels := make([]string, len(r.Slots))
		var largest int64
		for i, c := range r.Slots {
			if days == usage.Today {
				labels[i] = fmt.Sprintf("%02d:00", i)
			} else {
				labels[i] = now.AddDate(0, 0, i-len(labels)+1).Format("01/02")
			}
			largest = max(largest, c.Total())
		}
		padding := float32(.26)
		if days == usage.Week {
			padding = .5
		}
		x := chart.NewBand(labels...).Padding(padding, padding/2)
		y := chart.NewLinear(0, float64(max(4, largest))).Nice(4)
		y.Format = func(n float64) string { return short(int64(n)) }
		ticks := y.Ticks(4)
		var bottom []chart.Tick
		for i, t := range x.Ticks() {
			if days == usage.Week || days == usage.Month && (i%5 == 0 || i == 29) || days == usage.Today && (i%4 == 0 || i == 23) {
				bottom = append(bottom, t)
			}
		}
		chart.Plot(chart.Axes{
			Left: ticks, Bottom: bottom, Gap: 10,
			Label: func(_ chart.Side, t chart.Tick) {
				ui.Text(t.Label).Style(s.FontSize(11), s.TextColor(muted), s.NoWrap(true))
			},
		}, func(area ui.Element) {
			area.Draw(func(p *ui.Painter, r ui.Rect) {
				for _, tick := range ticks {
					py := chart.Y(r, tick.At)
					p.Line(r.X, py, r.X+r.W, py, 1, faint)
				}
			})
			for i, c := range r.Slots {
				band := x.Band(i)
				v := []int64{0, c.Input - c.Read, c.Input, c.Total()}
				for j, color := range []s.Color{accent, turquoise, coral} {
					if v[j+1] == v[j] {
						continue
					}
					radius := float32(0)
					if v[j+1] == c.Total() {
						radius = 4
					}
					chart.Rect(band, y.Span(float64(v[j]), float64(v[j+1]))).Style(s.Background(color), s.Radius(radius, radius, 0, 0))
				}
				hint := fmt.Sprintf("%s   ·   %s tokens\n输入 %s   其中缓存 %s\n输出 %s   其中推理 %s", labels[i], number(c.Total()), number(c.Input), breakdown(c.Read, c.Missing&usage.NoRead != 0, number), number(c.Output), breakdown(c.Reason, c.Missing&usage.NoReason != 0, number))
				if !r.Recorded[i] {
					hint = labels[i] + "   ·   暂无可核算记录"
				}
				chart.Rect(band, chart.Span{Lo: 0, Hi: 1}).Label(hint).Tooltip(hint).Style(s.Radius(4), s.Hover(s.Background(ink.Alpha(.055))))
			}
		}).Label("按时间统计的输入、缓存与输出").Style(s.Height(166))
	})
}
