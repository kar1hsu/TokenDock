package desktop

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/monitor"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

var priceColumns = [...]string{"输入", "输出", "缓存读取", "缓存写入"}

func priceValues(p usage.Prices) [4]int64 {
	return [4]int64{p.Input, p.Output, p.Read, p.Write}
}

func unitText(n int64) string {
	return strings.TrimSuffix(fmt.Sprintf("%d.%03d", n/1000, n%1000), "0")
}

// Parse the exact decimal unit without floating point rounding.
func parseUnit(text string) (int64, bool) {
	whole, fraction, dot := strings.Cut(strings.TrimSpace(text), ".")
	if len(fraction) > 3 || dot && fraction == "" {
		return 0, false
	}
	if whole == "" && dot {
		whole = "0"
	}
	a, err := strconv.ParseUint(whole, 10, 32)
	b, err2 := strconv.ParseUint((fraction + "000")[:3], 10, 16)
	n := int64(a*1000 + b)
	return n, err == nil && err2 == nil && n <= 1_000_000_000
}

func (v *view) priceEditor(open *ui.Signal[bool]) {
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(black.Alpha(.2)))
		panel.Style(popStyle, s.Width(744), s.Height(504), s.Padding(20), s.Gap(12))
		search := ui.NewSignal("")
		editing := ui.NewSignal(false)
		var selected usage.PriceRow
		edit := func(r usage.PriceRow) {
			selected = r
			editing.Set(true)
		}
		ui.Row().Style(row, s.Height(32), s.NoShrink(true)).Children(func() {
			ui.Text("模型定价").Style(section)
			ui.Text("美元 / 百万 Token").Style(caption)
			ui.Spacer()
			ui.Show(func() bool { return !editing.Get() }, func() {
				action("完成", checkIcon, soft, func() { open.Set(false) })
			})
		})
		v.dialogError()
		ui.Show(editing.Get, func() {
			v.priceForm(selected, func() { editing.Set(false) })
		}, func() {
			preview := v.preview.Peek() != nil
			ui.Row().Style(row).Children(func() {
				ui.TextInput(search).Placeholder("搜索模型 ID").Label("搜索模型 ID").Style(grow)
				if !preview {
					action("新增定价", nil, strong, func() { edit(usage.PriceRow{}) })
				}
			})
			cell := s.Of(s.Width(89), s.TextAlign(s.End))
			head := s.Of(row, s.PaddingX(10), s.NoShrink(true), s.Radius(7))
			ui.Row().Style(head, s.Height(32), s.Background(field)).Children(func() {
				word("模型 ID", 12, s.Medium, muted).Style(equal)
				for _, title := range priceColumns {
					word(title, 12, s.Medium, muted).Style(cell)
				}
				if !preview {
					ui.Box().Style(s.Width(40))
				}
			})
			catalog := ui.NewMemoFunc(func() []usage.PriceRow {
				d := v.current()
				if d == nil {
					return nil
				}
				return d.Prices.Rows(d.Rows)
			}, slices.Equal[[]usage.PriceRow])
			rows := ui.NewMemoFunc(func() []usage.PriceRow {
				query := strings.ToLower(strings.TrimSpace(search.Get()))
				var filtered []usage.PriceRow
				for _, r := range catalog.Get() {
					if strings.Contains(r.Model, query) {
						filtered = append(filtered, r)
					}
				}
				return filtered
			}, slices.Equal[[]usage.PriceRow])
			ui.ScrollView().Label("定价列表").ScrollbarStyle(scrollBar).Style(scrollArea, scrollInset).Children(func() {
				ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
					ui.Text("未找到匹配的模型").Style(caption, s.TextAlign(s.Center), s.MarginY(28))
				})
				ui.For(rows.Get, func(r usage.PriceRow) usage.PriceRow { return r }, func(r usage.PriceRow) {
					ui.Row().Style(head, s.Height(41), s.Hover(s.Background(field))).Children(func() {
						word(r.Model, 13, s.Medium, ink).Style(equal).Tooltip(r.Model)
						switch {
						case r.Exact:
							word("自定义", 11, s.Medium, accent)
						case r.Custom:
							word("沿用", 11, s.Medium, accent).Tooltip("沿用 " + r.Base + " 的自定义单价")
						case !r.Known:
							word("未定价", 11, s.Medium, warning)
						case r.Used:
							word("已使用", 11, s.Regular, muted)
						}
						for _, val := range priceValues(r.Prices) {
							txt := "—"
							if r.Known {
								txt = "$" + unitText(val)
							}
							word(txt, 13, s.Regular, bodyText).Style(num, cell).Tooltip(txt)
						}
						if !preview {
							iconAction("编辑定价 "+r.Model, editIcon, func() { edit(r) }).Style(s.MarginLeft(8))
						}
					})
				})
			})
			ui.Box().Style(line)
			ui.Text("仅保存在本机，修改后会重算历史费用。Codex 自动审批只计用量。").Style(caption)
		})
	})
}

