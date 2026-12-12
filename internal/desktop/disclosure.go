package desktop

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

// A disclosure is local to one row. Opening another one never collapses
// content above the pointer. Only an explicit open can reveal the chart.
type rowDetail struct {
	metric *ui.Signal[measure]
	pref   *ui.Signal[speedKind]
}

func (tab *reportTab) disclosure(page int, it rankItem, data *ui.Memo[*statsReport]) {
	ic := cubeIcon
	if page == projects {
		ic = folderIcon
	}
	open := ui.NewSignal(tab.details[it.id] != nil)
	reveal := false
	ui.DynamicOn(open.Get, func(expanded bool) {
		label, arrow := "展开 ", chevron
		if expanded {
			label, arrow = "收起 ", expandedIcon
		}
		b := ui.ButtonBase().Label(label+it.name).Style(tableStyle, s.Height(54)).OnClick(func() {
			if expanded {
				delete(tab.details, it.id)
			} else {
				tab.details[it.id] = &rowDetail{metric: ui.NewSignal(totalView), pref: ui.NewSignal(automatic)}
				reveal = true
			}
			open.Set(!expanded)
		})
		color := ink
		if expanded {
			color = accent
			b.Style(s.Background(tint), s.TextColor(accent), s.Hover(s.Background(tint)))
		}
		b.Children(func() {
			ui.Row().Style(row, equal, s.Gap(10), s.TextColor(muted)).Children(func() {
				icon(ic, 18)
				word(it.name, 13, s.Medium, color).Style(grow).Tooltip(it.name)
			})
			var speed *usage.Rate
			if it.live {
				speed = &it.speed
			}
			tableCounts(it.count, it.total, flame, speed, it.monitored)
			icon(arrow, 13)
		})
		detail := tab.details[it.id]
		if !expanded || detail == nil {
			return
		}
		card := ui.Column().Label(it.name+" 趋势明细").Style(s.Height(242), s.NoShrink(true), s.Padding(10, 16, 12, 16), s.Gap(5), s.Margin(3, 0, 8, 0), s.Background(canvas), s.Radius(10))
		card.Children(func() {
			report := ui.NewMemo(func() *statsReport {
				state := data.Get()
				if state == nil {
					return nil
				}
				f := state.filter
				if page == projects {
					f.Project = it.id
				} else {
					f.Model = it.id
				}
				return filteredReport(state.snapshot, f, it.live)
			})
			if it.live {
				rememberSpeed(report, detail.pref)
			}
			ui.Dynamic(func() {
				if r := report.Get(); r != nil {
					detail.plot(r)
				}
			})
		})
		if reveal {
			reveal = false
			card.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
		}
	})
}

func detailButton(label string, selected bool, click func()) {
	b := ui.ButtonBase().Label("明细"+label).Style(s.Height(24), s.PaddingX(10), s.Radius(6), s.TextColor(muted), s.Hover(s.TextColor(ink))).OnClick(click)
	if selected {
		b.Style(s.Background(paper), lift, s.TextColor(ink))
	}
	b.Children(func() { ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Medium)) })
}

func (detail *rowDetail) plot(r *statsReport) {
	d, f := r.snapshot, r.filter
	if r.rates != nil {
		selected := chartSpeed(r.rates, detail.pref.Get())
		ui.Row().Style(row, s.Height(26), s.NoShrink(true)).Children(func() {
			for _, kind := range []speedKind{generation, consumption} {
				if hasRates(r.rates, kind) {
					detailButton(kind.label(), kind == selected, func() { detail.pref.Set(kind) })
				}
			}
			ui.Spacer()
			if anySpeeds(r.rates) {
				word("近 15 分钟", 12, s.Regular, muted)
			}
		})
		speedTrend(r.rates, selected, r.totals, d, tracking(d, f.Tool))
		return
	}
	metric := detail.metric.Get()
	ui.Row().Style(row, s.Height(30), s.NoShrink(true)).Children(func() {
		for i, label := range []string{"总量", "输入", "输出", "缓存读取"} {
			m := measure(i)
			detailButton(label, metric == m, func() { detail.metric.Set(m) })
		}
		ui.Spacer()
		word(dateRange(d.Time, f.Days), 12, s.Regular, muted)
	})
	trend(r.totals, f.Days, d.Time, metric)
}
