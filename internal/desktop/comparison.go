package desktop

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

type answerMode int

const (
	showList answerMode = iota
	compareGeneration
	compareTokens
	compareCost
	compareResponse // alternate label and scale for sessions without any decode clock
)
const groupSize = 8

func (mode answerMode) title() string {
	return [...]string{"问答明细", "生成速度 · tok/s", "Token 总量 · tok", "预估费用 · USD", "响应速度 · tok/s（含等待）"}[mode]
}

func (mode answerMode) forSession(x *usage.Session) answerMode {
	if mode == compareGeneration && x != nil && x.IncludesWait() {
		return compareResponse
	}
	return mode
}

// No interpolation. A column is always exactly one identifiable question,
// even if its model calls occupy the same minute as adjacent questions.
func (mode answerMode) value(m usage.Metrics) (float64, string) {
	switch mode {
	case compareGeneration, compareResponse:
		n, ok := m.Speed()
		if mode == compareGeneration && m.IncludesWait() {
			return 0, "仅响应"
		}
		if !ok {
			return 0, "未计时"
		}
		return n, estimate(generationText(m.Rate))
	case compareCost:
		if m.Responses == 0 {
			return 0, "待记录"
		}
		if m.Cost.Overflow || m.Cost.Priced == 0 {
			return 0, "未定价"
		}
		return float64(m.Cost.NanoUSD()), costText(m.Cost)
	default:
		if m.Responses == 0 {
			return 0, "待记录"
		}
		return float64(m.Total()), totalText(m, glance)
	}
}

func answerControls(selected func() *usage.Session, mode *ui.Signal[answerMode]) {
	ui.Row().Style(row, s.NoShrink(true), s.Height(61), s.PaddingTop(9)).Children(func() {
		ui.Text(func() string { return mode.Get().forSession(selected()).title() }).Style(section)
		ui.Dynamic(func() {
			x := selected()
			if x == nil {
				return
			}
			if x.Tool == usage.Gravity && x.BackgroundThreads > 0 {
				word(fmt.Sprintf("%d 个后台任务", x.BackgroundThreads), 12, s.Regular, muted).
					Tooltip(fmt.Sprintf("有 %d 条用量只能确认所属会话，不分摊到具体问答。", x.Unassigned) + backgroundHint(x.Metrics))
			} else if x.Unassigned > 0 {
				word(fmt.Sprintf("%d 条仅计入会话", x.Unassigned), 11, s.Medium, warning).Tooltip("暂时无法确认对应的主问答，这些用量只计入会话和全局总量。")
			} else if mode.Get() == showList {
				word(fmt.Sprintf("%d 次", x.Questions), 12, s.Regular, muted)
				if x.BackgroundThreads > 0 {
					word(fmt.Sprintf("·  %d 个后台任务", x.BackgroundThreads), 12, s.Regular, muted).Tooltip("同一会话的后台线程已归入对应问答，不单独计为提问。" + backgroundHint(x.Metrics))
				}
			}
		})
		ui.Spacer()
		ui.DynamicOn(func() answerMode {
			x := selected()
			if x == nil || x.Questions == 0 {
				return showList
			}
			return compareGeneration.forSession(x)
		}, func(speed answerMode) {
			if speed == showList {
				return
			}
			ui.Row().Style(row, s.Gap(2), s.Padding(2), s.Background(field), s.Radius(8)).Children(func() {
				for i, title := range []string{"列表", "生成速度", "用量", "预估费用"} {
					m := answerMode(i)
					if m == compareGeneration && speed == compareResponse {
						title = "响应速度"
					}
					on := func() bool { return mode.Get() == m }
					b := ui.ButtonBase().Label("逐问"+title).Style(s.Height(24), s.PaddingX(9), s.Radius(6), s.TextColor(muted), s.Hover(s.TextColor(ink)), s.When(on, s.Background(paper), lift, s.TextColor(ink))).
						OnClick(func() { mode.Set(m) })
					b.Children(func() { ui.Text(title).Style(s.FontSize(11.5), s.FontWeight(s.Medium)) })
				}
			})
		})
	})
}

