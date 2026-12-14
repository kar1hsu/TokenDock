package desktop

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/index"
	"github.com/kar1hsu/TokenDock/internal/monitor"
)

func (v *view) dialogError() {
	ui.Show(func() bool { return v.errorText.Get() != "" }, func() {
		ui.Text(v.errorText.Get).Style(s.FontSize(12), s.TextColor(danger))
	})
}

func (v *view) aliasEditor(open *ui.Signal[bool]) {
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(black.Alpha(.2)))
		panel.Style(popStyle, s.Width(604), s.Height(440), s.Padding(20), s.Gap(12))
		editing, draft, warning := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("")
		cancel := func() { editing.Set(""); warning.Set("") }
		ui.Row().Style(row, s.Height(32), s.NoShrink(true)).Children(func() {
			ui.Text("项目别名").Style(section)
			ui.Spacer()
			ui.Show(func() bool { return editing.Get() == "" }, func() {
				action("完成", checkIcon, soft, func() { open.Set(false) })
			})
		})
		ui.Text("短码与总览一致，用于区分同名目录。设置相同别名可合并统计，清空后恢复。").Style(caption)
		ui.Box().Style(line)
		ui.ScrollView().Label("项目别名列表").ScrollbarStyle(scrollBar).Style(scrollArea, scrollInset).Children(func() {
			ui.For(func() []index.Alias {
				if d := v.current(); d != nil {
					return d.Aliases
				}
				return nil
			}, func(a index.Alias) string { return a.Project.ID }, func(a index.Alias) {
				id := a.Project.ID
				ui.Row().Style(row, s.Height(44), s.NoShrink(true)).Children(func() {
					title := a.Project.Name + " " + localTag(id)
					word(title, 13, s.Medium, ink).Style(equal).Tooltip(title)
					ui.Show(func() bool { return editing.Get() == id }, func() {
						save := func() {
							value := strings.TrimSpace(draft.Peek())
							if len([]rune(value)) > 48 {
								warning.Set("别名最多 48 个字符")
								return
							}
							if value == a.Title || v.submit(monitor.Command{Action: monitor.Alias, ProjectID: id, Title: value}) {
								cancel()
							} else {
								warning.Set("暂时无法保存，请稍后重试")
							}
						}
						input := ui.TextInput(draft).Placeholder("项目名称").OnSubmit(save).Label("编辑别名").Style(s.Width(194))
						input.Focus()
						action("取消", nil, quiet, cancel)
						action("保存", nil, strong, save)
					}, func() {
						word(a.Title, 13, s.Medium, accent).Style(s.MaxWidth(200)).Tooltip(a.Title)
						ui.Show(func() bool { return editing.Get() == "" }, func() {
							action("编辑", editIcon, quiet, func() { draft.Set(a.Title); editing.Set(id) }).Label("编辑 " + title)
						})
					})
				})
			})
		})
		ui.Show(func() bool { return warning.Get() != "" }, func() {
			ui.Text(warning.Get).Style(s.FontSize(12), s.TextColor(danger))
		})
	})
}
