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
		if m.MessageTokens > 0 && m.At >= start && m.At <= now.UnixMilli() {
			add(m.Model, m.Project)
		}
	}
	for p := range projects {
		name := p.Name
		if counts[name] > 1 || name == "全部项目" {
			name += " · " + p.ID[:min(5, len(p.ID))]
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

func (v *view) filter(o choices) usage.Filter {
	f := usage.Filter{Days: intervals[v.period.Get()]}
	for _, t := range usage.Tools {
		if v.tool.Get() == t.Name() {
			f.Tool = t
		}
	}
	if v.model.Get() != "全部模型" {
		f.Model = v.model.Get()
	}
	f.Project = o.idByName[v.project.Get()]
	if v.project.Get() != "全部项目" && f.Project == "" {
		f.Project = "absent"
	}
	return f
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

func (v *view) controls(mode *ui.Signal[measure]) {
	ui.Row().Style(row, s.Gap(10)).Children(func() {
		ui.Row().Style(row, s.Background(field), s.Padding(3), s.Radius(10), s.Gap(1), s.NoShrink(true)).Label("时间范围").Children(func() {
			for _, i := range []int{livePeriod, 0, 1, 2} {
				label := []string{"今日", "近 7 天", "近 30 天", "实时"}[i]
				selected := func() bool { return v.period.Get() == i }
				b := ui.ButtonBase().Label(label).Style(s.Height(28), s.PaddingX(13), s.Radius(7), s.TextColor(muted), s.Hover(s.TextColor(ink)),
					s.When(selected, s.Background(paper), lift, s.TextColor(ink))).OnClick(func() { mode.Set(totalView); v.period.Set(i) })
				b.Children(func() { ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(s.Medium)) })
			}
		})
		open := ui.NewSignal(false)
		filters := func() []string {
			var names []string
			if t := v.tool.Get(); t != "全部工具" {
				names = append(names, t)
			}
			if m := v.model.Get(); m != "全部模型" {
				names = append(names, m)
			}
			if n := v.project.Get(); n != "全部项目" {
				names = append(names, n)
			}
			return names
		}
		ui.Row().Style(row, s.Gap(2)).Children(func() {
			anchor := ui.ButtonBase().Label("筛选").Style(soft, s.Height(33), s.MaxWidth(168), s.When(open.Get, s.Background(field)),
				s.When(func() bool { return len(filters()) > 0 }, s.Background(tint), s.TextColor(accent), s.BorderColor(flame.Alpha(.17)))).
				OnClick(func() { open.Set(!open.Peek()) })
			anchor.Children(func() {
				icon(settingsIcon, 16)
				ui.Text(func() string {
					a := filters()
					if len(a) == 0 {
						return "筛选"
					}
					if len(a) > 1 {
						return fmt.Sprintf("筛选 · %d", len(a))
					}
					return a[0]
				}).Style(s.SingleLine(true), s.MinWidth(0))
			})
			ui.PopoverBase(anchor, open, func(panel ui.Element) {
				panel.Style(popStyle, s.Width(276), s.Padding(16), s.Gap(12))
				ui.Row().Style(row).Children(func() {
					word("筛选", 14, s.Semibold, ink)
					ui.Spacer()
					action("全部重置", nil, quiet, v.reset).Style(s.Height(24), s.PaddingX(3), s.FontSize(12))
				})
				attr := s.Of(s.Height(33), s.Width(s.Fill), s.Background(field), s.Radius(8), s.BorderWidth(0), s.FontSize(13))
				for _, part := range []struct {
					title string
					value *ui.Signal[string]
					list  func() []string
				}{
					{"工具", v.tool, func() []string { return []string{"全部工具", "Codex", "Claude Code", "Antigravity"} }},
					{"模型", v.model, func() []string { return options(v.current()).models }},
					{"项目", v.project, func() []string { return options(v.current()).projects }},
				} {
					ui.Column().Style(s.Gap(6)).Children(func() {
						word(part.title, 12, s.Medium, muted)
						ui.Select(part.value, part.list).Label("筛选" + part.title).Style(attr)
					})
				}
				action("完成筛选", nil, strong, func() { open.Set(false) }).Style(s.Width(s.Fill), s.MarginTop(2))
			}, ui.Placement{Align: s.End, Offset: 7})
			ui.Show(func() bool { return len(filters()) > 0 }, func() { iconAction("重置", closeIcon, v.reset).Style(s.Width(24)) })
		})
	})
}

// The title and table use the same filtered snapshot on every refresh.
type statsReport struct {
	snapshot *monitor.Snapshot
	options  choices
	filter   usage.Filter
	totals   usage.Report
	rates    *usage.Rates
}

func (v *view) report() *statsReport {
	d := v.current()
	if d == nil {
		return nil
	}
	o := options(d)
	f := v.filter(o)
	r := f.Report(d.Rows, d.Time)
	result := &statsReport{snapshot: d, options: o, filter: f, totals: r}
	if v.period.Get() != livePeriod {
		return result
	}

	recent := f.Rates(d.Recent, d.Now())
	// A live window can cross midnight before the first record of today.
	// Keep yesterday's active rows visible, without adding to today's totals.
	for k := range recent.ByModel {
		if _, ok := r.ByModel[k]; !ok {
			r.ByModel[k] = usage.Counts{}
		}
	}
	for k := range recent.ByProject {
		if _, ok := r.ByProject[k]; !ok {
			r.ByProject[k] = usage.Counts{}
		}
	}
	result.rates = &recent
	return result
}

func (v *view) statsPage(page int) {
	data := ui.NewMemo(v.report)
	mode := ui.NewSignal(totalView)
	pref := ui.NewSignal(automatic)
	// Choose the initial metric once for this filter. A new timed message
	// can fill a gap without taking over a consumption chart mid-read.
	if page == trends {
		type chartContext struct {
			filter    usage.Filter
			available bool
		}
		ui.Watch(func() chartContext {
			state := data.Get()
			if state == nil || state.rates == nil {
				return chartContext{}
			}
			return chartContext{state.filter, anySpeeds(state.rates)}
		}, func(k, prev chartContext) {
			if !k.available {
				pref.Set(automatic)
				return
			}
			pref.Set(chartSpeed(data.Peek().rates, automatic))
		})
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
				speedHeader(rates, tracking(d, f.Tool), pref)
				return
			}
			dates := dateRange(d.Time, f.Days)
			if rates != nil {
				dates = "本分钟生成速度、消耗量与今日用量"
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
					action("项目别名", editIcon, soft, func() { v.editing.Set("pick") })
				}
				return
			}
			m := mode.Get()
			value := number(m.value(report.Counts))
			if len(report.ByTool) == 0 {
				value = "—"
			} else if m == readView {
				value = breakdown(report.Read, report.Missing&usage.NoRead != 0, number)
			}
			ui.Column().Style(grow, s.Gap(4)).Children(func() {
				ui.Row().Style(row, s.Gap(9)).Children(func() {
					word(m.title(), 14, s.Medium, bodyText)
					if m == totalView {
						ui.Box().Style(s.TextColor(axis)).Tooltip("输入与输出之和，包含缓存读取和推理用量").Children(func() { icon(infoIcon, 14) })
					} else {
						action("返回总量", nil, quiet, func() { mode.Set(totalView) }).Style(s.Height(19), s.FontSize(11), s.TextColor(m.color()))
					}
					ui.Box().Style(s.Width(1), s.Height(12), s.Background(edge), s.MarginX(3))
					word(dates, 12, s.Regular, muted)
				})
				word(value, 38, s.Semibold, ink).Style(s.LetterSpacing(-1.6), s.When(compact, s.FontSize(33))).Tooltip(value + " tokens")
			})
		})
		v.controls(mode)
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
		if len(r.ByTool) == 0 && (rates == nil || !anySpeeds(rates)) {
			v.empty(d)
			return
		}
		m := mode.Get()
		ui.Row().Style(s.Grow(1), s.MinHeight(140), s.Gap(30), s.When(compact, s.Gap(22))).Children(func() {
			ui.Column().Style(equal, s.Height(s.Fill)).Children(func() {
				if rates != nil {
					speedTrend(rates, pref.Get(), r, d, tracking(d, f.Tool))
				} else {
					trend(r, f.Days, d.Time, m)
				}
			})
			v.metrics(r, mode, rates != nil)
		})
		ui.Box().Style(s.Height(26), s.When(compact, s.Height(16)), s.NoShrink(true))
		ui.Box().Style(line)
		v.toolsTable(d, r, f, compact, rates)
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

