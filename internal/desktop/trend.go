package desktop

import (
	"fmt"
	"math"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

type measure int

const (
	totalView measure = iota
	inputView
	outputView
	readView
	costView
)

func (m measure) value(c usage.Totals) int64 {
	switch m {
	case inputView:
		return c.Input
	case outputView:
		return c.Output
	case readView:
		return c.Read
	case costView:
		return c.Cost.NanoUSD()
	}
	return c.Total()
}
func (m measure) title() string {
	return [...]string{"Token 总量", "输入 Token", "输出 Token", "缓存读取", "预估费用"}[m]
}
func (m measure) color() s.Color {
	return [...]s.Color{flame, pair("#4A78DD", "#82A8FF"), pair("#9463D9", "#B697FF"), pair("#119C81", "#4FD1AB"), pair("#DA9226", "#F7B84B")}[m]
}

func chartLabel(day usage.Interval, t time.Time, i, n int) string {
	if day == usage.Today {
		return fmt.Sprintf("%02d:00", i)
	}
	return t.AddDate(0, 0, i-n+1).Format("01/02")
}

// Harmonic-mean tangents keep a smooth curve within each pair of
// measurements. A local maximum or minimum has a horizontal tangent.
func trace(pts []ui.Point) ui.Path {
	var path ui.Path
	if len(pts) == 0 {
		return path
	}
	path.MoveTo(pts[0].X, pts[0].Y)
	slope := func(i int) float32 {
		if i == 0 {
			return pts[1].Y - pts[0].Y
		}
		if i == len(pts)-1 {
			return pts[i].Y - pts[i-1].Y
		}
		a, b := pts[i].Y-pts[i-1].Y, pts[i+1].Y-pts[i].Y
		if a*b <= 0 {
			return 0
		}
		return 2 * a * b / (a + b)
	}
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		dx := (b.X - a.X) / 3
		path.CubeTo(a.X+dx, a.Y+slope(i-1)/3, b.X-dx, b.Y-slope(i)/3, b.X, b.Y)
	}
	return path
}

func wash(p *ui.Painter, points []ui.Point, floor, width float32, col s.Color) {
	if len(points) < 2 {
		return
	}
	path := trace(points)
	fillPath := trace(points)
	fillPath.LineTo(points[len(points)-1].X, floor).LineTo(points[0].X, floor).Close()
	p.FillPathGradient(&fillPath, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{At: 0, Color: col.Alpha(.22)}, {At: .63, Color: col.Alpha(.073)}, {At: 1, Color: col.Alpha(.008)},
	}})
	p.StrokePath(&path, width, col)
}

func mark(p *ui.Painter, x, y, r float32, col s.Color) {
	p.Fill(ui.Rect{X: x - r, Y: y - r, W: r * 2, H: r * 2}, col, r)
}

func drawLabel(p *ui.Painter, text string, x, y, align float32, sz int, weight s.Weight, col s.Color) {
	spans := []ui.Span{{Text: text, Style: s.Of(s.FontSize(sz), s.FontWeight(weight), s.TextColor(col), s.FontFeatures("tnum"))}}
	l := ui.ShapeRichText(spans, s.Of(), 0)
	p.TextSpans(l, spans, x-l.Width*align, y-l.Height/2, col)
}

func guide(p *ui.Painter, x1, y1, x2, y2 float32, c s.Color) {
	var path ui.Path
	path.MoveTo(x1, y1).LineTo(x2, y2).Dash(0, 2, 4)
	p.StrokePath(&path, 1, c)
}

func (m measure) chartTip(p *ui.Painter, b ui.Rect, x, y float32, when string, c usage.Totals, known bool) {
	w, h := float32(213), float32(142)
	if !known {
		w, h = 146, 60
	}
	left := x + 14
	if left+w > b.X+b.W {
		left = x - w - 14
	}
	box := ui.Rect{X: max(b.X, left), Y: max(b.Y, min(y-h/2, b.Y+b.H-h)), W: w, H: h}
	p.Shadow(box, 11, 0, 4, 18, 0, black.Alpha(.15))
	p.Fill(box, paper, 11)
	p.Border(box, edge, 1, 11)
	drawLabel(p, when, box.X+13, box.Y+17, 0, 12, s.Semibold, ink)
	if !known {
		drawLabel(p, "暂无可核算记录", box.X+13, box.Y+40, 0, 12, s.Regular, muted)
		return
	}
	type pair struct{ label, value string }
	items := [5]pair{
		{"Token 总量", number(c.Total())}, {"输入", number(c.Input)}, {"输出", number(c.Output)}, {"缓存读取", breakdown(c.Read, c.Missing&usage.NoRead != 0, number)}, {"预估费用", costText(c.Cost)},
	}
	if m == costView {
		if c.Cost.Priced > 0 && !c.Cost.Overflow {
			items = [5]pair{
				{"预估费用", costText(c.Cost)}, {"普通输入", dollars(c.Cost.Input)}, {"输出", dollars(c.Cost.Output)}, {"缓存读取", dollars(c.Cost.Read)}, {"缓存写入", dollars(c.Cost.Write)},
			}
		} else {
			items[0], items[4] = items[4], items[0]
			items[0].value = cardCost(c.Cost)
		}
	}
	for i, item := range items {
		yy := box.Y + 42 + float32(i)*21
		drawLabel(p, item.label, box.X+13, yy, 0, 12, s.Regular, muted)
		drawLabel(p, item.value, box.X+w-13, yy, 1, 12, s.Semibold, ink)
	}
}

