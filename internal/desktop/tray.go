package desktop

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"runtime"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/monitor"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

func brandImage(size int, scale float32) *image.RGBA {
	return ui.Render(func() {
		ui.Current().Root().Style(s.Background(s.Transparent))
		brand(size)
	}, size, size, scale)
}

// macOS tints the opacity mask. A normal, opaque window background here
// would turn the whole icon into a solid square.
func trayImage(template bool) []byte {
	var img *image.RGBA
	if template {
		img = stackIcon.Image(48, 48, nil)
	} else {
		img = brandImage(24, 2)
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

func today(snap *monitor.Snapshot) usage.Report {
	if snap == nil {
		return usage.Report{}
	}
	return usage.Filter{Days: usage.Today}.Report(snap.Rows, snap.Time)
}

func trayText(snap *monitor.Snapshot) (string, string) {
	report := today(snap)
	if len(report.ByTool) == 0 {
		return "", "TokenDock · 今日暂无用量记录"
	}
	title := short(report.Total())
	tip := "TokenDock · 今日 " + number(report.Total()) + " tokens"
	if coverage(snap, report, "") != "" {
		title += "*"
		tip += "（部分数据）"
	}
	return title, tip
}

func (v *view) panel() {
	ui.Column().Style(fill, s.Background(paper), s.TextColor(ink), s.Padding(18, 20), s.Gap(12)).Children(func() {
		ui.Row().Style(row).Children(func() {
			brand(24)
			word("TokenDock", 15, s.Bold, ink)
			ui.Spacer()
			iconAction("刷新记录", refreshIcon, func() {
				if v.send != nil {
					v.send(monitor.Command{Action: monitor.Refresh})
				}
			})
			iconAction("退出 TokenDock", exitIcon, func() {
				if v.quit != nil {
					v.quit()
				}
			})
		})
		ui.Dynamic(func() {
			snap := v.live.Get()
			if snap == nil {
				return
			}
			r := today(snap)
			ui.Column().Style(s.Background(tint), s.Radius(13), s.Padding(15, 16), s.Gap(6)).Children(func() {
				ui.Row().Style(row).Children(func() {
					word("今日用量", 12, s.Medium, accent)
					ui.Spacer()
					word(snap.Time.Format("01/02 15:04"), 11, s.Regular, muted)
				})
				val, hint := "—", "暂无可核算记录"
				if len(r.ByTool) > 0 {
					val = number(r.Total())
					hint = fmt.Sprintf("输入 %s     输出 %s", short(r.Input), short(r.Output))
					if coverage(snap, r, "") != "" {
						hint += "   ·   部分数据"
					}
				}
				word(val, 26, s.Bold, ink)
				word(hint, 11, s.Medium, muted)
			})
			ui.Column().Style(s.Gap(3)).Children(func() {
				for _, t := range usage.Tools {
					src := snap.Sources[t]
					ui.Row().Style(row, s.Height(39), s.Gap(11)).Children(func() {
						toolIcon(t, 29)
						word(t.Name(), 13, s.Medium, ink)
						ui.Spacer()
						if c, ok := r.ByTool[t]; ok {
							word(number(c.Total()), 13, s.Semibold, ink)
						} else {
							text, color := statusOf(src)
							if src.Enabled && color == turquoise {
								text = "今日暂无记录"
								color = muted
							}
							word(text, 12, s.Regular, color)
						}
					})
				}
			})
			ui.Spacer()
			ui.Box().Style(line)
			ui.Row().Style(row).Children(func() {
				action("数据来源", settingsIcon, quiet, func() { v.open(sources) })
				ui.Spacer()
				action("打开面板", arrowIcon, strong, func() { v.open(overview) })
			})
		})
	})
}

func (d *desktop) toggle() {
	if d.pop != nil {
		d.pop.Close()
		return
	}
	win := mygo.NewFlyout(mygo.FlyoutOptions{
		Tray: d.tray, Width: 352, Height: 396, Gap: 5,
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
		ID: "tokendock.usage", Icon: trayImage(runtime.GOOS == "darwin"), IconIsTemplate: runtime.GOOS == "darwin", ToolTip: "TokenDock", MonospacedTitle: true,
	})
	if err != nil {
		return err
	}
	d.tray = tray
	menu := mygo.NewMenu([]*mygo.MenuItem{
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
		tray.SetMenu(menu)
		defer tray.SetMenu(nil)
		tray.PopUpMenu()
	})
	return nil
}
