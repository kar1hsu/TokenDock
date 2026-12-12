package desktop

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

// Dashboard and flyout share the same focus. The date and filters on the
// trend pages are deliberately independent of this selection.
func (v *view) activityPage() {
	c := v.scopes(false)
	size := ui.Current().Size()
	compact := func() bool { return size.Get().Width < 960 }
	ui.Show(func() bool {
		a := c.book.Get()
		return a != nil && len(a.Sessions) > 0
	}, func() {
		ui.Row().Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Gap(24), s.When(compact, s.Gap(16))).Children(func() {
			ui.Column().Style(s.Width(222), s.When(compact, s.Width(193)), s.NoShrink(true), s.Height(s.Fill), s.MinHeight(0), s.PaddingBottom(10)).Children(c.sessionList)
			ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(faint))
			ui.Column().Style(equal, s.Height(s.Fill), s.MinHeight(0), s.PaddingBottom(10)).Children(func() {
				ui.Row().Style(row, s.NoShrink(true), s.Height(90), s.When(compact, s.Height(78))).Children(func() {
					ui.Dynamic(func() {
						x := c.selection.Get()
						title := focusTitle(x)
						ui.Column().Style(equal, s.Gap(6)).Children(func() {
							word(title, 21, s.Semibold, ink).Style(s.LetterSpacing(-.5), s.When(compact, s.FontSize(18))).Tooltip(title)
							sub := selectionDetail(x, c.book.Get())
							word(sub, 12, s.Regular, muted).Tooltip(sub)
						})
					})
					c.selector()
				})
				ui.Dynamic(func() {
					x := c.selection.Get()
					if x.Scope == usage.Latest && x.Answer == nil {
						ui.Row().Style(row, s.Background(field), s.Padding(16), s.Radius(10)).Children(func() {
							word("这份日志只能确认会话用量。", 13, s.Medium, bodyText)
							ui.Spacer()
							action("查看会话合计", arrowIcon, soft, func() { c.switchTo(usage.Conversation) })
						})
						return
					}
					readings(x.Metrics, false)
					countsStrip(x.Metrics)
				})
				// Only changing sessions or opening the global view replaces the list.
				// A new snapshot or an answer selection never resets its viewport.
				ui.DynamicOn(func() string {
					x := c.selection.Get()
					if x.Scope == usage.Global {
						return "global"
					}
					if x.Session != nil {
						return x.Session.ID
					}
					return ""
				}, func(id string) {
					if id == "global" {
						c.toolList()
						return
					}
					if id != "" {
						c.answers(id)
					}
				})
			})
		})
	}, func() {
		ui.Dynamic(func() {
			if d := v.current(); d != nil {
				v.empty(d)
			} else {
				ui.Text("正在打开本地索引…").Style(caption)
			}
		})
	})
}

func selectionDetail(x usage.Selection, a *usage.Activity) string {
	if x.Scope == usage.Global && a != nil {
		return fmt.Sprintf("%d 个会话   ·   %d 次问答   ·   已开启来源", len(a.Sessions), x.Questions)
	}
	if x.Session == nil {
		return ""
	}
	parts := []string{x.Session.Tool.Name()}
	if x.Model != "" && x.Model != sessionTitle(x.Session) {
		parts = append(parts, x.Model)
	}
	if x.Last > 0 {
		parts = append(parts, localStamp(x.Last))
	}
	if x.Scope == usage.Latest && x.DurationMS > 0 {
		parts = append(parts, durationText(x.DurationMS))
	}
	return strings.Join(parts, "   ·   ")
}

func (c *scopeView) follow() {
	ui.Dynamic(func() {
		f := c.focus.Get()
		if f.Session == "" && f.Scope != usage.Global {
			ui.Row().Style(row, s.Gap(5), s.PaddingX(5)).Children(func() {
				dot(turquoise, 5)
				word("跟随最新", 11, s.Medium, muted)
			})
			return
		}
		action("回到最新", nil, quiet, func() { c.choose(usage.Focus{}) }).Style(s.FontSize(12), s.TextColor(accent), s.PaddingX(5), s.Height(25))
	})
}

// Only disambiguate independent chats that share a tool and display name.
// The short local code never contains a client thread ID or a chat title.
type sessionRow struct {
	usage.Session
	tag string
}

func sessionRows(a *usage.Activity) []sessionRow {
	if a == nil {
		return nil
	}
	type group struct {
		tool  usage.Tool
		title string
	}
	count := make(map[group]int)
	for i := range a.Sessions {
		s := &a.Sessions[i]
		count[group{s.Tool, sessionTitle(s)}]++
	}
	rows := make([]sessionRow, len(a.Sessions))
	for i, s := range a.Sessions {
		rows[i].Session = s
		if count[group{s.Tool, sessionTitle(&s)}] > 1 {
			rows[i].tag = "#" + strings.ToUpper(usage.Digest("local-session-label", s.ID)[:5])
		}
	}
	return rows
}