// A filter can change while the cost chart is open. Keep the selected
// metric, but never present an entirely unpriced period as a free one.
func (m measure) noPrice(c usage.Estimate) bool {
	if m != costView || (c.Priced > 0 && !c.Overflow) {
		return false
	}
	ui.Column().Style(grow, s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text(costHint(c)).Style(caption)
	})
	return true
}

func trend(r usage.Report, day usage.Interval, t time.Time, m measure) {
	if m.noPrice(r.Cost) {
		return
	}
	n := len(r.Slots)
	values := make([]float64, n)
	labels := make([]string, n)
	known := r.Recorded
	if m == costView {
		known = make([]bool, n)
		for i, slot := range r.Slots {
			known[i] = slot.Cost.Priced > 0 && !slot.Cost.Overflow
		}
	}
	for i, c := range r.Slots {
		values[i] = float64(m.value(c))
		if day == usage.Week || i == n-1 || day == usage.Month && i%5 == 0 || day == usage.Today && i%4 == 0 {
			labels[i] = chartLabel(day, t, i, n)
		}
	}
	kind := dailyLine
	if day == usage.Today {
		kind = usageBars
	}
	plot(m.title()+"趋势", values, known, labels, m.color(), kind, m.axis, func(p *ui.Painter, b ui.Rect, pt ui.Point, i int) {
		m.chartTip(p, b, pt.X, pt.Y, chartLabel(day, t, i, n), r.Slots[i], r.Recorded[i])
	})
}

// Keep the data in nanodollars through aggregation and scaling. Formatting
// the tick at the end also keeps sub-cent charts legible.
func (m measure) axis(x float64) string {
	if m != costView {
		return axisValue(x)
	}
	if x >= 1e12 {
		return "$" + short(int64(math.Round(x/1e9)))
	}
	if x > 0 && x < 1e5 {
		return "$" + strconv.FormatFloat(x/1e9, 'g', 2, 64)
	}
	return "$" + strconv.FormatFloat(math.Round(x)/1e9, 'f', -1, 64)
}

func axisValue(x float64) string {
	if math.Trunc(x) != x && x < 100 {
		return fmt.Sprintf("%.1f", x)
	}
	return short(int64(math.Round(x)))
}

type plotKind uint8

const (
	usageBars plotKind = iota
	dailyLine
	cumulativeLine
	generationLine
)

// Only a missing generation clock is interpolated. A calendar date
// without records already has zero recorded tokens in its report slot.
func connectGaps(points []ui.Point, known []bool) {
	for i := 0; i < len(points); {
		if known[i] {
			i++
			continue
		}
		start := i
		for i < len(points) && !known[i] {
			i++
		}
		for j := start; j < i; j++ {
			switch {
			case start == 0 && i == len(points):
				return
			case start == 0:
				points[j].Y = points[i].Y
			case i == len(points):
				points[j].Y = points[start-1].Y
			default:
				y := points[start-1].Y
				points[j].Y = y + (points[i].Y-y)*float32(j-start+1)/float32(i-start+1)
			}
		}
	}
}

