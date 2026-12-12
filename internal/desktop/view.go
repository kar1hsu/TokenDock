package desktop

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/index"
	"github.com/kar1hsu/TokenDock/internal/monitor"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

const Version = "0.1.0"
const (
	overview = iota
	models
	projects
	sources
)

var sections = []string{"用量总览", "模型分析", "项目统计", "数据来源"}

type view struct {
	live                 *ui.Signal[*monitor.Snapshot]
	preview              *ui.Signal[*monitor.Snapshot]
	page, period         *ui.Signal[int]
	tool, model, project *ui.Signal[string]
	confirm              *ui.Signal[usage.Tool]
	editing              *ui.Signal[string]
	aliasText            *ui.Signal[string]
	errorText            *ui.Signal[string]
	send                 func(monitor.Command) bool
	choose               func(usage.Tool)
	open                 func(int)
	quit                 func()
}

func newView() *view {
	v := &view{
		live: ui.NewSignal[*monitor.Snapshot](nil), preview: ui.NewSignal[*monitor.Snapshot](nil),
		page: ui.NewSignal(overview), period: ui.NewSignal(1), tool: ui.NewSignal("全部工具"), model: ui.NewSignal("全部模型"), project: ui.NewSignal("全部项目"),
		confirm: ui.NewSignal(usage.Tool("")), editing: ui.NewSignal(""), aliasText: ui.NewSignal(""), errorText: ui.NewSignal(""),
	}
	v.open = v.navigate
	return v
}

func (v *view) apply(snap *monitor.Snapshot) {
	if v.live.Peek() == nil && !snap.HasSources() {
		v.page.Set(sources)
	}
	v.live.Set(snap)
	v.errorText.Set(snap.Error)
}

func (v *view) current() *monitor.Snapshot {
	if sample := v.preview.Get(); sample != nil {
		return sample
	}
	return v.live.Get()
}

func (v *view) submit(c monitor.Command) {
	if v.preview.Peek() != nil || v.send == nil {
		return
	}
	v.errorText.Set("")
	if !v.send(c) {
		v.errorText.Set("仍在处理上一项操作，请稍后重试")
	}
}

func (v *view) refresh() { v.submit(monitor.Command{Action: monitor.Refresh}) }

func (v *view) reset() {
	v.tool.Set("全部工具")
	v.project.Set("全部项目")
	v.model.Set("全部模型")
}

func (v *view) navigate(p int) {
	v.confirm.Set("")
	v.editing.Set("")
	v.errorText.Set("")
	if p == sources && v.preview.Peek() != nil {
		v.reset()
		v.preview.Set(nil)
	}
	v.page.Set(p)
}

func (v *view) sample() {
	v.reset()
	v.preview.Set(demo(time.Now()))
	v.navigate(overview)
}

func (v *view) main() {
	c := ui.Current()
	c.Root().Style(s.Background(canvas), s.TextColor(ink), s.FontSize(13))
	ui.Shortcut(ui.Cmd, ui.KeyR, v.refresh)
	ui.Shortcut(0, ui.KeyEscape, func() { v.editing.Set(""); v.confirm.Set("") })
	bar := c.TitleBar()
	ui.Row().Style(fill).Children(func() {
		v.sidebar()
		ui.Column().Style(grow, s.Height(s.Fill)).Children(func() {
			ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
				a := bar.Get()
				return s.Of(s.Height(max(a.Bottom, 26)), s.NoShrink(true))
			}))
			ui.Column().Style(s.Padding(0, 28, 0, 28), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Show(func() bool { return v.preview.Get() != nil }, func() {
					ui.Row().Style(row, s.Background(tint), s.Padding(6, 12), s.Radius(10), s.TextColor(accent), s.NoShrink(true)).Children(func() {
						icon(eyeIcon, 16)
						word("示例数据 · 未读取本地会话", 12, s.Medium, accent).Style(grow)
						action("退出示例", closeIcon, quiet, func() { v.navigate(sources) }).Style(s.Height(25), s.TextColor(accent))
					})
					ui.Box().Style(s.Height(12))
				})
				ui.Dynamic(func() {
					if msg := v.errorText.Get(); msg != "" {
						ui.Row().Style(row, s.Padding(5, 8), s.Background(danger.Alpha(.08)), s.Radius(8)).Children(func() {
							word(msg, 12, s.Medium, danger).Style(grow)
							iconAction("关闭提示", closeIcon, func() { v.errorText.Set("") })
						})
					}
				})
				ui.DynamicOn(v.page.Get, func(page int) {
					if page == sources {
						v.sourcePage()
					} else {
						v.statsPage(page)
					}
				})
			})
		})
	})
}