func (c *scopeView) sessionList() {
	ui.Row().Style(row, s.Height(63), s.NoShrink(true), s.PaddingX(4)).Children(func() {
		word("会话", 17, s.Semibold, ink)
		ui.Text(func() string {
			if a := c.book.Get(); a != nil {
				return number(int64(len(a.Sessions)))
			}
			return ""
		}).Style(caption, num)
		ui.Spacer()
		c.follow()
	})
	list := ui.List(func() []sessionRow {
		return sessionRows(c.book.Get())
	}, func(item sessionRow) string { return item.ID }, func(item sessionRow, _ ui.ListRow) {
		on := func() bool { sel := c.selection.Get().Session; return sel != nil && sel.ID == item.ID }
		title := sessionTitle(&item.Session)
		full := title
		if item.tag != "" {
			full += " " + item.tag
		}
		stamp := localStamp(item.Last)
		n := fmt.Sprintf("%d 问", item.Questions)
		if item.Questions == 0 {
			n = "仅合计"
		}
		b := ui.ButtonBase().Label("会话 "+full+" "+stamp).Style(row, s.Height(56), s.Width(s.Fill), s.PaddingX(10), s.Gap(10), s.Radius(9),
			s.Hover(s.Background(field)), s.When(on, s.Background(tint), s.Hover(s.Background(tint)))).
			Tooltip(item.Tool.Name() + " · " + full + "\n开始于 " + time.UnixMilli(item.First).Local().Format("2006/01/02 15:04:05") + "\n" + n + " · " + totalText(item.Metrics, number) + " tokens" + backgroundHint(item.Metrics)).
			OnClick(func() { c.choose(usage.Focus{Scope: usage.Conversation, Session: item.ID}) })
		b.Children(func() {
			toolIcon(item.Tool, 27)
			ui.Column().Style(equal, s.Gap(5)).Children(func() {
				ui.Row().Style(row, s.Gap(5)).Children(func() {
					word(title, 13, s.Semibold, ink).Style(equal, s.When(on, s.TextColor(accent)))
					if item.tag != "" {
						word(item.tag, 10, s.Medium, muted).Style(num, s.NoShrink(true)).Tooltip("同名会话的本机区分码")
					}
				})
				ui.Row().Style(row, s.Gap(4)).Children(func() {
					word(stamp, 11, s.Regular, muted).Style(num)
					ui.Spacer()
					word(n, 11, s.Medium, muted).Style(s.MinWidth(0))
				})
			})
		})
	}).RowHeight(60).KeepOffset(true).Style(s.Grow(1), s.Basis(0), s.MinHeight(0))
	list.Label("会话列表")
	ui.Watch(c.focus.Get, func(f, prev usage.Focus) {
		if f.Scope == usage.Global || f == prev || f.Turn != "" && prev.Turn != f.Turn {
			return
		}
		x := c.selection.Peek()
		if x.Session == nil {
			return
		}
		sessions := c.book.Peek().Sessions
		for i := range sessions {
			if sessions[i].ID == x.Session.ID {
				list.ScrollTo(i, 0)
				return
			}
		}
	})
}

func totalText(m usage.Metrics, format func(int64) string) string {
	if m.Responses == 0 {
		return "—"
	}
	return breakdown(m.Total(), m.Partial, format)
}

func amountParts(m usage.Metrics, format func(int64) string) [4]string {
	if m.Responses == 0 {
		return [4]string{"—", "—", "—", "—"}
	}
	return [4]string{format(m.Input), breakdown(m.Read, m.Missing&usage.NoRead != 0, format), breakdown(m.Output, m.Partial, format), breakdown(m.Reason, m.Missing&usage.NoReason != 0, format)}
}

