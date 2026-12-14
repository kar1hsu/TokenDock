package desktop

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/monitor"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

func defaultPath(t usage.Tool) string {
	switch t {
	case usage.Codex:
		return "~/.codex/sessions  ·  ~/.codex/archived_sessions"
	case usage.Claude:
		return "~/.claude/projects"
	default:
		return "~/.gemini/{antigravity, antigravity-ide, antigravity-cli}/brain"
	}
}

func statusOf(src monitor.Source) (string, s.Color) {
	switch {
	case src.Failed:
		return "索引异常", danger
	case !src.Authorized:
		return "未开启", muted
	case !src.Enabled:
		return "已暂停", muted
	case src.Busy && src.NeedsRegroup:
		return "正在整理会话", accent
	case src.Busy:
		return fmt.Sprintf("正在读取 %d / %d", src.Done, src.Total), accent
	case src.Skipped > 0:
		return fmt.Sprintf("%d 项读取失败", src.Skipped), warning
	case src.Missing:
		return "未找到日志目录", warning
	case src.Updated == 0:
		return "正在检查", accent
	case src.Files == 0:
		return "没有会话文件", muted
	case src.LastEvent == 0:
		return "没有可核算的用量", warning
	case src.Issues != 0:
		return fmt.Sprintf("%d 条记录无法核算", src.Issues), warning
	default:
		return "已开启", turquoise
	}
}

func sourceNotes(src monitor.Source) (string, string) {
	var labels, details []string
	if src.ForkBases > 0 {
		labels = append(labels, fmt.Sprintf("%d 条分叉起点", src.ForkBases))
		details = append(details, "分叉时继承的累计值只用作起点，避免重复计入原会话。")
	}
	if src.Resets > 0 {
		labels = append(labels, fmt.Sprintf("%d 次计数回退", src.Resets))
		details = append(details, "累计值变小时重新计数。回退前后的差额无法确认，实际用量可能更高。")
	}
	if src.NonUsage > 0 {
		labels = append(labels, fmt.Sprintf("%d 条超长非用量记录", src.NonUsage))
		details = append(details, "已跳过可识别的上下文压缩、消息或工具返回，不影响用量统计。")
	}
	return strings.Join(labels, "   ·   "), strings.Join(details, "\n")
}

func (v *view) sourcePage() {
	confirm := ui.NewSignal(usage.Tool(""))
	ui.DialogFor(confirm, func(t usage.Tool, panel ui.Element) {
		panel.Style(popStyle, s.Width(382), s.Gap(14), s.Padding(22))
		ui.Row().Style(row).Children(func() {
			toolIcon(t, 28)
			word("清除 "+t.Name()+" 的本机统计？", 16, s.Semibold, ink)
		})
		ui.Text("将撤销这个来源的授权并移除它的本机统计索引。原始日志和其他来源的记录都会保留。").Style(s.TextColor(bodyText), s.FontSize(13), s.LineHeight(1.6))
		v.dialogError()
		ui.Row().Style(row, s.MarginTop(4)).Children(func() {
			ui.Spacer()
			action("取消", nil, soft, func() { confirm.Set("") })
			action("确认清除", nil, strong, func() {
				if v.submit(monitor.Command{Action: monitor.Clear, Tool: t}) {
					confirm.Set("")
				}
			}).Style(s.Background(danger), s.TextColor(white), s.Hover(s.Background(s.Hex("#982C42"))))
		})
	})
	ui.Row().Style(row, s.Height(102), s.NoShrink(true)).Children(func() {
		ui.Column().Style(grow, s.Gap(7)).Children(func() {
			word("数据来源", 24, s.Semibold, ink)
			word("选择要在本机统计的会话目录。", 13, s.Regular, muted)
		})
		ui.Dynamic(func() {
			d := v.live.Get()
			if d == nil {
				return
			}
			if !d.HasSources() {
				action("查看示例", eyeIcon, soft, v.sample)
			} else {
				back := v.sourceBack
				action("返回"+sections[back], backIcon, soft, func() { v.navigate(back) })
			}
		})
	})
	ui.ScrollView().Label("来源列表").ScrollbarStyle(scrollBar).Style(scrollArea, scrollInset, s.PaddingBottom(22)).TrackScroll(v.sourceScroll).Children(func() {
		ui.Box().Style(line)
		for _, t := range usage.Tools {
			ui.Dynamic(func() {
				if snap := v.live.Get(); snap != nil {
					v.sourceRow(t, snap.Sources[t], confirm)
				}
			})
			ui.Box().Style(line)
		}
		ui.Row().Style(s.MarginTop(24), s.Gap(14), s.Background(canvas), s.Radius(14), s.Padding(19, 21), s.NoShrink(true)).Children(func() {
			ui.Box().Style(s.TextColor(bodyText), s.PaddingTop(1)).Children(func() { icon(lockIcon, 18) })
			ui.Column().Style(grow, s.Gap(7)).Children(func() {
				word("仅限本机", 14, s.Semibold, ink)
				ui.Text("只读提取计时、模型、项目和用量。会话与问答标识只保存加盐摘要，不保存对话正文。无需登录，不上传数据，也不修改 AI 工具。").Style(caption, s.LineHeight(1.55))
				ui.Text("开启前请确认服务条款和组织政策允许。暂停会保留统计，清除会撤销授权并移除本地索引，原始日志保持不变。").Style(caption, s.LineHeight(1.55))
			})
		})
		ui.Text("“开启”使用默认路径。“选目录”仅授权选中的 sessions、archived_sessions、projects 或 brain 文件夹。").Style(caption, s.LineHeight(1.6), s.Padding(13, 3))
	})
}

