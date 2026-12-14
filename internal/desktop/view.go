package desktop

import (
	"fmt"
	"runtime"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/index"
	"github.com/kar1hsu/TokenDock/internal/monitor"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

const Version = "0.4.1"
const (
	overview = iota
	trends
	models
	projects
	sources
)

var sections = []string{"用量总览", "用量趋势", "模型分析", "项目统计", "数据来源"}

type view struct {
	live    *ui.Signal[*monitor.Snapshot]
	preview *ui.Signal[*monitor.Snapshot]
	*browsing
	saved                  *browsing
	page                   *ui.Signal[int]
	sourceBack, sampleBack int
	errorText              *ui.Signal[string]
	send                   func(monitor.Command) bool
	choose                 func(usage.Tool)
	open                   func(int)
	quit                   func()
	hideSpeed              *ui.Signal[bool]
	toggleSpeed            func()
	focus, sampleFocus     *ui.Signal[usage.Focus]
	onFocus                func(usage.Scope, usage.Scope)
}

func newView() *view {
	v := &view{
		browsing:  newBrowsing(),
		hideSpeed: ui.NewSignal(false),
		focus:     ui.NewSignal(usage.Focus{}), sampleFocus: ui.NewSignal(usage.Focus{}),
		live: ui.NewSignal[*monitor.Snapshot](nil), preview: ui.NewSignal[*monitor.Snapshot](nil),
		page: ui.NewSignal(trends), sourceBack: trends, errorText: ui.NewSignal(""),
	}
	v.open = v.navigate
	return v
}

func (v *view) apply(snap *monitor.Snapshot) {
	if previous := v.live.Peek(); previous != nil {
		v.liveBrowsing().reconcile(previous, snap)
	}
	if f := v.focus.Peek(); f.Session != "" {
		sel := snap.Activity.Resolve(usage.Focus{Session: f.Session, Turn: f.Turn})
		if sel.Session == nil || sel.Session.ID != f.Session {
			v.focus.Set(usage.Focus{Scope: f.Scope})
		} else if f.Turn != "" && (sel.Answer == nil || sel.Answer.ID != f.Turn) {
			f.Turn = ""
			v.focus.Set(f)
		}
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

func (v *view) submit(c monitor.Command) bool {
	if v.preview.Peek() != nil || v.send == nil {
		return false
	}
	v.errorText.Set("")
	if !v.send(c) {
		v.errorText.Set("仍在处理上一项操作，请稍后重试")
		return false
	}
	return true
}

func (v *view) refresh() { v.submit(monitor.Command{Action: monitor.Refresh}) }

func (v *view) main() {
	c := ui.Current()
	c.Root().Style(s.Background(paper), s.TextColor(ink), s.FontSize(13))
	ui.Shortcut(ui.Cmd, ui.KeyR, v.refresh)
	size := c.Size()
	ui.Column().Style(fill).Children(func() {
		v.toolbar()
		ui.Box().Style(line)
		ui.Column().Style(s.MinHeight(0), s.Grow(1), s.Dynamic(func() s.Attr {
			if size.Get().Width < 940 {
				return s.PaddingX(23)
			}
			return s.PaddingX(32)
		})).Children(func() {
			ui.Dynamic(func() {
				if msg := v.errorText.Get(); msg != "" {
					ui.Row().Style(row, s.MarginTop(7), s.Height(30), s.NoShrink(true)).Children(func() {
						dot(danger, 6)
						word(msg, 12, s.Medium, danger).Style(grow)
						iconAction("关闭提示", closeIcon, func() { v.errorText.Set("") })
					})
				}
			})
			type route struct {
				page    int
				preview bool
			}
			ui.DynamicOn(func() route { return route{v.page.Get(), v.preview.Get() != nil} }, func(route route) {
				page := route.page
				if page == overview {
					v.activityPage()
					return
				}
				if page == sources {
					v.sourcePage()
					return
				}
				if page == trends {
					ui.Show(func() bool {
						d := v.current()
						return d != nil && !d.HasSources()
					}, func() {
						ui.Column().Style(centered, s.Grow(1), s.PaddingBottom(56)).Children(func() {
							ui.Dynamic(func() { v.empty(v.current()) })
						})
					}, func() { v.statsPage(page) })
					return
				}
				v.statsPage(page)
			})
		})
	})
}

const toolbarH = 56

func (v *view) toolbar() {
	c := ui.Current()
	bar, size := c.TitleBar(), c.Size()
	ui.Row().Style(s.Background(canvas), s.Height(toolbarH), s.NoShrink(true), s.Align(s.Center)).Children(func() {
		ui.Row().DragWindow().Style(equal, row, s.Gap(9), s.Dynamic(func() s.Attr {
			return s.Of(s.Height(s.Fill), s.PaddingLeft(max(21, bar.Get().Left+20)))
		})).Children(func() {
			brand(24)
			word("TokenDock", 16, s.Semibold, ink).Style(s.LetterSpacing(-.55))
		})
		ui.Row().Style(row, s.Gap(3)).Children(func() {
			for i, ic := range []*ui.SVG{chatIcon, homeIcon, cubeIcon, folderIcon, sourceIcon} {
				on := func() bool { return v.page.Get() == i }
				b := ui.ButtonBase().Label(sections[i]).Tooltip(sections[i]).
					Style(s.Height(32), s.PaddingX(12), s.When(func() bool { return size.Get().Width < 980 }, s.PaddingX(8)), s.Radius(9), s.Gap(6), s.TextColor(muted), s.Hover(s.Background(subtle), s.TextColor(ink)),
						s.When(on, s.TextColor(ink), s.Background(paper), lift, s.Hover(s.Background(paper)))).
					OnClick(func() { v.navigate(i) })
				b.Children(func() {
					ui.Box().Style(s.When(on, s.TextColor(flame))).Children(func() { icon(ic, 16) })
					ui.Text([]string{"总览", "趋势", "模型", "项目", "来源"}[i]).Style(s.FontSize(13), s.FontWeight(s.Medium), s.When(on, s.FontWeight(s.Semibold)))
				})
			}
		})
		ui.Row().Style(equal, row, s.Height(s.Fill), s.Gap(4), s.Dynamic(func() s.Attr {
			return s.PaddingRight(max(17, bar.Get().Right+10))
		})).Children(func() {
			ui.Box().DragWindow().Style(grow, s.Height(s.Fill))
			ui.Show(func() bool { return v.preview.Get() != nil }, func() {
				action("退出示例", closeIcon, quiet, v.exitSample).Style(s.TextColor(accent), s.Background(tint), s.Height(28))
			}, func() {
				ui.Show(func() bool { d := v.live.Get(); return d != nil && d.HasSources() }, func() {
					ui.Show(func() bool { return size.Get().Width > 960+bar.Get().Right }, v.sourceStatus)
					iconAction("刷新", refreshIcon, v.refresh)
				})
			})
			v.more()
		})
	})
}

func summaryState(snap *monitor.Snapshot) (string, s.Color, string) {
	for _, t := range usage.Tools {
		src := snap.Sources[t]
		if src.Busy {
			label, _ := statusOf(src)
			return fmt.Sprintf("导入 %d/%d", src.Done, src.Total), flame, t.Name() + " · " + label
		}
	}
	if hint := coverage(snap, today(snap), ""); hint != "" {
		return "部分数据", amber, hint + "  " + snap.Time.Format("15:04") + " 更新"
	}
	return snap.Time.Format("15:04") + " 更新", turquoise, "已更新本地用量，点击查看来源状态"
}

func (v *view) more() {
	open := ui.NewSignal(false)
	b := iconAction("更多选项", moreIcon, func() { open.Set(!open.Peek()) })
	b.Style(s.TextColor(bodyText), s.When(open.Get, s.Background(subtle)))
	ui.PopoverBase(b, open, func(el ui.Element) {
		el.Style(popStyle, s.Width(214), s.Gap(2))
		ui.Row().Style(row, s.Padding(6, 9, 9, 9)).Children(func() {
			brand(20)
			word("TokenDock", 13, s.Semibold, ink)
			ui.Spacer()
			word("v"+Version, 11, s.Regular, muted)
		})
		ui.Box().Style(line, s.MarginY(3))
		entry := s.Of(quiet, s.Width(s.Fill), s.TextColor(bodyText), s.Justify(s.Start))
		if runtime.GOOS == "darwin" && v.toggleSpeed != nil {
			ui.Dynamic(func() {
				label := "隐藏菜单栏读数"
				if v.hideSpeed.Get() {
					label = "显示菜单栏读数"
				}
				action(label, chartIcon, entry, func() { open.Set(false); v.toggleSpeed() })
			})
		}
		action("数据来源", sourceIcon, entry, func() { open.Set(false); v.open(sources) })
		action("退出 TokenDock", exitIcon, entry, func() {
			open.Set(false)
			if v.quit != nil {
				v.quit()
			}
		})
	}, ui.Placement{Align: s.End, Offset: 6, EdgeMargin: 12})
}

// Preview is a separate, explicitly selected in-memory data set. It never
// touches the scan queue, persistent database, menu bar, or system tray.
func demo(now time.Time) *monitor.Snapshot {
	d := &monitor.Snapshot{Time: now, Sources: map[usage.Tool]monitor.Source{}}
	names := []string{"TokenDock", "Nova Studio", "Orbit API", "Playground", "Website"}
	model := []string{"gpt-5.3-codex", "claude-sonnet-4-6", "gemini-3-pro"}
	factors := []int64{57, 89, 39, 63, 92, 72, 45, 88, 31, 58, 68, 49, 83}
	for i, t := range usage.Tools {
		status := index.Status{Tool: t, Authorized: true, Enabled: true, Files: 12 + i*7, Updated: now.Unix(), LastEvent: now.UnixMilli()}
		if t == usage.Gravity {
			status.ProjectLinks, status.LinkedSessions, status.LinkedTasks = true, 6, 5
			status.NativeTiming, status.TimedSteps, status.EligibleSteps = true, 117, 120
		}
		d.Sources[t] = monitor.Source{Status: status}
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
				event := usage.Record{Tool: t,
					Model: model[i], Project: usage.Project{ID: names[k], Name: names[k]},
					Counts: usage.Counts{Input: factor * 9, Output: factor * int64(2+(hour*7+i+day*3)%11) / 5, Read: factor * int64(3+i*2), Write: factor / 5, Reason: factor / 3}}
				at := now.AddDate(0, 0, -day)
				d.Rows = append(d.Rows, event.Bucket(time.Date(at.Year(), at.Month(), at.Day(), hour, 0, 0, 0, at.Location())))
			}
		}
	}
	// Include each demonstration minute in its matching daily bucket so
	// live and historical filters agree, even around midnight.
	for j, speed := range []int64{46, 53, 66, 61, 42, 50, 74, 89, 71, 64, 69, 82, 96, 79, 86} {
		for i, tool := range usage.Tools {
			if i > 0 && j%4 == i {
				continue
			}
			at := now.Add(time.Duration(j-usage.RatePoints+1)*time.Minute - time.Duration(7+15*i)*time.Second)
			project := names[(j/5+i)%len(names)]
			input := factors[(2*j+5*i)%len(factors)] * int64(246-i*80)
			counts := usage.Counts{Input: input, Read: input * int64(5+i) / 10, Write: input / 13, Output: speed*int64(12-i*3) + 1, Reason: speed * 3}
			event := usage.Record{Tool: tool, At: at.UnixMilli(), Model: model[i], Project: usage.Project{ID: project, Name: project}, Counts: counts}
			if i == 0 {
				message := event
				message.Counts = usage.Counts{}
				d.Recent = append(d.Recent, usage.Sample{Record: message, MessageTokens: speed * 8, GenerationMS: 8000})
			}
			d.Recent = append(d.Recent, usage.Sample{Record: event})
			d.Rows = append(d.Rows, event.Bucket(at))
			if tool == usage.Codex && j%3 == 0 {
				approval := event
				approval.Model = usage.AutoReviewModel
				approval.Counts = usage.Counts{Input: input / 3, Read: input / 4, Output: 36}
				d.Recent = append(d.Recent, usage.Sample{Record: approval})
				d.Rows = append(d.Rows, approval.Bucket(at))
			}
		}
	}
	d.Activity = exampleActivity(d)
	return d
}