// Use the same two clocks in both surfaces. Unknown durations have a visible
// explanation and never turn into zero, a cross-turn fallback or a timer.
func readings(m usage.Metrics, tray bool) {
	type stat struct{ title, value, unit, hint, badge string }
	gen := stat{"生成速度", generation.text(m.Rate, true), "tok/s", genHint(m), "估算"}
	use := stat{"消耗速度", consumedSpeed(m), "tok/min", usageHint(m), ""}
	if m.Timed == 0 {
		gen.badge = "未计时"
	}
	if m.Measured == 0 {
		use.badge = "未计时"
		if m.Partial {
			use.badge = "用量不全"
		}
	} else if m.Measured < m.Questions || m.Unassigned > 0 {
		use.badge = "部分"
	}
	stats := []stat{gen, use}
	if m.Timed == 0 && m.Measured > 0 {
		stats[0], stats[1] = use, gen
	}
	if !tray {
		value := totalText(m, number)
		exact := value
		if len(value) > 9 {
			value = totalText(m, short)
		}
		badge := ""
		if m.Responses == 0 {
			badge = "等待用量记录"
		} else if m.Partial {
			badge = "部分"
		}
		stats = append(stats, stat{"Token 总量", value, "", "输入与输出合计 " + exact + " tokens，含缓存读取和推理。", badge})
	}
	height, gap, sz := 86, 21, 32
	if tray {
		height, gap, sz = 72, 13, 26
	}
	size := ui.Current().Size()
	narrow := func() bool { return !tray && size.Get().Width < 970 }
	ui.Row().Style(row, s.NoShrink(true), s.Height(height), s.Gap(gap), s.When(narrow, s.Gap(13))).Children(func() {
		for i, it := range stats {
			if i > 0 {
				ui.Box().Style(s.Width(1), s.Height(39), s.Background(faint), s.NoShrink(true))
			}
			textColor := ink
			if it.value == "—" {
				textColor = axis
			}
			ui.Column().Style(equal, s.Gap(5)).Tooltip(it.hint).Children(func() {
				ui.Row().Style(row, s.Gap(5)).Children(func() {
					if i == 0 && it.value != "—" {
						dot(flame, 6)
					}
					word(it.title, 12, s.Medium, bodyText)
					if it.badge != "" {
						word(it.badge, 10, s.Medium, muted).Style(s.Background(field), s.Radius(4), s.Padding(1, 4))
					}
				})
				ui.Row().Style(s.Align(s.Baseline), s.Gap(5), s.Height(sz+7)).Children(func() {
					textSize := sz
					if len(it.value) > 6 || tray && len(it.value) > 4 {
						textSize -= 4
					}
					word(it.value, textSize, s.Semibold, textColor).Style(num, s.LetterSpacing(-1.1), s.When(narrow, s.FontSize(textSize-4))).Tooltip(it.hint)
					if it.unit != "" {
						word(it.unit, 12, s.Medium, muted)
					}
				})
			})
		}
	})
}

func countsStrip(m usage.Metrics) {
	size := ui.Current().Size()
	ui.Row().Style(row, s.Background(canvas), s.Radius(10), s.Height(67), s.MarginTop(8), s.NoShrink(true), s.PaddingX(16), s.Gap(13)).Children(func() {
		vals := amountParts(m, number)
		shorts := amountParts(m, short)
		labels := []string{"输入", "其中缓存读取", "输出", "其中推理"}
		if m.BackgroundTokens > 0 {
			labels = append(labels, "其中后台")
		}
		for i, label := range labels {
			if i == 2 || i == 4 {
				ui.Box().Style(s.Width(1), s.Height(32), s.Background(edge), s.NoShrink(true))
			}
			ui.Column().Style(equal, s.Gap(4)).Children(func() {
				word(label, 12, s.Regular, muted)
				var text, compact, hint string
				if i == 4 {
					text, compact = number(m.BackgroundTokens), short(m.BackgroundTokens)
					hint = strings.TrimSpace(backgroundHint(m))
				} else {
					text, compact, hint = vals[i], shorts[i], vals[i]
				}
				ui.Text(func() string {
					if len(text) > 12 || (len(labels) == 5 && len(text) > 9 && size.Get().Width < 1030) {
						return compact
					}
					return text
				}).Style(num, s.SingleLine(true), s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(bodyText)).Tooltip(hint)
			})
		}
	})
}

func detailHeading(title string, desc func() string) {
	ui.Row().Style(row, s.NoShrink(true), s.Height(61), s.PaddingTop(9)).Children(func() {
		ui.Text(title).Style(section)
		ui.Spacer()
		ui.Text(desc).Style(caption, s.SingleLine(true))
	})
}

var nameCell = s.Of(equal, s.Grow(1.24))
var detailRow = s.Of(row, s.PaddingX(11), s.Gap(7), s.Radius(8), s.Width(s.Fill), s.NoShrink(true))

func detailsHeader(first string) {
	ui.Row().Style(detailRow, s.Height(30), s.Background(canvas)).Children(func() {
		word(first, 11, s.Medium, muted).Style(nameCell)
		for _, txt := range []string{"生成 tok/s", "消耗 tok/min", "输入", "输出", "Token 总量"} {
			word(txt, 11, s.Medium, muted).Style(equal, s.TextAlign(s.End))
		}
	})
}