func plot(name string, values []float64, known []bool, labels []string, col s.Color, kind plotKind, axisLabel func(float64) string, tooltip func(*ui.Painter, ui.Rect, ui.Point, int)) {
	n := len(values)
	var largest float64
	for _, value := range values {
		largest = max(largest, value)
	}
	scale := chart.NewLinear(0, max(1, largest)).Nice(4)
	ticks := scale.Ticks(4)
	active := -1
	left := float32(46)
	for _, tick := range ticks {
		left = max(left, 12+float32(len(axisLabel(tick.Value)))*7)
	}
	const right = 20
	el := ui.Box().Style(s.Grow(1), s.MinHeight(138), s.MinWidth(0)).Label(name)
	selectPoint := func(i int) {
		if i != active {
			active = i
			el.Repaint()
		}
	}
	el.Focusable().OnFocus(func(in bool) {
		if !in {
			selectPoint(-1)
		}
	}).OnKey(func(k ui.KeyEvent) bool {
		if k.Mods != 0 {
			return false
		}
		switch k.Key {
		case ui.KeyRight:
			selectPoint(min(n-1, active+1))
		case ui.KeyLeft:
			if active < 0 {
				selectPoint(n - 1)
			} else {
				selectPoint(max(0, active-1))
			}
		case ui.KeyHome:
			selectPoint(0)
		case ui.KeyEnd:
			selectPoint(n - 1)
		case ui.KeyEscape:
			selectPoint(-1)
		default:
			return false
		}
		return true
	})
	el.OnHover(func(in bool) {
		if !in {
			selectPoint(-1)
		}
	})
	el.OnPointerMove(func(x, y float32) {
		b := el.Bounds()
		w := max(1, b.W-left-right)
		if x < left-10 || x > w+left+10 || y < 0 || y > b.H-17 {
			selectPoint(-1)
			return
		}
		i := int(math.Round(float64((x - left) / w * float32(n-1))))
		selectPoint(min(n-1, max(0, i)))
	})
	el.Draw(func(p *ui.Painter, b ui.Rect) {
		hover := active
		w, h := max(b.W-left-right, 1), max(1, b.H-42)
		x0, base := b.X+left, b.Y+b.H-28
		for _, tick := range ticks {
			yy := base - h*tick.At
			if tick.Value == 0 {
				p.Line(x0, yy, x0+w, yy, 1, faint)
			} else {
				guide(p, x0, yy, x0+w, yy, faint)
			}
			drawLabel(p, axisLabel(tick.Value), x0-12, yy, 1, 11, s.Regular, axis)
		}
		last := -1
		points := make([]ui.Point, n)
		for i, value := range values {
			x := x0 + w*float32(i)/float32(n-1)
			y := base - float32(value/scale.Hi)*h
			points[i] = ui.Point{X: x, Y: y}
			if labels[i] != "" {
				drawLabel(p, labels[i], x, base+18, .5, 11, s.Regular, axis)
			}
			if known[i] {
				last = i
			}
		}
		if kind == usageBars {
			for i, pt := range points {
				if !known[i] {
					continue
				}
				bw := min(16, w/float32(n)*.56)
				box := ui.Rect{X: pt.X - bw/2, Y: pt.Y, W: bw, H: max(1, base-pt.Y)}
				c := col
				if hover != -1 && hover != i {
					c = col.Alpha(.45)
				}
				p.FillGradient(box, ui.LinearGradient{From: c, To: c.Alpha(.67), Angle: 180}, min(bw/3, box.H/2))
			}
		} else if last >= 0 {
			// Trace the whole window once, including empty dates at both
			// edges. The recorded mask still controls markers and tooltips.
			if kind == generationLine {
				connectGaps(points, known)
			}
			wash(p, points, base, 2.6, col)
			for i, pt := range points {
				switch {
				case kind == generationLine && !known[i]:
					mark(p, pt.X, pt.Y, 4, col)
					mark(p, pt.X, pt.Y, 2.4, paper)
				case kind == dailyLine && n == int(usage.Week) && known[i]:
					mark(p, pt.X, pt.Y, 3.9, paper)
					mark(p, pt.X, pt.Y, 2.45, col)
				}
			}
		}
		focus := hover
		if hover < 0 && kind != usageBars {
			focus = last
		}
		if focus < 0 {
			return
		}
		pt := points[focus]
		if hover >= 0 {
			guide(p, pt.X, base-h, pt.X, base, col.Alpha(.60))
		}
		if known[focus] && kind != usageBars {
			mark(p, pt.X, pt.Y, 9, col.Alpha(.13))
			mark(p, pt.X, pt.Y, 5.5, paper)
			mark(p, pt.X, pt.Y, 3.8, col)
		}
		if hover >= 0 {
			tooltip(p, b, pt, hover)
		}
	})
}

// The right edge is always the recorded total. Stop at the current hour
// instead of extrapolating through future hours or creating a new ledger.
func cumulativeTrend(r usage.Report, now time.Time, m measure) {
	if m.noPrice(r.Cost) {
		return
	}
	n := now.Hour() + 2
	slots := make([]usage.Totals, n)
	known := make([]bool, n)
	values := make([]float64, n)
	labels := make([]string, n)
	for i := 1; i < n; i++ {
		slots[i] = slots[i-1].Plus(r.Slots[i-1])
		known[i] = known[i-1] || r.Recorded[i-1]
		if i == n-1 {
			slots[i] = r.Totals
			known[i] = len(r.ByTool) > 0
		}
		values[i] = float64(m.value(slots[i]))
	}
	step := (n + 3) / 4
	for i := 0; i < n-1; i += step {
		if i == 0 || n-1-i >= step {
			labels[i] = fmt.Sprintf("%02d:00", i)
		}
	}
	labels[n-1] = "现在"
	plot(m.title()+"趋势", values, known, labels, m.color(), cumulativeLine, m.axis, func(p *ui.Painter, b ui.Rect, pt ui.Point, i int) {
		until := fmt.Sprintf("截至 %02d:00", i)
		if i == n-1 {
			until = "截至 " + now.Format("15:04")
		}
		m.chartTip(p, b, pt.X, pt.Y, until, slots[i], known[i])
	})
}
