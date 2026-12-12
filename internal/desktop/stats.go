package desktop

import (
	"fmt"
	"sort"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/monitor"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

var intervals = []usage.Interval{usage.Today, usage.Week, usage.Month}

type choices struct {
	models, projects   []string
	idByName, nameByID map[string]string
}

func options(rows []usage.Bucket) choices {
	o := choices{idByName: map[string]string{}, nameByID: map[string]string{}}
	models := map[string]bool{}
	projects := map[usage.Project]bool{}
	counts := map[string]int{}
	for _, b := range rows {
		if !models[b.Model] {
			models[b.Model] = true
			o.models = append(o.models, b.Model)
		}
		if !projects[b.Project] {
			projects[b.Project] = true
			counts[b.Project.Name]++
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

func (v *view) statsPage(page int) {
	v.header(page, func() {
		ui.Dynamic(func() {
			snap := v.current()
			if snap == nil {
				return
			}
			text := "更新于 " + snap.Time.Format("15:04")
			for _, t := range usage.Tools {
				src := snap.Sources[t]
				if src.Busy {
					text = fmt.Sprintf("%s  %d / %d", t.Name(), src.Done, src.Total)
					break
				}
			}
			word(text, 12, s.Regular, muted)
			if v.preview.Get() == nil {
				iconAction("刷新", refreshIcon, v.refresh)
			}
		})
		ui.Segmented(v.period, "今日", "近 7 天", "近 30 天").Label("时间范围")
	})
	ui.Row().Style(row, s.NoShrink(true), s.Gap(10), s.Height(33)).Children(func() {
		mods := func() []string {
			if cur := v.current(); cur != nil {
				return options(cur.Rows).models
			}
			return []string{"全部模型"}
		}
		projs := func() []string {
			if cur := v.current(); cur != nil {
				return options(cur.Rows).projects
			}
			return []string{"全部项目"}
		}
		attr := s.Of(s.Height(32), s.FontSize(12), s.Radius(8), s.Background(paper), s.BorderWidth(1), s.BorderColor(faint))
		ui.Select(v.tool, []string{"全部工具", "Codex", "Claude Code", "Antigravity"}).Label("筛选工具").Style(attr, s.Width(140))
		ui.Select(v.model, mods).Label("筛选模型").Style(attr, s.Width(174))
		ui.Select(v.project, projs).Label("筛选项目").Style(attr, s.Width(162))
		ui.Show(func() bool {
			return v.model.Get() != "全部模型" || v.tool.Get() != "全部工具" || v.project.Get() != "全部项目"
		}, func() {
			action("重置", nil, quiet, v.reset).Style(s.TextColor(accent))
		})
		ui.Spacer()
		if page == projects {
			ui.Dynamic(func() {
				if d := v.current(); d != nil && len(d.Aliases) > 0 {
					action("项目别名", editIcon, soft, func() { v.editing.Set("pick") })
				}
			})
		}
	})
	ui.Box().Style(s.Height(18), s.NoShrink(true))
	ui.ScrollView().Style(s.Grow(1), s.Padding(0, 2, 22, 0), s.Gap(16)).Children(func() {
		ui.Dynamic(func() {
			snap := v.current()
			if snap == nil {
				ui.Text("正在打开本地索引…").Style(caption)
				return
			}
			if page == projects && v.editing.Get() != "" {
				v.aliasEditor(snap)
				return
			}
			o := options(snap.Rows)
			f := v.filter(o)
			r := f.Report(snap.Rows, snap.Time)
			if len(r.ByTool) == 0 {
				v.empty(snap)
				return
			}
			if msg := coverage(snap, r, f.Tool); msg != "" {
				ui.Row().Style(row, s.Padding(9, 13), s.Background(warning.Alpha(.09)), s.Radius(8), s.NoShrink(true)).Children(func() {
					dot(warning, 6)
					word(msg, 12, s.Medium, warning).Style(grow)
					action("查看来源", nil, quiet, func() { v.navigate(sources) }).Style(s.TextColor(warning), s.Height(22))
				})
			}
			metrics(r)
			if page == overview {
				trend(r, f.Days, snap.Time)
				v.toolsTable(snap, r)
			} else {
				v.rankings(page, r, o)
			}
		})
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
		title, body = "当前范围没有记录", "可调整时间和筛选条件，或检查来源是否提供了用量字段。"
	}
	for _, src := range snap.Sources {
		if src.Busy {
			title, body = "正在读取本地日志", "首次导入可能需要一些时间，可以关闭窗口让应用继续统计。"
		}
	}
	ui.Column().Style(surface, centered, s.Gap(15), s.Padding(24), s.Height(317)).Children(func() {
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

func metrics(r usage.Report) {
	type metric struct {
		label, value, detail, hint string
	}
	items := []metric{
		{"Token 总量", short(r.Total()), "输入与输出合计", number(r.Total()) + " tokens，包含缓存读取"},
		{"输入", short(r.Input), "缓存写入  " + breakdown(r.Write, r.Missing&usage.NoWrite != 0, short), "输入 " + number(r.Input) + " tokens，部分客户端未提供缓存写入明细"},
		{"输出", short(r.Output), "其中推理  " + breakdown(r.Reason, r.Missing&usage.NoReason != 0, short), "输出 " + number(r.Output) + " tokens，部分客户端未提供推理明细"},
		{"缓存命中率", cacheRate(r.Counts), "缓存读取  " + breakdown(r.Read, r.Missing&usage.NoRead != 0, short), "缓存读取量 ÷ 输入量，缺少明细时不计算比例"},
	}
	ui.Row().Style(s.Gap(12), s.NoShrink(true)).Children(func() {
		for i, m := range items {
			color := ink
			if i == 0 {
				color = accent
			}
			ui.Column().Tooltip(m.hint).Style(surface, equal, s.NoShrink(false), s.Padding(16, 17), s.Gap(6)).Children(func() {
				word(m.label, 12, s.Medium, muted)
				word(m.value, 27, s.Bold, color).Style(s.LetterSpacing(-.65))
				word(m.detail, 11, s.Regular, muted)
			})
		}
	})
}

func (v *view) toolsTable(snap *monitor.Snapshot, r usage.Report) {
	ui.Column().Style(surface, s.Padding(17, 20, 10, 20)).Children(func() {
		ui.Row().Style(row, s.PaddingBottom(9)).Children(func() {
			ui.Text("工具分布").Style(section)
			ui.Spacer()
			word("点击工具可筛选", 11, s.Regular, muted)
		})
		for _, tool := range usage.Tools {
			src := snap.Sources[tool]
			count, ok := r.ByTool[tool]
			if v.tool.Get() != "全部工具" && v.tool.Get() != tool.Name() {
				continue
			}
			name := tool.Name()
			b := ui.ButtonBase().Label("查看 "+name).Style(s.Height(47), s.PaddingX(4), s.Gap(10), s.Justify(s.Start), s.Align(s.Center),
				s.Radius(8), s.Hover(s.Background(subtle))).OnClick(func() {
				if !src.Authorized {
					v.navigate(sources)
					return
				}
				if v.tool.Peek() == name {
					v.tool.Set("全部工具")
				} else {
					v.tool.Set(name)
				}
			})
			b.Children(func() {
				toolIcon(tool, 30)
				word(name, 13, s.Semibold, ink).Style(s.Width(112))
				if !ok {
					ui.Spacer()
					txt := "暂无记录"
					if !src.Authorized || src.Missing || src.Failed {
						txt, _ = statusOf(src)
					}
					word(txt, 12, s.Regular, muted)
					return
				}
				_, color, _ := identity(tool)
				progress(count.Total(), r.Total(), color)
				word(percent(count.Total(), r.Total()), 12, s.Medium, muted).Style(s.Width(65), s.TextAlign(s.End))
				word(number(count.Total()), 13, s.Semibold, ink).Style(s.Width(128), s.TextAlign(s.End)).Tooltip(number(count.Total()))
			})
		}
	})
}

func progress(value, total int64, color s.Color) {
	ui.Box().Style(equal, s.Height(7), s.Radius(4), s.Background(subtle)).Draw(func(p *ui.Painter, r ui.Rect) {
		if value <= 0 || total <= 0 {
			return
		}
		r.W = max(3, r.W*float32(float64(value)/float64(total)))
		p.Fill(r, color, 4)
	})
}

func (v *view) rankings(page int, r usage.Report, o choices) {
	type item struct {
		name  string
		count usage.Counts
	}
	items := []item{}
	label := "模型"
	if page == models {
		for name, c := range r.ByModel {
			items = append(items, item{name, c})
		}
	} else {
		label = "项目"
		for project, c := range r.ByProject {
			items = append(items, item{o.nameByID[project.ID], c})
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].count.Total() == items[j].count.Total() {
			return items[i].name < items[j].name
		}
		return items[i].count.Total() > items[j].count.Total()
	})
	ui.Column().Style(surface, s.Padding(16, 18, 12, 18), s.Gap(3)).Children(func() {
		ui.Row().Style(row, s.Padding(0, 6, 10, 6)).Children(func() {
			word(fmt.Sprintf("%s用量  ·  %d", label, len(items)), 14, s.Semibold, ink).Style(equal)
			for _, s1 := range []string{"输入", "输出", "缓存命中率", "Token 总量"} {
				word(s1, 12, s.Medium, muted).Style(s.Width(93), s.TextAlign(s.End))
			}
		})
		ui.Box().Style(line)
		for _, item := range items {
			c := item.count
			b := ui.ButtonBase().Label("筛选 "+item.name).Style(row, s.Height(49), s.PaddingX(6), s.Radius(8), s.Hover(s.Background(subtle))).OnClick(func() {
				if page == projects {
					v.project.Set(item.name)
				} else {
					v.model.Set(item.name)
				}
				v.navigate(overview)
			})
			b.Children(func() {
				ui.Column().Style(equal, s.Gap(5)).Children(func() {
					word(item.name, 13, s.Medium, ink).Tooltip(item.name)
					ui.Row().Style(s.Align(s.Center)).Children(func() { progress(c.Total(), r.Total(), accent) })
				})
				for i, n := range []int64{c.Input, c.Output, c.Read, c.Total()} {
					txt, col, hint := short(n), muted, number(n)
					if i == 2 {
						txt = cacheRate(c)
						hint = "缓存读取  " + breakdown(c.Read, c.Missing&usage.NoRead != 0, number)
					}
					if i == 3 {
						col = ink
					}
					word(txt, 13, s.Medium, col).Style(s.Width(93), s.TextAlign(s.End)).Tooltip(hint)
				}
			})
		}
	})
}

func (v *view) aliasEditor(snap *monitor.Snapshot) {
	ui.Column().Style(surface, s.Padding(18, 22), s.Gap(12)).Children(func() {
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