func metricCells(m usage.Metrics) {
	vals := amountParts(m, short)
	tips := amountParts(m, number)
	hints := []string{genHint(m), usageHint(m), tips[0], tips[2], totalText(m, number) + backgroundHint(m)}
	total := totalText(m, number)
	if len(total) > 10 {
		total = totalText(m, short)
	}
	for i, val := range []string{estimate(generation.text(m.Rate, true)), consumedSpeed(m), vals[0], vals[2], total} {
		col, w := bodyText, s.Regular
		if i == 4 {
			col, w = ink, s.Semibold
		}
		if val == "—" {
			col = axis
		}
		word(val, 12, w, col).Style(equal, num, s.TextAlign(s.End)).Tooltip(hints[i])
	}
}

func (c *scopeView) answers(id string) {
	selected := func() *usage.Session {
		if x := c.selection.Get().Session; x != nil && x.ID == id {
			return x
		}
		return nil
	}
	mode := ui.NewSignal(showList)
	end := ui.NewSignal(0)
	c.answerControls(selected, mode, end)
	ui.Watch(c.focus.Get, func(f, prev usage.Focus) {
		if f == (usage.Focus{}) && f != prev {
			end.Set(0)
		}
	})
	ui.Show(func() bool { x := selected(); return x != nil && len(x.Answers) > 0 }, func() {
		ui.Show(func() bool { return mode.Get() == showList }, func() {
			detailsHeader("问答")
			list := ui.List(func() []usage.Answer {
				if x := selected(); x != nil {
					return x.Answers
				}
				return nil
			}, func(a usage.Answer) string { return a.ID }, func(a usage.Answer, r ui.ListRow) {
				on := func() bool { x := c.selection.Get().Answer; return x != nil && x.ID == a.ID }
				stamp := time.UnixMilli(a.Last).Local().Format("01/02 15:04:05")
				b := ui.ButtonBase().Label("查看问答 "+stamp).Style(detailRow, s.Height(46), s.Hover(s.Background(field)), s.When(on, s.Background(tint), s.Hover(s.Background(tint)))).
					OnClick(func() { c.choose(usage.Focus{Session: id, Turn: a.ID}) })
				b.Children(func() {
					ui.Column().Style(nameCell, s.Gap(2)).Tooltip(stamp + " · " + a.Model).Children(func() {
						ui.Text(func() string {
							if x := selected(); x != nil {
								return fmt.Sprintf("第 %d 问", len(x.Answers)-r.Index())
							}
							return ""
						}).Style(s.FontWeight(s.Medium), s.FontSize(12), s.SingleLine(true), s.TextColor(ink), s.When(on, s.TextColor(accent)))
						word(localStamp(a.Last), 10, s.Regular, muted).Style(num)
					})
					metricCells(a.Metrics)
				})
			}).RowHeight(47).KeepOffset(func() bool { return c.focus.Get().Turn == "" }).Style(s.Grow(1), s.Basis(0), s.MinHeight(0))
			list.Label("问答列表")
			// Follow explicit navigation only. Background snapshots can reorder
			// sessions and insert answers without commandeering either scroller.
			ui.Watch(c.focus.Get, func(f, prev usage.Focus) {
				if f.Scope != usage.Latest || f == prev {
					return
				}
				x := c.selection.Peek()
				if x.Session != nil && x.Session.ID == id && x.Answer != nil {
					list.ScrollTo(len(x.Session.Answers)-x.Number, 0)
				}
			})
		}, func() {
			ui.Dynamic(func() {
				if x := selected(); x != nil && len(x.Answers) > 0 {
					c.comparison(x, mode.Get(), end)
				}
			})
		})
	}, func() {
		word("日志缺少问答边界，无法拆分单次回答。", 12, s.Regular, muted).Style(s.MarginTop(16))
	})
}

func (c *scopeView) toolList() {
	detailHeading("工具明细", func() string {
		x := c.selection.Get()
		if x.Unassigned > 0 {
			return fmt.Sprintf("%d 条用量未归属问答", x.Unassigned)
		}
		return "所有已开启来源"
	})
	detailsHeader("工具")
	ui.Dynamic(func() {
		a := c.book.Get()
		if a == nil {
			return
		}
		for _, t := range usage.Tools {
			m, ok := a.ByTool[t]
			if !ok {
				continue
			}
			ui.Row().Style(detailRow, s.Height(52)).Children(func() {
				ui.Row().Style(nameCell, s.Gap(5)).Children(func() {
					toolIcon(t, 21)
					word(t.Name(), 12, s.Medium, ink).Style(s.MinWidth(0)).Tooltip(t.Name())
				})
				metricCells(m)
			})
		}
	})
}
