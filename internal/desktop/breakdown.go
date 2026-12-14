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
		largest := int64(1)
		for _, c := range r.Slots {
			largest = max(largest, m.value(c.Counts))
		}
		if len(r.Slots) == 24 {
			// The day still has future hours. Use ticks instead of
			// connecting sparse hours or dropping to an artificial zero.
			step := b.W / 24
			for i, c := range r.Slots {
				x := b.X + (float32(i)+.5)*step
				h := (b.H - 2) * float32(m.value(c.Counts)) / float32(largest)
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
			points[i] = ui.Point{X: b.X + float32(i)*b.W/float32(len(points)-1), Y: b.Y + b.H - 2 - float32(m.value(c.Counts))*float32(b.H-4)/float32(largest)}
		}
		// Match the full daily chart, including unreported dates on the baseline.
		wash(p, points, b.Y+b.H-2, 1.8, m.color())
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

var tableStyle = s.Of(row, s.PaddingX(12), s.Gap(11), s.Radius(9), s.TextColor(axis), s.NoShrink(true), s.Hover(s.Background(canvas)))

type tableColumn struct {
	title        string
	wide, narrow int
}

var liveColumns = []tableColumn{
	{"生成 tok/s", 110, 90},
	{"今日总量", 148, 130},
	{"缓存命中率", 104, 89},
	{"今日预估", 112, 98},
	{"今日占比", 146, 120},
}
var historyColumns = []tableColumn{
	{"输入", 88, 74}, {"输出", 86, 73}, {"缓存命中率", 86, 75},
	{"Token 总量", 130, 116}, {"预估费用", 104, 86}, {"用量占比", 135, 103},
}

func columns(live bool) []tableColumn {
	if live {
		return liveColumns
	}
	return historyColumns
}

func (c tableColumn) width() s.Attr {
	size := ui.Current().Size()
	return s.Of(s.Width(c.wide), s.When(func() bool { return size.Get().Width < 972 }, s.Width(c.narrow)))
}

func speedColumn(hasRequests func() bool) ui.Element {
	return ui.Text(func() string {
		if hasRequests() {
			return "速度 tok/s"
		}
		return "生成 tok/s"
	}).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(muted)).Tooltip("优先显示生成速度。标为“响应”的数值含首字等待。")
}

func tableHeader(label string, live bool, hasRequests func() bool) {
	ui.Row().Style(tableStyle, s.Height(32), s.Background(canvas)).Children(func() {
		word(label, 12, s.Medium, muted).Style(equal)
		for i, c := range columns(live) {
			if live && i == 0 {
				speedColumn(hasRequests).Style(s.FontSize(12), s.TextAlign(s.End), c.width())
				continue
			}
			word(c.title, 12, s.Medium, muted).Style(s.TextAlign(s.End), c.width())
		}
		ui.Box().Style(s.Width(13))
	})
}

func emptyCells(status string, live bool) {
	cells := columns(live)
	for i, c := range cells {
		text := "—"
		if i == len(cells)-1 {
			text = status
		}
		word(text, 12, s.Regular, axis).Style(c.width(), s.TextAlign(s.End))
	}
}