func (v *view) sourceRow(tool usage.Tool, src monitor.Source, confirm *ui.Signal[usage.Tool]) {
	ui.Row().Style(row, s.Padding(22, 2), s.Gap(18), s.NoShrink(true)).Children(func() {
		toolIcon(tool, 40)
		ui.Column().Style(grow, s.Gap(6)).Children(func() {
			ui.Row().Style(row, s.Gap(10)).Children(func() {
				word(tool.Name(), 15, s.Semibold, ink)
				status, color := statusOf(src)
				ui.Row().Style(row, s.Gap(5)).Children(func() { dot(color, 6); word(status, 11, s.Medium, color) })
				if tool == usage.Claude {
					word("含 Claude CLI", 11, s.Regular, muted).Tooltip("统计所选 projects 目录中的命令行会话和子任务。使用自定义配置时，请核对日志目录。")
				}
			})
			path := src.Folder
			if path == "" {
				path = defaultPath(tool)
			}
			word(path, 12, s.Regular, muted).Tooltip(path)
			if tool == usage.Gravity && !src.Authorized {
				word("默认关联项目并开启原生计时，只读本机数据，可分别关闭。", 11, s.Regular, muted).
					Tooltip("仅为已匹配的会话读取同级 conversation_summaries.db 中的工作区和父会话，以及 conversations 中的回复计时。选目录只读日志。")
			}
			if src.Authorized {
				hint := fmt.Sprintf("%d 个日志文件", src.Files)
				if src.LastEvent > 0 {
					hint += "   ·   最近用量 " + localStamp(src.LastEvent)
				}
				if src.Updated > 0 {
					hint += "   ·   索引更新 " + time.Unix(src.Updated, 0).Format("01/02 15:04")
				}
				if src.Missing || src.Skipped > 0 || src.Failed {
					hint = "检查目录与权限后刷新。保留上次成功读取的记录。"
				} else if src.Issues > 0 {
					hint = "部分记录格式异常、超出读取上限或缺少用量字段。仅统计已确认的用量。"
				} else if src.LastEvent == 0 && src.Files > 0 && !src.Busy {
					hint = "日志中尚未找到可核算的用量。"
				}
				word(hint, 11, s.Regular, muted).Tooltip(hint)
				if tool == usage.Gravity {
					if src.Folder != "" {
						word("自选目录仅使用日志内的信息", 11, s.Regular, muted)
					} else {
						v.gravityOptions(src)
					}
				}
				if notes, details := sourceNotes(src); notes != "" {
					ui.Row().Style(row, s.Gap(5), s.TextColor(muted)).Tooltip(details).Children(func() {
						icon(infoIcon, 13)
						word(notes, 11, s.Regular, muted)
					})
				}
			}
		})
		if !src.Authorized {
			action("选目录", folderIcon, quiet, func() {
				if v.choose != nil {
					v.choose(tool)
				}
			}).Label("为" + tool.Name() + "选择目录")
			action("开启", nil, strong, func() { v.submit(monitor.Command{Action: monitor.Enable, Tool: tool}) }).Label("开启 " + tool.Name())
			return
		}
		action("清除", nil, quiet, func() { v.errorText.Set(""); confirm.Set(tool) }).Label("清除 " + tool.Name())
		if src.Enabled {
			action("暂停", nil, soft, func() { v.submit(monitor.Command{Action: monitor.Pause, Tool: tool}) }).Label("暂停 " + tool.Name())
		} else {
			action("继续", nil, strong, func() { v.submit(monitor.Command{Action: monitor.Enable, Tool: tool, Folder: src.Folder}) }).Label("继续 " + tool.Name())
		}
	})
}

