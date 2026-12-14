package desktop

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

// A report tab owns its controls. Dates and dimensions are independent:
// live and today share the same totals, but have different plots.
type reportTab struct {
	period            *ui.Signal[int]
	filter            *ui.Signal[usage.Filter]
	history, liveMode *ui.Signal[measure]
	pref              *ui.Signal[liveChart]
	systemOpen        *ui.Signal[bool]
	scroll            *ui.ScrollState
	details           map[string]*rowDetail
	order             map[string]int
}

func newReportTab() *reportTab {
	return &reportTab{
		period:     ui.NewSignal(livePeriod),
		filter:     ui.NewSignal(usage.Filter{}),
		history:    ui.NewSignal(totalView),
		liveMode:   ui.NewSignal(totalView),
		pref:       ui.NewSignal(generation),
		systemOpen: ui.NewSignal(false),
		scroll:     ui.NewScrollState(),
		details:    make(map[string]*rowDetail),
	}
}

func (tab *reportTab) resetRows() {
	tab.scroll.ScrollTo(0, 0)
	clear(tab.details)
	tab.order = nil
}

func (tab *reportTab) setPeriod(i int) {
	if tab.period.Peek() == i {
		return
	}
	// An open row is a request to compare this item across ranges.
	// The new report drops only items without data for the new period.
	if len(tab.details) == 0 {
		tab.resetRows()
	}
	tab.period.Set(i)
}

func (tab *reportTab) setFilter(f usage.Filter) {
	f.Days = 0
	if tab.filter.Peek() == f {
		return
	}
	if len(tab.details) == 0 {
		tab.resetRows()
	}
	tab.filter.Set(f)
}

func (tab *reportTab) clearFilter() { tab.setFilter(usage.Filter{}) }

func (tab *reportTab) controls(data *ui.Memo[*statsReport]) {
	ui.Row().Style(row, s.Gap(10), s.NoShrink(true)).Children(func() {
		ui.Row().Style(row, s.Background(field), s.Padding(3), s.Radius(10), s.Gap(1), s.NoShrink(true)).Label("时间范围").Children(func() {
			for _, i := range []int{livePeriod, 0, 1, 2} {
				label := []string{"今日", "近 7 天", "近 30 天", "实时"}[i]
				selected := func() bool { return tab.period.Get() == i }
				b := ui.ButtonBase().Label(label).Style(s.Height(28), s.PaddingX(13), s.Radius(7), s.TextColor(muted), s.Hover(s.TextColor(ink)),
					s.When(selected, s.Background(paper), lift, s.TextColor(ink))).OnClick(func() { tab.setPeriod(i) })
				b.Children(func() { ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(s.Medium)) })
			}
		})
		open := ui.NewSignal(false)
		active := func() bool { return tab.filter.Get() != (usage.Filter{}) }
		// The date controls must not move when the selected name changes.
		ui.Row().Style(row, soft, s.PaddingX(0), s.Gap(0), s.Width(154), s.Height(33), s.When(open.Get, s.Background(field)),
			s.When(active, s.Background(tint), s.TextColor(accent), s.BorderColor(flame.Alpha(.17)), s.Hover(s.Background(tint)))).Children(func() {
			anchor := ui.ButtonBase().Label("筛选").Style(equal, s.Height(31), s.Gap(6), s.Radius(7), s.PaddingX(8), s.When(active, s.PaddingRight(1))).
				OnClick(func() { open.Set(!open.Peek()) })
			anchor.Children(func() {
				icon(settingsIcon, 16)
				ui.Dynamic(func() {
					f := tab.filter.Get()
					var names []string
					if f.Tool != "" {
						names = append(names, f.Tool.Name())
					}
					if f.Model != "" {
						names = append(names, f.Model)
					}
					if f.Project != "" {
						name := "已选项目"
						if r := data.Get(); r != nil && r.options.nameByID[f.Project] != "" {
							name = r.options.nameByID[f.Project]
						}
						names = append(names, name)
					}
					label := "筛选条件"
					if len(names) == 1 {
						label = names[0]
					} else if len(names) > 1 {
						label = fmt.Sprintf("筛选 · %d", len(names))
					}
					ui.Text(label).Style(s.SingleLine(true), s.MinWidth(0)).Tooltip(strings.Join(names, " · "))
				})
			})
			ui.PopoverBase(anchor, open, func(panel ui.Element) {
				r := data.Peek()
				if r != nil {
					tab.filterForm(panel, r.options, open)
				}
			}, ui.Placement{Align: s.End, Offset: 7})
			ui.Show(active, func() {
				iconAction("重置", closeIcon, tab.clearFilter).Style(s.Width(24), s.Height(25), s.MarginRight(3), s.TextColor(accent)).Tooltip("清除本页筛选")
			})
		})
	})
}

// Take a snapshot of the choices when the popover opens. Neither selecting
// an option nor a scan tick should replace the page under the pointer.
// Dismissal simply drops the draft, including a draft reset.
func (tab *reportTab) filterForm(panel ui.Element, o choices, open *ui.Signal[bool]) {
	f := tab.filter.Peek()
	tool, model, project := ui.NewSignal("全部工具"), ui.NewSignal("全部模型"), ui.NewSignal("全部项目")
	tools := []string{"全部工具"}
	for _, t := range usage.Tools {
		tools = append(tools, t.Name())
	}
	if f.Tool != "" {
		tool.Set(f.Tool.Name())
	}
	if f.Model != "" {
		model.Set(f.Model)
	}
	if name := o.nameByID[f.Project]; name != "" {
		project.Set(name)
	}
	panel.Style(popStyle, s.Width(276), s.Padding(16), s.Gap(12))
	ui.Row().Style(row).Children(func() {
		word("筛选", 14, s.Semibold, ink)
		ui.Spacer()
		action("全部重置", nil, quiet, func() {
			tool.Set("全部工具")
			model.Set("全部模型")
			project.Set("全部项目")
		}).Style(s.Height(24), s.PaddingX(3), s.FontSize(12))
	})
	attr := s.Of(s.Height(33), s.Width(s.Fill), s.Background(field), s.Radius(8), s.BorderWidth(0), s.FontSize(13))
	for _, part := range []struct {
		title string
		value *ui.Signal[string]
		list  []string
	}{
		{"工具", tool, tools}, {"模型", model, o.models}, {"项目", project, o.projects},
	} {
		ui.Column().Style(s.Gap(6)).Children(func() {
			word(part.title, 12, s.Medium, muted)
			ui.Select(part.value, func() []string { return part.list }).Label("筛选" + part.title).Style(attr)
		})
	}
	ui.Row().Style(row, s.MarginTop(2)).Children(func() {
		action("取消", nil, soft, func() { open.Set(false) }).Style(equal)
		action("应用筛选", nil, strong, func() {
			next := usage.Filter{Project: o.idByName[project.Peek()]}
			for _, t := range usage.Tools {
				if t.Name() == tool.Peek() {
					next.Tool = t
				}
			}
			if model.Peek() != "全部模型" {
				next.Model = model.Peek()
			}
			tab.setFilter(next)
			open.Set(false)
		}).Style(equal)
	})
}
