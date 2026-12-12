package desktop

import (
	"math"
	"sort"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

func sparkline(r usage.Report, m measure) {
	ui.Box().Style(s.Width(94), s.Height(36)).Draw(func(p *ui.Painter, b ui.Rect) {
		var largest int64
		for _, c := range r.Slots {
			largest = max(largest, m.value(c))
		}
		if largest <= 0 {
			return
		}
		if len(r.Slots) == 24 {
			// The day still has future hours. Use ticks instead of
			// connecting sparse hours or dropping to an artificial zero.
			step := b.W / 24
			for i, c := range r.Slots {
				x := b.X + (float32(i)+.5)*step
				h := (b.H - 2) * float32(m.value(c)) / float32(largest)
				color := m.color()
				if !r.Recorded[i] {
					color = ink.Alpha(.12)
				}
				p.Fill(ui.Rect{X: x - step*.35, Y: b.Y + b.H - max(2, h), W: step * .7, H: max(2, h)}, color, 1.3)
			}
			return
		}
		points := make([]ui.Point, len(r.Slots))
		for i, c := range r.Slots {
			points[i] = ui.Point{X: b.X + float32(i)*b.W/float32(len(points)-1), Y: b.Y + b.H - 2 - float32(m.value(c))*float32(b.H-4)/float32(largest)}
		}
		for i := 0; i < len(points); {
			if !r.Recorded[i] {
				i++
				continue
			}
			end := i + 1
			for end < len(points) && r.Recorded[end] {
				end++
			}
			if end == i+1 {
				mark(p, points[i].X, points[i].Y, 1.8, m.color())
			}
			wash(p, points[i:end], b.Y+b.H, 1.8, m.color())
			i = end
		}
	})
}

func cacheRing(c usage.Counts, col s.Color, compact func() bool) {
	ui.Box().Style(s.Width(94), s.Height(51), s.When(compact, s.Height(43))).Draw(func(p *ui.Painter, b ui.Rect) {
		frac := float64(0)
		if c.Input != 0 && c.Missing&usage.NoRead == 0 {
			frac = float64(c.Read) / float64(c.Input)
		}
		x, y, rad := b.X+b.W*.5, b.Y+b.H*.5, b.H/2-4
		var base ui.Path
		base.Circle(x, y, rad)
		p.StrokePath(&base, 5.5, ink.Alpha(.083))
		if frac == 0 {
			return
		}
		var arc ui.Path
		for i := 0; i <= 96; i++ {
			a := 2 * math.Pi * float64(i) / 96 * frac
			px, py := x+rad*float32(math.Sin(a)), y-rad*float32(math.Cos(a))
			if i == 0 {
				arc.MoveTo(px, py)
			} else {
				arc.LineTo(px, py)
			}
		}
		p.StrokePathGradient(&arc, 5.5, ui.LinearGradient{From: col, To: pair("#52C3A8", "#2BAE96"), Angle: 135})
	})
}

var tableStyle = s.Of(row, s.PaddingX(12), s.Gap(14), s.Radius(9), s.TextColor(axis), s.NoShrink(true), s.Hover(s.Background(canvas)))
var cells = []struct {
	title string
	width int
}{{"输入", 108}, {"输出", 98}, {"缓存命中率", 101}, {"Token 总量", 140}, {"用量占比", 157}}

func cellWidth(i int) s.Attr {
	size := ui.Current().Size()
	return s.Of(s.Width(cells[i].width), s.When(func() bool { return size.Get().Width < 972 }, s.Width([]int{88, 90, 85, 127, 129}[i])))
}

func tableHeader(label string, live bool) {
	ui.Row().Style(tableStyle, s.Height(32), s.Background(canvas)).Children(func() {
		word(label, 12, s.Medium, muted).Style(equal)
		for i, c := range cells {
			title := c.title
			if live {
				title = []string{"生成 tok/s", "本分钟用量", "缓存命中率", "今日 Token", "今日占比"}[i]
			}
			word(title, 12, s.Medium, muted).Style(s.TextAlign(s.End), cellWidth(i))
		}
		ui.Box().Style(s.Width(13))
	})
}

func emptyCells(status string) {
	for i := range cells {
		text := "—"
		if i == 4 {
			text = status
		}
		word(text, 12, s.Regular, axis).Style(cellWidth(i), s.TextAlign(s.End))
	}
}

func tableCounts(c usage.Counts, total int64, col s.Color, speed *usage.Rate, active bool) {
	for i, n := range []int64{c.Input, c.Output, c.Read, c.Total()} {
		txt, color, weight, hint := short(n), bodyText, s.Regular, number(n)
		if speed != nil && i < 2 {
			kind := []speedKind{generation, consumption}[i]
			txt, hint = kind.text(*speed, active), kind.hint(*speed, active)
			if i == 0 {
				txt = estimate(txt)
			}
			if txt == "—" {
				color = axis
			}
		}
		if i == 2 {
			txt = cacheRate(c)
			hint = "缓存读取  " + breakdown(c.Read, c.Missing&usage.NoRead != 0, number)
		}
		if i == 3 {
			txt, color, weight = number(n), ink, s.Semibold
		}
		word(txt, 13, weight, color).Style(num, s.TextAlign(s.End), cellWidth(i)).Tooltip(hint)
	}
	ui.Row().Style(row, cellWidth(4), s.PaddingLeft(12)).Children(func() {
		ui.Box().Style(equal, s.Height(6), s.Radius(3), s.Background(ink.Alpha(.075))).Draw(func(p *ui.Painter, b ui.Rect) {
			if total == 0 || c.Total() == 0 {
				return
			}
			b.W = max(3, float32(float64(c.Total())/float64(total))*b.W)
			p.Fill(b, col, 3)
		})
		word(percent(c.Total(), total), 12, s.Medium, bodyText).Style(num, s.Width(49), s.TextAlign(s.End))
	})
}

// Keep the scroll container alive across rate ticks, scan progress and
// usage updates. An open disclosure stays open across date changes.
func (v *view) rankings(page int, data *ui.Memo[*statsReport]) {
	type layout struct {
		filter      usage.Filter
		live, empty bool
	}
	ui.DynamicOn(func() layout {
		state := data.Get()
		if state == nil || len(state.totals.ByTool) == 0 && (state.rates == nil || len(state.rates.ByTool) == 0) {
			return layout{empty: true}
		}
		return layout{filter: state.filter, live: state.rates != nil}
	}, func(k layout) {
		if k.empty {
			v.tabs[page].resetRows()
			ui.Dynamic(func() {
				if d := v.current(); d != nil {
					v.emptyReport(d, v.tabs[page])
				} else {
					ui.Text("正在打开本地索引…").Style(caption)
				}
			})
			return
		}
		label := "模型"
		if page == projects {
			label = "项目"
		}
		tableHeader(label, k.live)
		tab := v.tabs[page]
		ui.ScrollView().Label(label+"列表").Style(s.Grow(1), s.MinHeight(0), s.PaddingBottom(15)).TrackScroll(tab.scroll).Children(func() {
			rows := func() []rankItem {
				if state := data.Get(); state != nil {
					return tab.rankingRows(page, state)
				}
				return nil
			}
			ui.For(rows, func(it rankItem) string { return it.id }, func(it rankItem) {
				tab.disclosure(page, it, data)
			})
			ui.Box().Style(line)
			ui.Dynamic(func() {
				state := data.Get()
				if state == nil {
					return
				}
				label := "合计"
				var total *usage.Rate
				if state.rates != nil {
					label = "全部"
					cur := state.rates.Current()
					total = &cur
				}
				ui.Row().Style(tableStyle, s.Height(52), s.Hover(s.Background(paper))).Children(func() {
					word(label, 13, s.Semibold, ink).Style(equal)
					tableCounts(state.totals.Counts, state.totals.Total(), bodyText, total, tracking(state.snapshot, state.filter.Tool))
					ui.Box().Style(s.Width(13))
				})
			})
		})
	})
}

type rankItem struct {
	id, name        string
	count           usage.Counts
	speed           usage.Rate
	total           int64
	live, monitored bool
}

func (tab *reportTab) rankingRows(page int, state *statsReport) []rankItem {
	d, f, r, o, rates := state.snapshot, state.filter, state.totals, state.options, state.rates
	items := []rankItem{}
	var active usage.Report
	if rates != nil {
		var rows []usage.Bucket
		for _, b := range d.Rows {
			if tracking(d, b.Tool) {
				rows = append(rows, b)
			}
		}
		active = f.Report(rows, d.Time)
	}
	if page == models {
		for name, c := range r.ByModel {
			it := rankItem{id: name, name: name, count: c, total: r.Total(), live: rates != nil}
			if rates != nil {
				speed := rates.ByModel[name]
				it.speed = speed
				_, it.monitored = active.ByModel[name]
			}
			items = append(items, it)
		}
	} else {
		for p, c := range r.ByProject {
			it := rankItem{id: p.ID, name: o.nameByID[p.ID], count: c, total: r.Total(), live: rates != nil}
			if rates != nil {
				speed := rates.ByProject[p]
				it.speed = speed
				_, it.monitored = active.ByProject[p]
			}
			items = append(items, it)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		// Once a row is open, new usage must not move it away from
		// the pointer. New items go below the existing rows.
		if a, b := tab.order[items[i].id], tab.order[items[j].id]; len(tab.details) > 0 && a != b {
			return b == 0 || a != 0 && a < b
		}
		if rates != nil && items[i].speed.Total() != items[j].speed.Total() {
			return items[i].speed.Total() > items[j].speed.Total()
		}
		if items[i].count.Total() == items[j].count.Total() {
			return items[i].name < items[j].name
		}
		return items[i].count.Total() > items[j].count.Total()
	})
	tab.order = make(map[string]int, len(items))
	for i, it := range items {
		tab.order[it.id] = i + 1
	}
	for id := range tab.details {
		if tab.order[id] == 0 {
			delete(tab.details, id)
		}
	}
	return items
}
