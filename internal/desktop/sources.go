package desktop

import (
	"fmt"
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
		return fmt.Sprintf("%d 条记录待核实", src.Issues), warning
	default:
		return "已开启", turquoise
	}
}

func (v *view) sourcePage() {
	v.header(sources, func() {
		ui.Dynamic(func() {
			snap := v.live.Get()
			if snap == nil {
				return
			}
			if !snap.HasSources() {
				action("查看示例", eyeIcon, soft, v.sample).Style(s.TextColor(accent), s.Background(tint))
			} else {
				action("刷新记录", refreshIcon, soft, v.refresh)
				action("查看用量", arrowIcon, strong, func() { v.navigate(overview) })
			}
		})
	})
	ui.ScrollView().Style(s.Grow(1), s.Gap(18), s.Padding(0, 2, 24, 0)).Children(func() {
		ui.Row().Style(row, s.Gap(18), s.Background(tint), s.Padding(22, 24), s.Radius(15), s.NoShrink(true)).Children(func() {
			ui.Column().Style(grow, s.Gap(8)).Children(func() {
				word("你的用量数据，只留在本机", 18, s.Semibold, ink)
				ui.Text("无需登录，不上传数据，也不会修改 AI 工具。请先确认服务条款和组织政策允许你读取这些日志。").Style(s.FontSize(13), s.LineHeight(1.6), s.TextColor(muted))
			})
			privacyArt()
		})
		ui.Column().Style(surface, s.Padding(0, 21)).Children(func() {
			for i, tool := range usage.Tools {
				if i > 0 {
					ui.Box().Style(line)
				}
				ui.Dynamic(func() {
					snap := v.live.Get()
					if snap == nil {
						return
					}
					v.sourceRow(tool, snap.Sources[tool])
				})
			}
		})
		ui.Column().Style(s.Gap(6), s.Padding(0, 4)).Children(func() {
			word("关于本地统计", 13, s.Semibold, ink)
			ui.Text("开启后，TokenDock 只提取时间、模型、项目和用量等统计字段，不保存对话正文。暂停会保留已统计的数据，清除不会删除原始日志。").Style(caption, s.LineHeight(1.6))
			ui.Text("“开启”使用上方默认路径。“选目录”仅授权所选的 sessions、archived_sessions、projects 或 brain 文件夹。").Style(caption, s.LineHeight(1.6))
		})
	})
}

func (v *view) sourceRow(tool usage.Tool, src monitor.Source) {
	ui.Row().Style(row, s.Padding(20, 0), s.Gap(14), s.NoShrink(true)).Children(func() {
		toolIcon(tool, 44)
		ui.Column().Style(grow, s.Gap(6)).Children(func() {
			ui.Row().Style(row, s.Gap(10)).Children(func() {
				word(tool.Name(), 15, s.Semibold, ink)
				status, color := statusOf(src)
				ui.Row().Style(row, s.Gap(5)).Children(func() { dot(color, 6); word(status, 11, s.Medium, color) })
			})
			path := src.Folder
			if path == "" {
				path = defaultPath(tool)
			}
			word(path, 12, s.Regular, muted).Tooltip(path)
			if src.Authorized {
				hint := fmt.Sprintf("%d 个日志文件", src.Files)
				if src.Updated > 0 {
					hint += "   ·   上次更新 " + time.Unix(src.Updated, 0).Format("01/02 15:04")
				}
				if src.Missing || src.Skipped > 0 {
					hint = "检查目录与权限后刷新。保留上次成功读取的记录。"
				}
				if src.Issues > 0 || src.LastEvent == 0 && src.Files > 0 && !src.Busy {
					hint = "缺少可靠的用量字段，统计可能不完整。"
				}
				word(hint, 11, s.Regular, muted).Tooltip(hint)
			}
		})
		if !src.Authorized {
			action("选目录", folderIcon, quiet, func() {
				if v.choose != nil {
					v.choose(tool)
				}
			}).Label("为" + tool.Name() + "选择目录")
			action("开启", plusIcon, strong, func() { v.submit(monitor.Command{Action: monitor.Enable, Tool: tool}) }).Label("开启 " + tool.Name())
			return
		}
		if v.confirm.Get() == tool {
			action("取消", nil, quiet, func() { v.confirm.Set("") })
			action("确认清除", nil, strong, func() {
				v.confirm.Set("")
				v.reset()
				v.submit(monitor.Command{Action: monitor.Clear, Tool: tool})
			}).Style(s.Background(danger), s.Hover(s.Background(s.Hex("#982C42"))))
			return
		}
		action("清除", nil, quiet, func() { v.confirm.Set(tool) }).Label("清除 " + tool.Name())
		if src.Enabled {
			action("暂停", nil, soft, func() { v.submit(monitor.Command{Action: monitor.Pause, Tool: tool}) }).Label("暂停 " + tool.Name())
		} else {
			action("继续", nil, strong, func() { v.submit(monitor.Command{Action: monitor.Enable, Tool: tool, Folder: src.Folder}) }).Label("继续 " + tool.Name())
		}
	})
}

// An illustration, deliberately separate from usage charts and counters.
func privacyArt() {
	ui.Box().Style(s.Width(144), s.Height(74), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		for i, h := range []float32{17, 35, 25, 50, 34, 55, 64, 45, 30, 18} {
			x := r.X + float32(i)*14
			color := accent.Alpha(.14 + float32(i%4)*.055)
			p.Fill(ui.Rect{X: x, Y: r.Y + 70 - h, W: 9, H: h}, color, 4)
		}
		p.Line(r.X+10, r.Y+7, r.X+10, r.Y+17, 2, turquoise)
		p.Line(r.X+5, r.Y+12, r.X+15, r.Y+12, 2, turquoise)
		p.Line(r.X+129, r.Y+21, r.X+129, r.Y+29, 2, accent)
		p.Line(r.X+125, r.Y+25, r.X+133, r.Y+25, 2, accent)
	}).Children(func() {
		ui.Row().Style(centered, fill).Children(func() {
			ui.Box().Style(centered, s.Width(52), s.Height(52), s.Radius(17), s.TextColor(white), ui.GradientFill(ui.LinearGradient{From: s.Hex("#717CF5"), To: primary, Angle: 135})).Children(func() { icon(shieldIcon, 32) })
		})
	})
}