// Keep the controls in place when a count changes or one option is off.
// The worker owns the persisted state. Only a user edit submits a command.
func (v *view) gravityOptions(src monitor.Source) {
	option := func(label, hint, count string, active bool, enable, disable monitor.Action) {
		on := ui.NewSignal(active)
		ui.Switch(on, label).Label("Antigravity "+label).Tooltip(hint).
			Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(bodyText)).
			Disabled(!src.Enabled).OnChange(func() {
			cmd := disable
			if on.Peek() {
				cmd = enable
			}
			if !v.submit(monitor.Command{Tool: usage.Gravity, Action: cmd}) {
				on.Set(!on.Peek())
			}
		})
		if active && src.Updated != 0 {
			word(count, 11, s.Regular, muted).Tooltip(hint)
		}
	}
	ui.Row().Style(row, s.Gap(20), s.PaddingTop(4)).Children(func() {
		ui.Row().Style(row, s.Width(244), s.Gap(8)).Children(func() {
			n := fmt.Sprintf("%d 个会话", src.LinkedSessions)
			if src.LinkedTasks > 0 {
				n += fmt.Sprintf(" · %d 个子任务", src.LinkedTasks)
			}
			option("关联项目", "只读匹配 conversation_summaries.db 中的工作区和父会话。同一目录归到一个项目，子任务用量计入父会话。关闭后保留用量和计时。",
				n, src.ProjectLinks, monitor.EnableProjectLinks, monitor.DisableProjectLinks)
		})
		ui.Row().Style(row, s.Gap(8)).Children(func() {
			n := fmt.Sprintf("%d / %d 条回复", src.TimedSteps, src.EligibleSteps)
			option("原生计时", "只读匹配 conversations 中对应回复的首字等待和流式时长。缺少可靠计时的回复仅计入用量。关闭后保留用量和项目关联。",
				n, src.NativeTiming, monitor.EnableNativeTiming, monitor.DisableNativeTiming)
		})
	})
}

// Inspecting the update indicator should not leave the current report.
// Keep the anchor alive as new snapshots arrive, including during import.
func (v *view) sourceStatus() {
	open := ui.NewSignal(false)
	b := ui.ButtonBase().Style(row, s.Gap(6), s.PaddingX(5), s.Height(28), s.Radius(6), s.Hover(s.Background(subtle)), s.When(open.Get, s.Background(subtle))).
		Label("查看来源状态").OnClick(func() { open.Set(!open.Peek()) })
	b.Children(func() {
		ui.Dynamic(func() {
			if d := v.live.Get(); d != nil {
				text, color, hint := summaryState(d)
				dot(color, 6)
				word(text, 12, s.Regular, muted).Style(s.MinWidth(0)).Tooltip(hint)
			}
		})
	})
	ui.PopoverBase(b, open, func(panel ui.Element) {
		panel.Style(popStyle, s.Width(292), s.Gap(8), s.Padding(15))
		ui.Row().Style(row, s.Height(22)).Children(func() {
			word("来源状态", 14, s.Semibold, ink)
			ui.Spacer()
			ui.Text(func() string {
				if d := v.live.Get(); d != nil {
					return d.Time.Format("15:04:05 更新")
				}
				return ""
			}).Style(caption, num)
		})
		ui.Box().Style(line)
		ui.Dynamic(func() {
			d := v.live.Get()
			if d == nil {
				return
			}
			for _, t := range usage.Tools {
				status, color := statusOf(d.Sources[t])
				ui.Row().Style(row, s.Height(27), s.Gap(6)).Children(func() {
					toolIcon(t, 23)
					word(t.Name(), 12, s.Medium, ink).Style(s.NoShrink(true))
					ui.Spacer()
					dot(color, 5)
					word(status, 11, s.Medium, bodyText).Style(s.MinWidth(0)).Tooltip(status)
				})
			}
		})
		ui.Show(func() bool { return v.page.Get() != sources }, func() {
			action("管理来源", arrowIcon, soft, func() { open.Set(false); v.navigate(sources) }).Style(s.Width(s.Fill), s.MarginTop(3))
		})
	}, ui.Placement{Align: s.End, Offset: 7})
}
