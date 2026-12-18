package desktop

import (
	"fmt"
	"sort"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/monitor"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

const livePeriod = 3

var intervals = []usage.Interval{usage.Today, usage.Week, usage.Month, usage.Today}

type choices struct {
	models, projects   []string
	idByName, nameByID map[string]string
}

func options(d *monitor.Snapshot) choices {
	o := choices{idByName: map[string]string{}, nameByID: map[string]string{}}
	models := map[string]bool{}
	projects := map[usage.Project]bool{}
	counts := map[string]int{}
	add := func(model string, project usage.Project) {
		if !models[model] {
			models[model] = true
			o.models = append(o.models, model)
		}
		if !projects[project] {
			projects[project] = true
			counts[project.Name]++
		}
	}
	for _, b := range d.Rows {
		add(b.Model, b.Project)
	}
	now := d.Now()
	start := usage.TrendStart(now).UnixMilli()
	for _, m := range d.Recent {
		if m.MessageTokens > 0 && m.At >= start && m.At <= now.UnixMilli() && !usage.IsSystemReview(m.Tool, m.Model) {
			add(m.Model, m.Project)
		}
	}
	for p := range projects {
		name := p.Name
		if counts[name] > 1 || name == "全部项目" {
			name += " " + localTag(p.ID)
		}
		o.projects = append(o.projects, name)
		o.idByName[name], o.nameByID[p.ID] = p.ID, name
	}
	sort.Strings(o.models)
	sort.Strings(o.projects)
	o.models = append([]string{"全部模型"}, o.models...)
	o.projects = append([]string{"全部项目"}, o.projects...)
	return o
}

func dateRange(t time.Time, day usage.Interval) string {
	if day == usage.Today {
		return t.Format("1月2日")
	}
	a := t.AddDate(0, 0, 1-int(day))
	if a.Year() != t.Year() {
		return a.Format("2006.01.02") + " – " + t.Format("2006.01.02")
	}
	return a.Format("1月2日") + " – " + t.Format("1月2日")
}

// The title and table use the same filtered snapshot on every refresh.
type statsReport struct {
	snapshot *monitor.Snapshot
	options  choices
	filter   usage.Filter
	totals   usage.Report
	rates    *usage.Rates
}

func (v *view) report(tab *reportTab) *statsReport {
	d := v.current()
	if d == nil {
		return nil
	}
	f := tab.filter.Get()
	period := tab.period.Get()
	f.Days = intervals[period]
	result := filteredReport(d, f, period == livePeriod)
	result.options = options(d)
	return result
}

func filteredReport(d *monitor.Snapshot, f usage.Filter, live bool) *statsReport {
	r := f.Report(d.Rows, d.Now())
	result := &statsReport{snapshot: d, filter: f, totals: r}
	if !live {
		return result
	}

	recent := f.Rates(d.Recent, d.Now())
	// A live window can cross midnight before the first record of today.
	// Keep yesterday's active rows visible, without adding to today's totals.
	for k := range recent.ByModel {
		if _, ok := r.ByModel[k]; !ok {
			r.ByModel[k] = usage.Totals{}
		}
	}
	for k := range recent.ByProject {
		if _, ok := r.ByProject[k]; !ok {
			r.ByProject[k] = usage.Totals{}
		}
	}
	result.rates = &recent
	return result
}

func (v *view) statsPage(page int) {
	tab := v.tabs[page]
	data := ui.NewMemo(func() *statsReport { return v.report(tab) })
	mode, pref := tab.history, tab.pref
	aliases := ui.NewSignal(false)
	prices := ui.NewSignal(false)
	if page == projects {
		v.aliasEditor(aliases)
	} else if page == models {
		v.priceEditor(prices)
	}
	size := ui.Current().Size()
	compact := func() bool { return size.Get().Height < 675 }
	ui.Row().Style(row, s.NoShrink(true), s.Height(108), s.When(compact, s.Height(92))).Children(func() {
		ui.Dynamic(func() {
			state := data.Get()
			if state == nil {
				return
			}
			d, f, report, rates := state.snapshot, state.filter, state.totals, state.rates
			if page == trends && rates != nil {
				speedHeader(state, tab)
				return
			}
			dates := dateRange(d.Now(), f.Days)
			if rates != nil {
				dates = "生成速度与今日累计用量"
			}
			if page != trends {
				label := fmt.Sprintf("%d 个模型", len(report.ByModel))
				if page == projects {
					label = fmt.Sprintf("%d 个项目", len(report.ByProject))
				}
				ui.Column().Style(grow, s.Gap(7)).Children(func() {
					word(sections[page], 24, s.Semibold, ink)
					word(label+"     ·     "+dates, 12, s.Regular, muted)
				})
				if page == projects && len(d.Aliases) > 0 {
					action("项目别名", editIcon, soft, func() { aliases.Set(true) })
				} else if page == models {
					action("模型定价", editIcon, soft, func() { prices.Set(true) })
				}
				return
			}
			m := mode.Get()
			value := number(m.value(report.Totals))
			if len(report.ByTool) == 0 {
				value = "—"
			} else if m == costView {
				value = costText(report.Cost)
			} else if m == readView {
				value = breakdown(report.Read, report.Missing&usage.NoRead != 0, number)
			}
			ui.Column().Style(grow, s.Gap(4)).Children(func() {
				ui.Row().Style(row, s.Gap(9)).Children(func() {
					word(m.title(), 14, s.Medium, bodyText)
					if m == totalView {
						info := ui.Box().Style(s.TextColor(axis))
						readingTip(info, "", "输入与输出之和，包含缓存读取和推理用量")
						info.Children(func() { icon(infoIcon, 14) })
					} else {
						action("返回总量", nil, quiet, func() { mode.Set(totalView) }).Style(s.Height(19), s.FontSize(11), s.TextColor(m.color()))
					}
					ui.Box().Style(s.Width(1), s.Height(12), s.Background(edge), s.MarginX(3))
					word(dates, 12, s.Regular, muted)
				})
				reading := word(value, 38, s.Semibold, ink).Style(s.LetterSpacing(-1.6), s.When(compact, s.FontSize(33)))
				hint := ""
				if m == totalView {
					hint = systemHint(report.System)
				}
				if m == costView {
					readingTip(reading, "", costHint(report.Cost))
				} else {
					readingTip(reading, value+" tokens", hint)
				}
			})
		})
		tab.controls(data)
	})
	if page != trends {
		v.rankings(page, data)
		return
	}
	ui.Dynamic(func() {
		state := data.Get()
		if state == nil {
			ui.Text("正在打开本地索引…").Style(caption)
			return
		}
		d, f, r, rates := state.snapshot, state.filter, state.totals, state.rates
		// A message can arrive before today's first token usage record.
		if len(r.ByTool) == 0 && (rates == nil || !hasGeneration(rates)) {
			v.emptyReport(d, tab)
			return
		}
		metric := mode
		if rates != nil {
			metric = tab.liveMode
		}
		m := metric.Get()
		ui.Row().Style(s.Grow(1), s.MinHeight(140), s.Gap(30), s.When(compact, s.Gap(22))).Children(func() {
			ui.Column().Style(equal, s.Height(s.Fill)).Children(func() {
				if rates != nil {
					liveTrend(state, pref.Get(), m, func() { tab.liveMode.Set(totalView) })
				} else {
					trend(r, f.Days, d.Now(), m)
				}
			})
			metrics(r, metric, rates != nil)
		})
		ui.Box().Style(s.Height(26), s.When(compact, s.Height(16)), s.NoShrink(true))
		ui.Box().Style(line)
		// A tool toggle filters the chart, never the list of choices or
		// its denominator. Keep model, project and date constraints.
		if f.Tool != "" {
			base := f
			base.Tool = ""
			all := filteredReport(d, base, rates != nil)
			r, rates = all.totals, all.rates
		}
		v.toolsTable(d, r, f, compact, rates, state.totals.Cost)
	})
}

func coverage(snap *monitor.Snapshot, r usage.Report, filter usage.Tool) string {
	if r.Partial {
		return "部分响应的输出尚未确认，当前显示已知用量。"
	}
	for _, t := range usage.Tools {
		src := snap.Sources[t]
		if filter != "" && t != filter || !src.Authorized {
			continue
		}
		if src.Busy {
			return "正在导入历史记录，当前显示已完成的部分。"
		}
		if !src.Enabled {
			return "已暂停的来源保留历史数据，不再新增用量。"
		}
		if src.Missing || src.Failed || src.Skipped > 0 || src.Issues > 0 || src.LastEvent == 0 {
			return "部分来源缺少可核算记录，合计仅包含已确认的用量。"
		}
	}
	return ""
}

func (v *view) emptyReport(d *monitor.Snapshot, tab *reportTab) {
	if tab.filter.Get() == (usage.Filter{}) {
		v.empty(d)
		return
	}
	ui.Column().Style(centered, s.Grow(1), s.Gap(12)).Children(func() {
		word("当前筛选条件下没有记录", 16, s.Semibold, ink)
		ui.Text("可以切换时间范围，或清除本页筛选。").Style(caption)
		action("清除筛选", closeIcon, soft, tab.clearFilter)
	})
}

func (v *view) empty(snap *monitor.Snapshot) {
	title, body := "查看生成速度与用量趋势", "选择本机数据来源，或先用示例数据体验统计面板。"
	if snap.HasSources() {
		title, body = "当前范围没有记录", "可在数据来源中检查本地日志和用量字段。"
	}
	for _, src := range snap.Sources {
		if src.Busy {
			title, body = "正在读取本地日志", "首次导入可能需要一些时间，可以关闭窗口让应用继续统计。"
			if src.NeedsRegroup {
				title, body = "正在整理项目与会话", "正在按项目整理会话和问答，完成后会自动显示统计。"
				break
			}
		}
	}
	ui.Column().Style(centered, s.Gap(15), s.Padding(24), s.Height(317)).Children(func() {
		ui.Box().Style(centered, s.Width(48), s.Height(48), s.Radius(13), s.Background(tint), s.TextColor(accent)).Children(func() { icon(chartIcon, 24) })
		word(title, 17, s.Semibold, ink)
		ui.Text(body).Style(caption)
		ui.Row().Style(row).Children(func() {
			if !snap.HasSources() {
				action("查看示例", eyeIcon, soft, v.sample)
			}
			action("管理来源", arrowIcon, strong, func() { v.navigate(sources) })
		})
	})
}

func cacheRate(c usage.Counts) string {
	if c.Missing&usage.NoRead != 0 {
		return "—"
	}
	return percent(c.Read, c.Input)
}

func breakdown(n int64, missing bool, format func(int64) string) string {
	if missing {
		if n == 0 {
			return "—"
		}
		return "≥" + format(n)
	}
	return format(n)
}

func metrics(r usage.Report, mode *ui.Signal[measure], live bool) {
	size := ui.Current().Size()
	compact := func() bool { return size.Get().Height < 675 }
	waiting := live && len(r.ByTool) == 0
	detail := func(label string, n int64, missing usage.Missing) string {
		if waiting {
			return label + "  —"
		}
		return label + "  " + breakdown(n, r.Missing&missing != 0, short)
	}
	ui.Column().Style(s.Width(276), s.When(func() bool { return size.Get().Width < 950 }, s.Width(245)),
		s.Height(s.Fill), s.Padding(5), s.Radius(16), s.Background(canvas), s.NoShrink(true)).Children(func() {
		for i, stat := range []struct {
			key                       measure
			label, value, detail, tip string
			ic                        *ui.SVG
		}{
			{costView, "预估费用", cardCost(r.Cost), "", costHint(r.Cost), costIcon},
			{inputView, "输入", short(r.Input), detail("缓存写入", r.Write, usage.NoWrite), "输入 " + number(r.Input), inIcon},
			{outputView, "输出", breakdown(r.Output, r.Partial, short), detail("其中推理", r.Reason, usage.NoReason), "输出 " + breakdown(r.Output, r.Partial, number), outIcon},
			{readView, "缓存命中率", cacheRate(r.Counts), detail("缓存读取", r.Read, usage.NoRead), "缓存读取量 ÷ 输入量，缺少明细时不计算比例", cacheIcon},
		} {
			if i > 0 {
				ui.Box().Style(line, s.MarginX(15))
			}
			on := func() bool { return !waiting && mode.Get() == stat.key }
			hint := stat.tip + " · 查看" + stat.key.title() + "趋势"
			if live {
				hint = stat.tip + " · 查看今日累计" + stat.key.title()
			}
			disabled := waiting
			if stat.key == costView {
				disabled = waiting || r.Cost.Priced == 0 || r.Cost.Overflow
				hint = stat.tip
				if !disabled {
					hint += "\n点击查看费用趋势。"
				}
			}
			if waiting {
				stat.value = "—"
				hint = "已收到回复计时，等待今日用量记录。"
			}
			b := ui.ButtonBase().Style(equal, s.MinHeight(0), s.Align(s.Center), s.Justify(s.Start), s.PaddingX(13), s.Gap(6), s.Radius(12),
				s.Hover(s.Background(ink.Alpha(.04))), s.When(on, s.Background(stat.key.color().Alpha(.09))), s.Disabled(s.Opacity(1))).
				Label("查看" + stat.key.title() + "趋势").Tooltip(hint).Disabled(disabled)
			if !disabled {
				b.OnClick(func() { mode.Set(stat.key) })
			}
			b.Children(func() {
				ui.Column().Style(equal, s.Gap(1)).Children(func() {
					ui.Row().Style(row, s.Gap(4), s.TextColor(muted)).Children(func() {
						icon(stat.ic, 13)
						label := stat.label
						if live && stat.key != readView {
							label = "今日" + label
						}
						word(label, 11, s.Medium, bodyText)
					})
					word(stat.value, 20, s.Semibold, ink).Style(num, s.LetterSpacing(-.5), s.When(compact, s.FontSize(17)))
				})
				ui.Column().Style(s.Width(102), s.Align(s.End), s.Gap(2)).Children(func() {
					switch stat.key {
					case readView:
						cacheRing(r.Counts, stat.key.color(), compact)
					case costView:
						if !disabled {
							sparkline(r, stat.key).Style(s.Height(32))
						}
					default:
						sparkline(r, stat.key).Style(s.Height(26), s.When(compact, s.Height(21)))
					}
					if stat.detail != "" {
						word(stat.detail, 11, s.Regular, muted).Style(num)
					}
				})
			})
		}
	})
}

func (v *view) toolsTable(d *monitor.Snapshot, r usage.Report, f usage.Filter, compact func() bool, rates *usage.Rates, selectedCost usage.Estimate) {
	ui.Column().Style(s.NoShrink(true), s.Padding(21, 0, 22, 0), s.When(compact, s.Padding(14, 0, 13, 0))).Children(func() {
		ui.Row().Style(row, s.Height(26), s.MarginBottom(12), s.When(compact, s.MarginBottom(7))).Children(func() {
			if rates != nil {
				ui.Text("工具明细").Style(section)
				if f.Tool != "" {
					word(f.Tool.Name(), 12, s.Regular, muted)
				}
			} else {
				ui.Text("工具分布").Style(section)
				if f.Tool != "" {
					word(f.Tool.Name(), 12, s.Regular, muted)
				}
			}
			ui.Box().Style(s.Width(1), s.Height(12), s.Background(edge), s.MarginX(5))
			label := "预估费用"
			if rates != nil {
				label = "今日预估费用"
			}
			costSummary(label, selectedCost)
			ui.Spacer()
			if f.Tool != "" {
				action("显示全部工具", closeIcon, quiet, func() { f.Tool = ""; v.tabs[trends].setFilter(f) }).Style(s.TextColor(accent), s.FontSize(12), s.Height(26))
			}
			if msg := coverage(d, r, ""); msg != "" {
				a := ui.ButtonBase().Label("查看来源").Tooltip(msg).Style(row, s.Gap(6), s.Radius(6), s.PaddingX(5), s.Height(26),
					s.Hover(s.Background(field)), s.TextColor(muted)).OnClick(func() { v.navigate(sources) })
				a.Children(func() {
					dot(amber, 6)
					word(compactNote(d, r, ""), 12, s.Regular, muted)
					word("查看来源", 12, s.Medium, accent)
				})
			}
		})
		tableHeader("工具", rates != nil, func() bool { return rates != nil && rates.Current().RequestSamples() > 0 })
		for _, t := range toolsByUsage(r.ByTool) {
			c, ok := r.ByTool[t]
			src := d.Sources[t]
			var speed *usage.Rate
			if rates != nil {
				cur := rates.ByTool[t]
				speed = &cur
			}
			available := ok || speed != nil && (speed.Responses > 0 || speed.Timed > 0)
			selected := f.Tool == t
			var b ui.Element
			if available || selected {
				hint := "在上方图表查看 " + t.Name()
				if selected {
					hint = "取消工具筛选"
				}
				b = ui.ButtonBase().Label("查看 " + t.Name()).Tooltip(hint).OnClick(func() {
					next := f
					if selected {
						next.Tool = ""
					} else {
						next.Tool = t
					}
					v.tabs[trends].setFilter(next)
				})
			} else {
				b = ui.Row()
			}
			b.Style(tableStyle, s.Height(55), s.When(compact, s.Height(46)))
			if !available && !selected {
				b.Style(s.Hover(s.Background(paper))).Tooltip("当前范围暂无可查看的记录")
			}
			if selected {
				b.Style(s.Background(tint), s.TextColor(accent), s.Hover(s.Background(tint)))
			}
			b.Children(func() {
				ui.Row().Style(row, equal, s.Gap(8)).Children(func() { toolIcon(t, 30); word(t.Name(), 14, s.Medium, ink) })
				if available {
					tableCounts(c, r.Total(), toolColor(t), speed)
				} else {
					status := "暂无记录"
					if !src.Authorized || src.Missing || src.Failed || !src.Enabled {
						status, _ = statusOf(src)
					}
					emptyCells(status, rates != nil)
				}
				if selected {
					icon(checkIcon, 13)
				} else if available {
					icon(settingsIcon, 13)
				} else {
					ui.Box().Style(s.Width(13))
				}
			})
		}
	})
}

func compactNote(snap *monitor.Snapshot, r usage.Report, f usage.Tool) string {
	for _, t := range usage.Tools {
		if f != "" && t != f {
			continue
		}
		src := snap.Sources[t]
		if !src.Authorized {
			continue
		}
		if src.Busy {
			return t.Name() + " 正在导入"
		}
		if !src.Enabled {
			return t.Name() + " 已暂停"
		}
		if src.Missing || src.Failed || src.Skipped > 0 || src.Issues > 0 || src.LastEvent == 0 {
			return t.Name() + " 数据不完整"
		}
	}
	if r.Partial {
		return "部分输出待确认"
	}
	return "部分数据"
}