func tableCounts(c usage.Totals, total int64, col s.Color, speed *usage.Rate) {
	cells := columns(speed != nil)
	cell := func(text, hint string, weight s.Weight, color s.Color) {
		if text == "—" {
			color = axis
		}
		word(text, 13, weight, color).Style(num, s.TextAlign(s.End), cells[0].width()).Tooltip(hint)
		cells = cells[1:]
	}
	sum := func() {
		text := number(c.Total())
		if speed != nil && speed.Timed > 0 && c == (usage.Totals{}) {
			cell("—", "已收到计时，等待今日用量记录。", s.Semibold, ink)
			return
		}
		cell(text, "输入与输出合计 "+text, s.Semibold, ink)
	}
	if speed != nil {
		cell(speedCell(*speed), generationHint(*speed), s.Regular, bodyText)
		sum()
	} else {
		for _, n := range []int64{c.Input, c.Output} {
			cell(short(n), number(n), s.Regular, bodyText)
		}
	}
	cell(cacheRate(c.Counts), "缓存读取  "+breakdown(c.Read, c.Missing&usage.NoRead != 0, number), s.Regular, bodyText)
	if speed == nil {
		sum()
	}
	cell(costText(c.Cost), costHint(c.Cost), s.Medium, bodyText)
	ui.Row().Style(row, cells[0].width(), s.PaddingLeft(7)).Children(func() {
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
				if state := data.Get(); state != nil {
					v.emptyReport(state, v.tabs[page])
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
		tableHeader(label, k.live, func() bool {
			state := data.Get()
			return state != nil && state.rates != nil && state.rates.Current().RequestSamples() > 0
		})
		tab := v.tabs[page]
		ui.ScrollView().Label(label+"列表").ScrollbarStyle(scrollBar).Style(scrollArea, scrollInset, s.PaddingBottom(15)).TrackScroll(tab.scroll).Children(func() {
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
				separate := page == models && state.totals.System.Total() > 0
				if separate {
					label = "用户合计"
				}
				ui.Row().Style(tableStyle, s.Height(52), s.Hover(s.Background(paper))).Children(func() {
					word(label, 13, s.Semibold, ink).Style(equal)
					tableCounts(state.totals.Totals, state.totals.Total(), bodyText, total)
					ui.Box().Style(s.Width(13))
				})
				if separate {
					systemSummary(state.totals, tab.systemOpen)
				}
			})
		})
	})
}

// The approval subtotal has no share of user usage. Keep it after the
// denominator and outside the sortable, filterable list of models.
func systemSummary(r usage.Report, open *ui.Signal[bool]) {
	c := r.System
	reveal := false
	card := ui.Column().Label("系统后台明细").Style(s.MarginTop(10), s.NoShrink(true), s.Background(canvas), s.Radius(10))
	card.Children(func() {
		ui.DynamicOn(open.Get, func(expanded bool) {
			label, arrow := "展开系统后台", chevron
			if expanded {
				label, arrow = "收起系统后台", expandedIcon
			}
			ui.ButtonBase().Label(label).Style(row, s.Height(46), s.Gap(10), s.PaddingX(12), s.Radius(10),
				s.TextColor(muted), s.Hover(s.Background(ink.Alpha(.035)))).OnClick(func() {
				reveal = !expanded
				open.Set(!expanded)
			}).Children(func() {
				icon(reviewIcon, 18)
				word("系统后台", 13, s.Medium, bodyText)
				word("Codex 自动审批", 12, s.Regular, muted)
				ui.Spacer()
				word("未计入合计", 12, s.Regular, muted)
				word(breakdown(c.Total(), c.Partial, number)+" tok", 13, s.Semibold, bodyText).Style(num)
				icon(arrow, 13)
			})
			if !expanded {
				return
			}
			ui.Box().Style(line, s.MarginX(14))
			ui.Row().Style(row, s.Padding(13, 14, 15, 14)).Children(func() {
				for _, item := range []struct{ label, value string }{
					{"审批模型", usage.AutoReviewModel},
					{"输入", number(c.Input)},
					{"输出", breakdown(c.Output, c.Partial, number)},
					{"缓存命中率", cacheRate(c.Counts)},
					{"含系统后台的总量", breakdown(r.Total()+c.Total(), r.Partial || c.Partial, number)},
				} {
					ui.Column().Style(equal, s.Gap(4)).Children(func() {
						word(item.label, 11, s.Regular, muted)
						word(item.value, 13, s.Medium, bodyText).Style(num).Tooltip(item.value)
					})
				}
			})
			if reveal {
				reveal = false
				card.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
			}
		})
	})
}

type rankItem struct {
	id, name string
	count    usage.Totals
	speed    usage.Rate
	total    int64
	live     bool
}

func (tab *reportTab) rankingRows(page int, state *statsReport) []rankItem {
	r, o, rates := state.totals, state.options, state.rates
	items := []rankItem{}
	if page == models {
		for name, c := range r.ByModel {
			it := rankItem{id: name, name: name, count: c, total: r.Total(), live: rates != nil}
			if rates != nil {
				speed := rates.ByModel[name]
				it.speed = speed
			}
			items = append(items, it)
		}
	} else {
		for p, c := range r.ByProject {
			it := rankItem{id: p.ID, name: o.nameByID[p.ID], count: c, total: r.Total(), live: rates != nil}
			if rates != nil {
				speed := rates.ByProject[p]
				it.speed = speed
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