func (v *view) priceForm(r usage.PriceRow, closeForm func()) {
	model := ui.NewSignal(r.Model)
	message := ui.NewSignal("")
	var drafts [4]*ui.Signal[string]
	for i, val := range priceValues(r.Prices) {
		text := ""
		if r.Known {
			text = unitText(val)
		}
		drafts[i] = ui.NewSignal(text)
	}
	submit := func(c monitor.Command) {
		if v.submit(c) {
			closeForm()
		}
	}
	save := func() {
		id := strings.ToLower(strings.TrimSpace(model.Peek()))
		if !usage.EditableModel(id) {
			message.Set("请输入有效的模型 ID，Codex 自动审批不参与计价。")
			return
		}
		if r.Model == "" {
			if d := v.live.Peek(); d != nil {
				if existing := d.Prices.Lookup(id); existing.Exact || existing.Known && existing.Base == id {
					message.Set("模型已有单价，请在列表中搜索后编辑。")
					return
				}
			}
		}
		var vals [4]int64
		for i, field := range drafts {
			n, ok := parseUnit(field.Peek())
			if !ok {
				message.Set(priceColumns[i] + "单价应为 0 到 1,000,000 之间的数字，最多 3 位小数。")
				return
			}
			vals[i] = n
		}
		submit(monitor.Command{Action: monitor.SetPrice, Model: id, Price: usage.Prices{
			Input: vals[0], Output: vals[1], Read: vals[2], Write: vals[3],
		}})
	}
	ui.Box().Style(line)
	ui.Column().Style(s.Gap(9), s.MarginY(8)).Children(func() {
		word("模型 ID", 12, s.Medium, muted)
		if r.Model == "" {
			ui.TextInput(model).Placeholder("填写用量记录中的模型 ID").Label("模型 ID").Focus()
		} else {
			word(r.Model, 16, s.Semibold, ink).Tooltip(r.Model)
		}
	})
	ui.Row().Style(row, s.Gap(16)).Children(func() {
		for i, title := range priceColumns {
			ui.Column().Style(equal, s.Gap(8)).Children(func() {
				word(title, 12, s.Medium, bodyText)
				ui.TextInput(drafts[i]).Placeholder("0.00").OnSubmit(save).Label(title + "单价")
			})
		}
	})
	ui.Column().Style(s.Background(field), s.Padding(14), s.Gap(6), s.Radius(8), s.MarginY(8)).Children(func() {
		word("基础单价 · 美元 / 百万 Token", 13, s.Medium, ink)
		ui.Text("普通输入已扣除缓存读取与写入。保存后将按新单价重算本机历史费用。").Style(caption)
		ui.Dynamic(func() {
			tier := usage.PriceBook(nil).Lookup(model.Get())
			if tier.CodexFast {
				ui.Text("Codex 明确标记为 Fast 或 Priority 的请求按 2 倍计价。").Style(caption)
			}
			if tier.Threshold > 0 {
				rule := "输入与缓存 ×2，输出 ×1.5"
				if tier.AllFivefold {
					rule = "所有单价 ×5"
				}
				ui.Text("单次输入超过 " + number(tier.Threshold) + " Token 时，" + rule + "。").Style(caption)
			}
		})
	})
	ui.Spacer()
	ui.Text(message.Get).Style(s.FontSize(12), s.TextColor(danger))
	ui.Row().Style(row).Children(func() {
		if r.Exact {
			action("移除自定义定价", nil, quiet, func() {
				submit(monitor.Command{Action: monitor.ResetPrice, Model: r.Model})
			}).Tooltip("移除后恢复默认单价，没有默认单价的模型将显示未定价。")
		}
		ui.Spacer()
		action("取消", nil, soft, closeForm)
		action("保存定价", checkIcon, strong, save)
	})
}
