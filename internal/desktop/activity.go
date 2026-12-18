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
						book := c.book.Get()
						ui.Column().Style(equal, s.Gap(6)).Children(func() {
							sub := selectionDetail(x, book)
							if x.Session != nil && x.Session.Title != "" && (x.Scope == usage.Conversation || x.Answer != nil) {
								// Keep the answer number visible even for long titles.
								suffix := questionSuffix(x)
								sub = focusProject(x.Session, book) + "   ·   " + sub
								ui.Row().Style(row, s.Gap(0), s.Width(s.Fill)).Children(func() {
									word(x.Session.Title, 21, s.Semibold, ink).Style(s.MinWidth(0), s.Shrink(1), s.LetterSpacing(-.5), s.When(compact, s.FontSize(18))).Tooltip(x.Session.Title)
									word(suffix, 21, s.Semibold, ink).Style(s.NoShrink(true), s.LetterSpacing(-.5), s.When(compact, s.FontSize(18)))
								})
							} else {
								title := focusTitle(x, book)
								word(title, 21, s.Semibold, ink).Style(s.LetterSpacing(-.5), s.When(compact, s.FontSize(18))).Tooltip(title)
							}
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
				if a := d.Activity; a != nil && a.Total.System.Total() > 0 {
					ui.Column().Style(centered, s.Grow(1), s.Gap(10)).Children(func() {
						word("暂无用户问答", 16, s.Semibold, ink)
						word("仅有 Codex 自动审批记录，可在「模型」中查看用量。", 12, s.Regular, muted)
					})
					return
				}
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
	if x.Answer != nil {
		parts = append(parts, modelNames(x.Answer))
		if p := x.Answer.Project; p.ID != "" && p.ID != "mixed" && p.ID != x.Session.Home.ID {
			parts = append(parts, p.Name)
		}
	} else if x.Model != "" && x.Model != "多个模型" {
		parts = append(parts, x.Model)
	}
	if x.Last > 0 {
		parts = append(parts, localStamp(x.Last))
	}
	if x.Scope == usage.Latest && x.DurationMS > 0 {
		parts = append(parts, durationText(x.DurationMS))
	}
	if first := firstTokenText(x.Rate); first != "" {
		parts = append(parts, first)
	}
	return strings.Join(parts, "   ·   ")
}

func modelNames(a *usage.Answer) string {
	if len(a.Models) == 0 {
		return "未记录模型"
	}
	return strings.Join(a.Models, " / ")
}

func (c *scopeView) follow() {
	ui.Show(func() bool {
		f := c.focus.Get()
		if f.Session != "" || f.Scope == usage.Global {
			return true
		}
		if !c.tray {
			b := c.browsing()
			if x := c.selection.Get().Session; x != nil {
				if open, set := b.openProjects.Get()[x.Home.ID]; set && !open {
					return true
				}
				a := b.answerView(x.ID)
				if a.mode.Get() == showList {
					return a.scroll.Y() > 0
				}
				return a.end.Get() > 0
			}
		}
		return false
	}, func() {
		action("回到最新", nil, quiet, c.latest).Style(s.FontSize(12), s.TextColor(accent), s.PaddingX(5), s.Height(25))
	}, func() {
		ui.Row().Style(row, s.Gap(5), s.PaddingX(5)).Children(func() {
			dot(turquoise, 5)
			word("跟随最新", 11, s.Medium, muted)
		})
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

// Keep the reading order identical across scopes and providers, including
// when only a timing sample or only the usage ledger has arrived.
func readings(m usage.Metrics, tray bool) {
	type stat struct{ title, value, unit, hint, badge string }
	gen := stat{speedTitle(m.Rate), generationText(m.Rate), "tok/s", genHint(m), "估算"}
	if m.IncludesWait() {
		gen.badge = "含等待"
	} else if m.Timed == 0 {
		gen.badge = "未计时"
	}
	exact := totalText(m, number)
	total := stat{"Token 总量", exact, "", "输入与输出合计 " + exact + " tokens，含缓存读取和推理。", ""}
	if len(exact) > 10 {
		total.value = totalText(m, short)
	}
	if m.Responses == 0 {
		total.badge = "待记录"
		total.hint = "尚未收到这次回答的用量记录。"
	} else if m.Partial {
		total.badge = "部分"
	}
	total.hint += systemHint(m.System)
	stats := []stat{gen, total}
	if !tray {
		fee := stat{"预估费用", costText(m.Cost), "", costHint(m.Cost), ""}
		switch {
		case m.Cost.Unpriced > 0 && m.Cost.Priced == 0:
			fee.badge = "未定价"
		case m.Cost.Partial || m.Cost.Unpriced > 0:
			fee.badge = "部分"
		}
		stats = append(stats, fee)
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
					if i == 0 {
						marker := flame
						if it.value == "—" {
							marker = axis
						}
						dot(marker, 6)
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
	ui.Row().Style(row, s.Background(canvas), s.Radius(10), s.Height(67), s.MarginTop(8), s.NoShrink(true), s.PaddingX(16), s.Gap(12), s.When(func() bool { return size.Get().Width < 1000 }, s.Gap(8))).Children(func() {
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
					if len(text) > 12 || len(labels) == 5 && len(text) > 9 && size.Get().Width < 1030 {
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

var nameCell = s.Of(equal, s.Grow(1.9))
var detailRow = s.Of(row, s.PaddingX(11), s.Gap(7), s.Radius(8), s.Width(s.Fill), s.NoShrink(true))

func detailsHeader(first string, hasRequests func() bool) {
	ui.Row().Style(detailRow, s.Height(30), s.Background(canvas)).Children(func() {
		word(first, 11, s.Medium, muted).Style(nameCell)
		speedColumn(hasRequests).Style(equal, s.TextAlign(s.End))
		for _, txt := range []string{"Token 总量", "输入", "输出", "预估费用"} {
			word(txt, 11, s.Medium, muted).Style(equal, s.TextAlign(s.End))
		}
	})
}

func metricCells(m usage.Metrics) {
	vals := amountParts(m, short)
	tips := amountParts(m, number)
	hints := []string{genHint(m), totalText(m, number) + backgroundHint(m) + systemHint(m.System), tips[0], tips[2], costHint(m.Cost)}
	total := totalText(m, number)
	if len(total) > 10 {
		total = totalText(m, short)
	}
	for i, val := range []string{speedCell(m.Rate), total, vals[0], vals[2], costText(m.Cost)} {
		col, w := bodyText, s.Regular
		if i == 1 {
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
	a := c.browsing().answerView(id)
	mode, end := a.mode, a.end
	answerControls(selected, mode)
	ui.Show(func() bool { x := selected(); return x != nil && len(x.Answers) > 0 }, func() {
		ui.Show(func() bool { return mode.Get() == showList }, func() {
			detailsHeader("问答 / 模型", func() bool { x := selected(); return x != nil && x.RequestSamples() > 0 })
			list := ui.List(func() []usage.Answer {
				if x := selected(); x != nil {
					return x.Answers
				}
				return nil
			}, func(a usage.Answer) string { return a.ID }, func(a usage.Answer, r ui.ListRow) {
				on := func() bool { x := c.selection.Get().Answer; return x != nil && x.ID == a.ID }
				stamp := time.UnixMilli(a.Last).Local().Format("01/02 15:04:05")
				b := ui.ButtonBase().Label("查看问答 "+stamp).Style(detailRow, s.Height(46), s.Hover(s.Background(field)), s.When(on, s.Background(tint), s.Hover(s.Background(tint)))).
					OnClick(func() {
						// A new list selection targets that group. Toggling
						// display modes alone should never restart paging.
						if session := selected(); session != nil {
							end.Set(len(session.Answers) - r.Index()/groupSize*groupSize)
						}
						c.choose(usage.Focus{Session: id, Turn: a.ID})
					})
				b.Children(func() {
					models := modelNames(&a)
					ui.Column().Style(nameCell, s.Gap(2)).Tooltip(stamp + "\n" + models).Children(func() {
						ui.Row().Style(row, s.Gap(6)).Children(func() {
							ui.Text(func() string {
								if x := selected(); x != nil {
									return fmt.Sprintf("第 %d 问", len(x.Answers)-r.Index())
								}
								return ""
							}).Style(s.FontWeight(s.Medium), s.FontSize(12), s.SingleLine(true), s.TextColor(ink), s.When(on, s.TextColor(accent)))
							word(localStamp(a.Last), 10, s.Regular, muted).Style(num)
						})
						ui.Row().Style(row, s.Gap(5)).Children(func() {
							if len(a.Models) > 1 {
								word(a.Models[0], 11, s.Regular, muted).Style(s.MinWidth(0))
								word(fmt.Sprintf("+%d", len(a.Models)-1), 10, s.Medium, muted).Style(s.NoShrink(true), s.Background(subtle), s.Radius(4), s.PaddingX(4))
							} else {
								word(models, 11, s.Regular, muted).Style(s.MinWidth(0))
							}
						})
					})
					metricCells(a.Metrics)
				})
			}).RowHeight(47).RowStyle(scrollInset).KeepOffset(func() bool { return c.focus.Get().Turn == "" && a.scroll.Y() == 0 }).
				Style(scrollArea, s.Basis(0))
			list.Label("问答列表").ScrollbarStyle(scrollBar).TrackScroll(a.scroll)
			// A chart selection should be visible when returning to the
			// table. Ordinary tab changes restore the exact reading offset.
			if a.revealTurn {
				a.revealTurn = false
				x := c.book.Peek().Resolve(usage.Focus{Session: id, Turn: a.turn})
				if x.Session != nil && x.Session.ID == id && x.Answer != nil {
					list.ScrollTo(len(x.Session.Answers)-x.Number, 0)
				}
			}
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
	detailsHeader("工具", func() bool { a := c.book.Get(); return a != nil && a.Total.RequestSamples() > 0 })
	ui.Dynamic(func() {
		a := c.book.Get()
		if a == nil {
			return
		}
		for _, t := range toolsByUsage(a.ByTool) {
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