// end==0 follows new answers. Paging back anchors an ordinal so a new
// question doesn't move the selected set while it is being inspected.
func (c *scopeView) comparison(sess *usage.Session, mode answerMode, end *ui.Signal[int]) {
	mode = mode.forSession(sess)
	total := len(sess.Answers)
	hi := end.Get()
	if hi <= 0 || hi > total {
		hi = total
	}
	lo := max(1, hi-groupSize+1)
	x := c.selection.Get()
	ui.Row().Style(row, s.Height(30), s.PaddingX(10), s.Radius(8), s.Background(canvas), s.NoShrink(true)).Children(func() {
		word("每柱一次问答", 11, s.Medium, muted)
		ui.Spacer()
		if total > groupSize {
			action("上一组", nil, quiet, func() {
				if lo > 1 {
					end.Set(lo - 1)
				}
			}).Disabled(lo == 1).Style(s.Height(22), s.FontSize(11), s.TextColor(accent), s.Disabled(s.TextColor(axis), s.Opacity(.55)))
		}
		rangeText := fmt.Sprintf("第 %d – %d 问   /   共 %d 问", lo, hi, total)
		if lo == hi {
			rangeText = fmt.Sprintf("第 %d 问   /   共 %d 问", lo, total)
		}
		word(rangeText, 11, s.Medium, bodyText).Style(num, s.MinWidth(145), s.TextAlign(s.Center))
		if total > groupSize {
			action("下一组", nil, quiet, func() {
				if hi >= total {
					return
				}
				if hi+groupSize >= total {
					end.Set(0)
				} else {
					end.Set(hi + groupSize)
				}
			}).Disabled(hi >= total).Style(s.Height(22), s.FontSize(11), s.TextColor(accent), s.Disabled(s.TextColor(axis), s.Opacity(.55)))
		}
	})
	var peak float64
	allMissing := true
	for i := lo; i <= hi; i++ {
		n, text := mode.value(sess.Answers[total-i].Metrics)
		if text != "未计时" && text != "仅响应" && text != "待记录" && text != "未定价" {
			allMissing = false
		}
		peak = max(peak, n)
	}
	if allMissing {
		title, hint := "这组回答缺少生成计时", "可以切换到用量或预估费用查看已有记录。"
		if mode == compareCost {
			title, hint = "这组回答暂无预估费用", "缺少用量记录或模型价格时，费用暂时留空。"
		}
		if mode == compareTokens {
			title, hint = "等待用量记录", "回复计时已到，输入和输出将在用量写入后显示。"
		}
		ui.Column().Style(s.Grow(1.45), s.Basis(0), centered, s.Gap(6), s.MinHeight(0)).Children(func() {
			word(title, 14, s.Medium, bodyText)
			word(hint, 12, s.Regular, muted)
		})
	}
	ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Basis(0), s.Gap(4), s.MarginTop(9), s.Justify(s.Center)).Children(func() {
		for i := lo; i <= hi; i++ {
			a := sess.Answers[total-i]
			val, text := mode.value(a.Metrics)
			chosen := x.Answer != nil && a.ID == x.Answer.ID
			label := fmt.Sprintf("第 %d 问", i)
			hint := label + " · " + localStamp(a.Last) + "\n" + mode.title() + "   " + text
			if mode == compareTokens {
				hint += backgroundHint(a.Metrics)
			}
			if mode == compareCost {
				hint = label + " · " + localStamp(a.Last) + "\n" + costHint(a.Cost)
			}
			if mode == compareGeneration || mode == compareResponse {
				hint += "\n" + genHint(a.Metrics)
				if text == "仅响应" {
					hint += "\n响应速度 " + generationText(a.Rate) + " tok/s（含等待）"
				}
			}
			col, labelColor := pair("#F8B695", "#945031"), bodyText
			if chosen {
				col, labelColor = flame, accent
			}
			b := ui.ButtonBase().Label("对比"+label).Tooltip(hint).Style(equal, s.MaxWidth(111), s.Height(s.Fill), s.Radius(8), s.Padding(0), s.Hover(s.Background(field))).OnClick(func() {
				end.Set(hi)
				c.browsing().answerView(sess.ID).revealTurn = true
				c.choose(usage.Focus{Session: sess.ID, Turn: a.ID})
			})
			b.Children(func() {
				ui.Box().Style(fill).Draw(func(p *ui.Painter, box ui.Rect) {
					cx, base := box.X+box.W/2, box.Y+box.H-32
					w := min(float32(36), box.W*.48)
					h := max(float32(1), box.H-65)
					inkColor := labelColor
					if text == "未计时" || text == "仅响应" || text == "待记录" || text == "未定价" {
						inkColor = axis
					}
					if val > 0 && peak > 0 {
						dy := max(float32(2), float32(math.Round(val/peak*float64(h))))
						rect := ui.Rect{X: cx - w/2, Y: base - dy, W: w, H: dy}
						p.FillGradient(rect, ui.LinearGradient{From: col, To: col.Alpha(.77), Angle: 180}, min(6, dy/2))
						drawLabel(p, text, cx, base-dy-13, .5, 12, s.Semibold, inkColor)
					} else {
						p.Fill(ui.Rect{X: cx - 5, Y: base - 3, W: 10, H: 2}, axis.Alpha(.58), 1)
						if !allMissing {
							drawLabel(p, text, cx, base-16, .5, 11, s.Medium, inkColor)
						}
					}
					drawLabel(p, label, cx, base+17, .5, 11, s.Medium, labelColor)
				})
			})
		}
	})
}