func (v *view) sidebar() {
	bar := ui.Current().TitleBar()
	ui.Column().Style(s.Width(190), s.NoShrink(true), s.Height(s.Fill), s.Background(slate), s.Padding(0, 14, 14, 14), s.TextColor(white)).Children(func() {
		ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
			return s.Of(s.Height(max(36, bar.Get().Bottom+7)), s.NoShrink(true))
		}))
		ui.Row().Style(row, s.Padding(0, 6), s.Gap(10)).DragWindow().Children(func() {
			brand(34)
			word("TokenDock", 19, s.Bold, white).Style(s.LetterSpacing(-.5))
		})
		ui.Box().Style(s.Height(36))
		word("工作台", 11, s.Medium, sideMuted).Style(s.Padding(0, 12, 10, 12), s.LetterSpacing(1))
		for i, g := range []*ui.SVG{homeIcon, cubeIcon, folderIcon, settingsIcon} {
			if i == sources {
				ui.Box().Style(s.Padding(16, 10, 14, 10)).Children(func() { ui.Box().Style(s.Height(1), s.Background(sideSoft)) })
			}
			on := func() bool { return v.page.Get() == i }
			b := ui.ButtonBase().Label(sections[i]).OnClick(func() { v.navigate(i) }).Style(
				s.Width(s.Fill), s.Height(40), s.Radius(9), s.Gap(11), s.Justify(s.Start), s.PaddingX(12), s.TextColor(sideText),
				s.Hover(s.Background(sideSoft), s.TextColor(white)),
				s.When(on, s.Background(primary), s.TextColor(white), s.Hover(s.Background(primary))))
			b.Children(func() {
				icon(g, 17)
				ui.Text(sections[i]).Style(s.FontWeight(s.Medium), s.FontSize(14))
			})
			ui.Box().Style(s.Height(5))
		}
		ui.Spacer()
		ui.Dynamic(func() {
			snap := v.current()
			if snap == nil {
				return
			}
			count := 0
			for _, src := range snap.Sources {
				if src.Enabled {
					count++
				}
			}
			ui.Column().Style(s.Radius(12), s.Background(sideSoft), s.Padding(14), s.Gap(8)).Children(func() {
				ui.Row().Style(row, s.TextColor(s.Hex("#73E4C1"))).Children(func() {
					icon(shieldIcon, 16)
					word("仅限本机", 13, s.Semibold, white)
				})
				hint := fmt.Sprintf("%d / 3 个来源已开启", count)
				if v.preview.Peek() != nil {
					hint = "正在预览示例"
				}
				word(hint, 12, s.Regular, sideText)
			})
		})
		ui.Row().Style(row, s.Padding(12, 2, 0, 8)).Children(func() {
			word("v"+Version, 11, s.Regular, sideMuted)
			ui.Spacer()
			iconAction("退出 TokenDock", exitIcon, func() {
				if v.quit != nil {
					v.quit()
				}
			}).Style(s.TextColor(sideText), s.Hover(s.TextColor(white), s.Background(sideSoft)))
		})
	})
}

func (v *view) header(page int, extras func()) {
	ui.Row().Style(s.Height(53), s.NoShrink(true), s.Align(s.Center), s.Gap(12)).Children(func() {
		word(sections[page], 24, s.Bold, ink).Style(s.LetterSpacing(-.45))
		ui.Spacer()
		extras()
	})
	ui.Box().Style(s.Height(12), s.NoShrink(true))
}

// Preview is a separate, explicitly selected in-memory data set. It never
// touches the scan queue, persistent database, menu bar, or system tray.
func demo(now time.Time) *monitor.Snapshot {
	d := &monitor.Snapshot{Time: now, Sources: map[usage.Tool]monitor.Source{}}
	names := []string{"TokenDock", "Nova Studio", "Orbit API", "Playground", "Website"}
	model := []string{"gpt-5.3-codex", "claude-sonnet-4-6", "gemini-3-pro"}
	factors := []int64{57, 89, 39, 63, 92, 72, 45, 88, 31, 58, 68, 49, 83}
	for i, t := range usage.Tools {
		d.Sources[t] = monitor.Source{Status: index.Status{Tool: t, Authorized: true, Enabled: true, Files: 12 + i*7, Updated: now.Unix(), LastEvent: now.UnixMilli()}}
		for day := 0; day < 30; day++ {
			for hour := 0; hour < 24; hour++ {
				if day == 0 && hour > now.Hour() {
					continue
				}
				if hour < 7 && hour != 0 || hour == 13 || hour == 20 {
					continue
				}
				k := (day + i*7 + hour*3) % len(names)
				factor := factors[day%len(factors)] * int64(4-i) * int64(12+(hour+i*5+day)%15)
				if hour < 8 {
					factor /= 3
				}
				d.Rows = append(d.Rows, usage.Bucket{Tool: t, Day: now.AddDate(0, 0, -day).Format(time.DateOnly), Hour: hour,
					Model: model[i], Project: usage.Project{ID: names[k], Name: names[k]},
					Counts: usage.Counts{Input: factor * 6, Output: factor, Read: factor * int64(2+i), Write: factor / 5, Reason: factor / 3}})
			}
		}
	}
	return d
}
