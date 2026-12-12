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
	return usage.Filter{Days: usage.Today}.Report(snap.Rows, snap.Time)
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

func trayText(snap *monitor.Snapshot) (menuSpeed, string) {
	var menu menuSpeed
	if snap == nil || !snap.HasSources() {
		return menu, "TokenDock · 请开启数据来源"
	}
	report := today(snap)
	current := usage.Filter{}.Rates(snap.Recent, snap.Now()).Current()
	if len(report.ByTool) == 0 && current.Responses == 0 && current.Timed == 0 {
		return menu, "TokenDock · 今日暂无用量记录"
	}
	tip := "TokenDock · 今日 " + number(report.Total()) + " tokens"
	if len(report.ByTool) == 0 && current.Timed > 0 {
		tip = "TokenDock · 等待今日用量记录"
	}
	if coverage(snap, report, "") != "" {
		tip += "（部分数据）"
	}
	active := tracking(snap, "")
	if g := generation.text(current, active); g != "—" {
		menu.generated = estimate(g)
		tip += "\n生成速度 " + menu.generated + " tok/s"
	}
	if c := consumption.text(current, active); c != "—" {
		tip += "\n消耗速度 " + c + " tok/min"
		if current.Total() > 0 {
			menu.consumed = glance(current.Total())
		}
	}
	return menu, tip
}

const popW, popH = 348, 408

