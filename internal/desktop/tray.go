package desktop

import (
	"fmt"
	"math"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/monitor"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

func today(snap *monitor.Snapshot) usage.Report {
	if snap == nil {
		return usage.Report{}
	}
	return usage.Filter{Days: usage.Today}.Report(snap.Rows, snap.Now())
}

// Keep wide numbers readable in small spaces.
func glance(n int64) string {
	if n < 1000 {
		return number(n)
	}
	v := float64(n)
	unit := 0
	units := []string{"", "K", "M", "B", "T", "P", "E"}
	for v >= 999.5 && unit < len(units)-1 {
		v /= 1000
		unit++
	}
	if v >= 99.95 {
		return fmt.Sprintf("%.0f%s", math.Round(v), units[unit])
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", v), ".0") + units[unit]
}

func scopedTrayText(snap *monitor.Snapshot, focus usage.Focus) (menuSpeed, string) {
	var menu menuSpeed
	if snap == nil || !snap.HasSources() {
		return menu, "TokenDock · 请开启数据来源"
	}
	if snap.Activity == nil || len(snap.Activity.Sessions) == 0 {
		if snap.Regrouping() {
			return menu, "TokenDock · 正在整理项目与会话"
		}
		if snap.Activity != nil && snap.Activity.Total.System.Total() > 0 {
			return menu, "TokenDock · 暂无用户问答" + systemHint(snap.Activity.Total.System)
		}
		return menu, "TokenDock · 暂无可核算记录"
	}
	x := snap.Activity.Resolve(focus)
	if x.Scope == usage.Latest && x.Answer == nil {
		return menu, "TokenDock · 缺少问答标识，切换到当前会话可查看合计"
	}
	tip := "TokenDock · " + scopeNames[x.Scope]
	if x.Session != nil {
		tip += " · " + x.Session.Tool.Name()
	}
	if x.Answer != nil {
		tip += fmt.Sprintf(" · 第 %d 问", x.Number)
	}
	if x.Partial || coverage(snap, usage.Report{}, "") != "" {
		tip += "（部分数据）"
	}
	tip += "\n" + localStamp(x.Last)
	if x.Responses > 0 {
		tip += " · " + totalText(x.Metrics, number) + " tok" + backgroundHint(x.Metrics) + systemHint(x.System)
	}
	if g := generationText(x.Rate); g != "—" {
		menu.generated = g
		menu.includesWait = x.IncludesWait()
		label := "估算"
		if menu.includesWait {
			label = "估算，含首字等待"
		}
		tip += "\n" + speedTitle(x.Rate) + " " + menu.generated + " tok/s（" + label + "）"
	}
	if first := firstTokenText(x.Rate); first != "" {
		tip += "\n" + first
	}
	if x.Responses > 0 {
		menu.total = totalText(x.Metrics, glance)
		if x.Cost.Priced > 0 {
			tip += "\n预估费用 " + costText(x.Cost)
		}
	}
	return menu, tip
}

const popW, popH = 348, 374

func (v *view) panel() {
	ctx := ui.Current()
	ctx.Root().Style(s.Background(s.Transparent))
	vibrant := ctx.Vibrancy()
	c := v.scopes(true)
	ui.Column().Style(fill, s.TextColor(ink), s.Background(paper), s.When(vibrant.Get, s.Background(paper.Alpha(.52))), s.Padding(13, 18, 10, 18)).Children(func() {
		ui.Row().Style(row, s.Gap(7), s.Height(29), s.MarginBottom(11), s.NoShrink(true)).Children(func() {
			brand(20)
			word("TokenDock", 14, s.Semibold, ink).Style(s.LetterSpacing(-.45))
			ui.Spacer()
			iconAction("刷新记录", refreshIcon, func() {
				if v.send != nil {
					v.send(monitor.Command{Action: monitor.Refresh})
				}
			}).Style(s.Width(27), s.Height(27))
			v.more()
		})
		c.selector()
		ui.Dynamic(func() {
			d := v.live.Get()
			a := c.book.Get()
			if d == nil || !d.HasSources() || a == nil || len(a.Sessions) == 0 {
				ui.Column().Style(s.Grow(1), centered, s.Gap(9)).Children(func() {
					ui.Box().Style(s.Padding(7), s.TextColor(flame), s.Background(tint), s.Radius(12)).Children(func() { icon(chatIcon, 22) })
					title := "暂无可核算记录"
					hint := "在数据来源中开启本地统计"
					if d != nil && d.HasSources() {
						hint = "可在数据来源中检查日志状态"
						if d.Regrouping() {
							title, hint = "正在整理项目与会话", "完成后会自动显示统计"
						} else if a != nil && a.Total.System.Total() > 0 {
							title, hint = "暂无用户问答", "可在「模型」中查看自动审批用量"
						}
					}
					word(title, 14, s.Semibold, ink)
					word(hint, 12, s.Regular, muted)
				})
				return
			}
			x := c.selection.Get()
			ui.Row().Style(row, s.Height(50), s.NoShrink(true), s.Gap(7)).Children(func() {
				if x.Session != nil {
					toolIcon(x.Session.Tool, 24)
				}
				title := focusTitle(x, a)
				word(title, 13, s.Semibold, ink).Style(equal).Tooltip(title)
				if x.Scope == usage.Global {
					word(fmt.Sprintf("%d 个会话 · %d 次问答", len(a.Sessions), x.Questions), 11, s.Regular, muted)
				} else if c.focus.Get().Session != "" {
					c.follow()
				} else {
					word(localStamp(x.Last), 11, s.Regular, muted).Style(num)
				}
			})
			if x.Scope == usage.Latest && x.Answer == nil {
				ui.Column().Style(centered, s.Grow(1), s.Gap(13)).Children(func() {
					word("这份日志只能确认会话用量。", 13, s.Regular, muted)
					action("查看会话合计", arrowIcon, soft, func() { c.switchTo(usage.Conversation) })
				})
				return
			}
			readings(x.Metrics, true)
			ui.Box().Style(line, s.Margin(8, 0, 5, 0))
			ui.Row().Style(row, s.Height(34)).Children(func() {
				word("预估费用", 13, s.Medium, bodyText)
				ui.Spacer()
				if x.Responses == 0 {
					word("等待用量记录", 12, s.Medium, muted)
				} else {
					word(costText(x.Cost), 16, s.Semibold, ink).Style(num).Tooltip(costHint(x.Cost))
				}
			})
			vals := amountParts(x.Metrics, number)
			type entry struct{ name, val string }
			parts := []entry{{"输入", vals[0]}, {"输出", vals[2]}}
			height := 25
			if x.BackgroundTokens > 0 {
				height = 21
				parts = append(parts, entry{"其中后台", number(x.BackgroundTokens)})
			}
			for _, part := range parts {
				ui.Row().Style(row, s.Height(height)).Children(func() {
					word(part.name, 12, s.Regular, muted)
					ui.Spacer()
					word(part.val, 13, s.Medium, bodyText).Style(num)
				})
			}
			ui.Spacer()
		})
		ui.Box().Style(line, s.MarginBottom(5))
		ui.Row().Style(row, s.Height(29), s.NoShrink(true)).Children(func() {
			ui.Dynamic(func() {
				d := v.live.Get()
				if d != nil {
					hint := coverage(d, usage.Report{Partial: c.selection.Get().Partial}, "")
					if hint != "" {
						dot(amber, 6)
						action("部分数据 · 查看来源", nil, quiet, func() { v.open(sources) }).Style(s.PaddingX(2), s.FontSize(12)).Label("数据来源").Tooltip(hint)
						return
					}
				}
				action("数据来源", sourceIcon, quiet, func() { v.open(sources) }).Style(s.PaddingX(3), s.FontSize(12))
			})
			ui.Spacer()
			ui.ButtonBase().Label("打开面板").Style(quiet, s.TextColor(ink), s.Height(29), s.FontSize(12)).OnClick(func() { v.open(resumePage) }).Children(func() { ui.Text("打开面板"); icon(outIcon, 14) })
		})
	})
}

func (d *desktop) toggle() {
	if d.pop != nil {
		d.pop.Close()
		return
	}
	win := mygo.NewFlyout(mygo.FlyoutOptions{
		Tray: d.tray, Width: popW, Height: popH, Gap: 5,
		Placement: mygo.PlacementBottom, Focusable: true, Shadow: true, Popover: true,
		Content: ui.View(d.v.panel),
	})
	d.pop = win
	win.OnClosed(func() {
		if d.pop == win {
			d.pop = nil
		}
	})
}

func (d *desktop) installTray() error {
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID: "tokendock.usage", Icon: trayImage(runtime.GOOS == "darwin"), IconIsTemplate: runtime.GOOS == "darwin", ToolTip: "TokenDock",
	})
	if err != nil {
		return err
	}
	d.tray = tray
	titleItem := &mygo.MenuItem{Label: "显示 Token 速度", Type: mygo.MenuItemCheckbox, Hidden: runtime.GOOS != "darwin", Checked: !d.v.hideSpeed.Peek()}
	titleItem.Click = func(*mygo.MenuItem, *mygo.Window) { d.v.toggleSpeed() }
	menu := mygo.NewMenu([]*mygo.MenuItem{
		titleItem,
		{Label: "打开 TokenDock", Click: func(*mygo.MenuItem, *mygo.Window) { d.show(resumePage) }},
		{Label: "数据来源", Click: func(*mygo.MenuItem, *mygo.Window) { d.show(sources) }},
		{Label: "刷新记录", Click: func(*mygo.MenuItem, *mygo.Window) { d.worker.Submit(monitor.Command{Action: monitor.Refresh}) }},
		mygo.Separator(),
		{Label: "退出 TokenDock", Role: mygo.RoleQuit},
	})
	tray.OnClick(d.toggle)
	tray.OnRightClick(func() {
		if d.pop != nil {
			d.pop.Close()
		}
		titleItem.SetChecked(!d.v.hideSpeed.Peek())
		tray.SetMenu(menu)
		defer tray.SetMenu(nil)
		tray.PopUpMenu()
	})
	return nil
}