func (v *view) empty(snap *monitor.Snapshot) {
	title, body := "暂无可统计的记录", "开启本机数据来源后，这里会显示用量趋势和分布。"
	if snap.HasSources() {
		title, body = "当前范围没有记录", "可在数据来源中检查本地日志和用量字段。"
	}
	for _, src := range snap.Sources {
		if src.Busy {
			title, body = "正在读取本地日志", "首次导入可能需要一些时间，可以关闭窗口让应用继续统计。"
			if src.NeedsRegroup {
				title, body = "正在整理 Codex 会话", "正在把后台任务归入对应问答。整理完成后会自动显示统计。"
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

func (v *view) metrics(r usage.Report, mode *ui.Signal[measure], live bool) {
	size := ui.Current().Size()
	compact := func() bool { return size.Get().Height < 675 }
	ui.Column().Style(s.Width(276), s.When(func() bool { return size.Get().Width < 950 }, s.Width(245)),
		s.Height(s.Fill), s.Padding(5), s.Radius(16), s.Background(canvas), s.NoShrink(true)).Children(func() {
		for i, stat := range []struct {
			key                       measure
			label, value, detail, tip string
			ic                        *ui.SVG
		}{
			{inputView, "输入", short(r.Input), "缓存写入  " + breakdown(r.Write, r.Missing&usage.NoWrite != 0, short), "输入 " + number(r.Input), inIcon},
			{outputView, "输出", short(r.Output), "其中推理  " + breakdown(r.Reason, r.Missing&usage.NoReason != 0, short), "输出 " + number(r.Output), outIcon},
			{readView, "缓存命中率", cacheRate(r.Counts), "缓存读取  " + breakdown(r.Read, r.Missing&usage.NoRead != 0, short), "缓存读取量 ÷ 输入量，缺少明细时不计算比例", cacheIcon},
		} {
			if i > 0 {
				ui.Box().Style(line, s.MarginX(15))
			}
			on := func() bool { return !live && mode.Get() == stat.key }
			b := ui.ButtonBase().Style(equal, s.MinHeight(0), s.Align(s.Center), s.Justify(s.Start), s.PaddingX(15), s.Gap(13), s.Radius(12),
				s.Hover(s.Background(ink.Alpha(.04))), s.When(on, s.Background(stat.key.color().Alpha(.09)))).
				Label("查看" + stat.key.title() + "趋势").Tooltip(stat.tip + " · 点击切换趋势图").
				OnClick(func() {
					if live {
						v.period.Set(0)
						mode.Set(stat.key)
					} else if mode.Peek() == stat.key {
						mode.Set(totalView)
					} else {
						mode.Set(stat.key)
					}
				})
			b.Children(func() {
				ui.Column().Style(grow, s.Gap(4)).Children(func() {
					ui.Row().Style(row, s.Gap(5), s.TextColor(muted)).Children(func() {
						icon(stat.ic, 14)
						label := stat.label
						if live && stat.key != readView {
							label = "今日" + label
						}
						word(label, 12, s.Medium, bodyText)
					})
					ui.Row().Style(row, s.Gap(8)).Children(func() {
						word(stat.value, 22, s.Semibold, ink).Style(s.LetterSpacing(-.65), s.When(compact, s.FontSize(19)))
					})
					word(stat.detail, 11, s.Regular, muted)
				})
				if stat.key == readView {
					cacheRing(r.Counts, stat.key.color(), compact)
				} else {
					sparkline(r, stat.key)
				}
			})
		}
	})
}

func (v *view) toolsTable(d *monitor.Snapshot, r usage.Report, f usage.Filter, compact func() bool, rates *usage.Rates) {
	ui.Column().Style(s.NoShrink(true), s.Padding(21, 0, 22, 0), s.When(compact, s.Padding(14, 0, 13, 0))).Children(func() {
		ui.Row().Style(row, s.Height(26), s.MarginBottom(12), s.When(compact, s.MarginBottom(7))).Children(func() {
			if rates != nil {
				ui.Text("工具明细").Style(section)
				ui.Box().Style(s.Width(1), s.Height(12), s.Background(edge), s.MarginX(5))
				word("今日用量", 12, s.Regular, muted)
				word(number(r.Total()), 13, s.Semibold, bodyText).Style(num)
			} else {
				ui.Text("工具分布").Style(section)
			}
			ui.Spacer()
			if msg := coverage(d, r, f.Tool); msg != "" {
				a := ui.ButtonBase().Label("查看来源").Tooltip(msg).Style(row, s.Gap(6), s.Radius(6), s.PaddingX(5), s.Height(26),
					s.Hover(s.Background(field)), s.TextColor(muted)).OnClick(func() { v.navigate(sources) })
				a.Children(func() { dot(amber, 6); word(compactNote(d, r, f.Tool), 12, s.Regular, muted); icon(chevron, 12) })
			}
		})
		tableHeader("工具", rates != nil)
		for _, t := range usage.Tools {
			c, ok := r.ByTool[t]
			src := d.Sources[t]
			if f.Tool != "" && t != f.Tool {
				continue
			}
			b := ui.ButtonBase().Label("查看 "+t.Name()).Style(tableStyle, s.Height(55), s.When(compact, s.Height(46))).OnClick(func() {
				if !src.Authorized {
					v.navigate(sources)
					return
				}
				if v.tool.Peek() == t.Name() {
					v.tool.Set("全部工具")
				} else {
					v.tool.Set(t.Name())
				}
			})
			b.Children(func() {
				ui.Row().Style(row, equal, s.Gap(8)).Children(func() { toolIcon(t, 30); word(t.Name(), 14, s.Medium, ink) })
				var speed *usage.Rate
				if rates != nil {
					cur := rates.ByTool[t]
					speed = &cur
				}
				if ok || speed != nil && (speed.Responses > 0 || speed.Timed > 0) {
					tableCounts(c, r.Total(), toolColor(t), speed, tracking(d, t))
				} else {
					status := "暂无记录"
					if !src.Authorized || src.Missing || src.Failed || !src.Enabled {
						status, _ = statusOf(src)
					}
					emptyCells(status)
				}
				icon(chevron, 13)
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

func (v *view) aliasEditor(snap *monitor.Snapshot) {
	ui.Column().Style(s.Padding(8, 2, 24, 2), s.Gap(12)).Children(func() {
		ui.Row().Style(row).Children(func() {
			ui.Text("项目别名").Style(section)
			ui.Spacer()
			action("完成", checkIcon, soft, func() { v.editing.Set("") })
		})
		ui.Text("相同别名的目录会合并统计。清空别名可恢复独立统计。").Style(caption)
		for _, a := range snap.Aliases {
			id := a.Project.ID
			ui.Row().Style(row, s.Height(36)).Children(func() {
				word(a.Project.Name+"  ·  "+id[:min(6, len(id))], 13, s.Medium, ink).Style(grow)
				if v.editing.Get() == id {
					save := func() {
						if len([]rune(v.aliasText.Peek())) > 48 {
							v.errorText.Set("别名最多 48 个字符")
							return
						}
						v.submit(monitor.Command{Action: monitor.Alias, ProjectID: id, Title: v.aliasText.Peek()})
						v.project.Set("全部项目")
						v.editing.Set("pick")
					}
					ui.TextInput(v.aliasText).Placeholder("项目名称").OnSubmit(save).Label("编辑别名").Style(s.Width(216))
					action("保存", nil, strong, save)
				} else {
					word(a.Title, 13, s.Medium, accent)
					action("编辑", editIcon, quiet, func() { v.aliasText.Set(a.Title); v.editing.Set(id) }).Label("编辑 " + a.Project.Name)
				}
			})
		}
	})
}