func (v *view) panel() {
	ctx := ui.Current()
	ctx.Root().Style(s.Background(s.Transparent))
	vibrant := ctx.Vibrancy()
	pref := ui.NewSignal(automatic)
	ui.Column().Style(fill, s.TextColor(ink), s.Background(paper), s.When(vibrant.Get, s.Background(paper.Alpha(.52))), s.Padding(14, 19, 10, 19)).Children(func() {
		ui.Row().Style(row, s.Gap(7), s.Height(29)).Children(func() {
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
		ui.Dynamic(func() {
			d := v.live.Get()
			if d == nil {
				return
			}
			r := today(d)
			rates := usage.Filter{}.Rates(d.Recent, d.Now())
			if len(r.ByTool) > 0 || anySpeeds(&rates) {
				speedHeader(&rates, tracking(d, ""), pref, true)
				if anySpeeds(&rates) {
					miniRates(&rates, chartSpeed(&rates, pref.Get()))
				} else {
					dayBars(r, d.Time.Hour())
				}
				ui.Row().Style(row, s.Height(24), s.MarginTop(12)).Children(func() {
					word("今日用量", 13, s.Medium, bodyText)
					ui.Spacer()
					if len(r.ByTool) == 0 {
						word("—", 16, s.Medium, muted).Tooltip("等待今日用量记录")
						return
					}
					word(number(r.Total()), 16, s.Semibold, ink).Style(num).Tooltip("输入 " + number(r.Input) + " · 输出 " + number(r.Output) + " · 缓存命中 " + cacheRate(r.Counts))
				})
			} else {
				ui.Column().Style(s.Height(172), centered, s.Gap(7)).Children(func() {
					ui.Box().Style(s.Padding(7), s.TextColor(flame), s.Background(tint), s.Radius(12)).Children(func() { icon(chartIcon, 22) })
					word("暂无可核算记录", 14, s.Semibold, ink)
					hint := "在数据来源中开启本地统计"
					if d.HasSources() {
						hint = "可在数据来源中检查日志状态"
					}
					word(hint, 12, s.Regular, muted)
				})
			}
			ui.Box().Style(line, s.Margin(9, 0, 5, 0))
			for _, t := range usage.Tools {
				src := d.Sources[t]
				c, ok := r.ByTool[t]
				b := ui.ButtonBase().Label("打开 "+t.Name()).Style(row, s.Gap(9), s.PaddingX(4), s.Height(39), s.Radius(8), s.TextColor(axis), s.Hover(s.Background(ink.Alpha(.055)))).OnClick(func() {
					if ok || rates.ByTool[t].Timed > 0 {
						v.open(overview)
						v.period.Set(livePeriod)
						v.tool.Set(t.Name())
					} else {
						v.open(sources)
					}
				})
				b.Children(func() {
					toolIcon(t, 22)
					word(t.Name(), 13, s.Medium, bodyText)
					ui.Spacer()
					if ok {
						word(number(c.Total()), 13, s.Semibold, ink).Style(num)
					} else if rates.ByTool[t].Timed > 0 {
						word("等待用量记录", 12, s.Regular, muted)
					} else {
						status, c := statusOf(src)
						if src.Enabled && c == turquoise {
							status = "今日暂无记录"
							c = muted
						}
						word(status, 12, s.Regular, c)
					}
					icon(chevron, 11)
				})
			}
			ui.Spacer()
			ui.Box().Style(line, s.MarginBottom(6))
			ui.Row().Style(row, s.Height(31)).Children(func() {
				if coverage(d, r, "") != "" {
					dot(amber, 6)
					action("部分数据", nil, quiet, func() { v.open(sources) }).Style(s.PaddingX(2), s.FontSize(12)).Label("数据来源").Tooltip(compactNote(d, r, ""))
				} else {
					action("数据来源", sourceIcon, quiet, func() { v.open(sources) }).Style(s.PaddingX(3), s.FontSize(12))
				}
				ui.Spacer()
				b := ui.ButtonBase().Label("打开面板").Style(quiet, s.TextColor(ink), s.Height(29), s.FontSize(12)).OnClick(func() { v.open(overview) })
				b.Children(func() { ui.Text("打开面板"); icon(outIcon, 14) })
			})
		})
	})
}

func miniRates(r *usage.Rates, kind speedKind) {
	const n = usage.RatePoints
	var values [n]float64
	var known [n]bool
	var peak float64
	for i, rate := range r.Points {
		values[i], known[i] = kind.value(rate)
		peak = max(peak, values[i])
	}
	ui.Box().Style(s.Height(60), s.MarginTop(4), s.NoShrink(true)).Label(kind.label() + "趋势").Draw(func(p *ui.Painter, b ui.Rect) {
		base := b.Y + b.H - 18
		var points [n]ui.Point
		for i, value := range values {
			points[i] = ui.Point{X: b.X + 6 + float32(i)*(b.W-12)/(n-1), Y: base - float32(value/max(peak, 1))*(b.H-25)}
		}
		guide(p, b.X+4, base, b.X+b.W-4, base, edge)
		for i := 0; i < n; {
			if !known[i] {
				i++
				continue
			}
			end := i + 1
			for end < n && known[end] {
				end++
			}
			wash(p, points[i:end], base, 2, flame)
			pt := points[end-1]
			if end == n {
				mark(p, pt.X, pt.Y, 6, flame.Alpha(.15))
			}
			mark(p, pt.X, pt.Y, 3, flame)
			i = end
		}
		drawLabel(p, "近 15 分钟", b.X, base+12, 0, 10, s.Regular, axis)
		drawLabel(p, "现在", b.X+b.W, base+12, 1, 10, s.Regular, axis)
	})
}

func dayBars(r usage.Report, hour int) {
	// A faint tick is an empty hour, including the hours yet to come.
	ui.Box().Style(s.Height(60), s.MarginTop(4), s.NoShrink(true)).Draw(func(p *ui.Painter, b ui.Rect) {
		var high int64
		for _, c := range r.Slots {
			high = max(high, c.Total())
		}
		w := b.W / 24
		for i, c := range r.Slots {
			x := b.X + float32(i)*w + w/2
			bottom := b.Y + b.H - 18
			h := (b.H - 20) * float32(float64(c.Total())/float64(max(1, high)))
			if !r.Recorded[i] {
				mark(p, x, bottom-1.5, 1.45, ink.Alpha(.14))
			} else {
				h = max(3, h)
				top := flame
				if i != hour {
					top = pair("#FF8548", "#F98852")
				}
				p.FillGradient(ui.Rect{X: x - w*.31, Y: bottom - h, W: w * .62, H: h}, ui.LinearGradient{Angle: 180, From: top, To: top.Alpha(.6)}, min(h/2, 2.8))
			}
			if i%6 == 0 || i == 23 {
				drawLabel(p, fmt.Sprintf("%02d", i), x, bottom+12, .5, 10, s.Regular, axis)
			}
		}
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
		{Label: "打开 TokenDock", Click: func(*mygo.MenuItem, *mygo.Window) { d.show(overview) }},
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
