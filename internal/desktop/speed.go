package desktop

import (
	"fmt"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/monitor"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

type speedKind int

const (
	automatic speedKind = iota
	generation
	consumption
)

func (kind speedKind) label() string {
	if kind == generation {
		return "生成速度"
	}
	return "消耗速度"
}

func (kind speedKind) unit() string {
	if kind == generation {
		return "tok/s"
	}
	return "tok/min"
}

func primary(r usage.Rate) speedKind {
	if _, ok := r.Generation(); ok {
		return generation
	}
	return consumption
}

func (kind speedKind) value(r usage.Rate) (float64, bool) {
	if kind == generation {
		return r.Generation()
	}
	return float64(r.Total()), true
}

func (kind speedKind) text(r usage.Rate, monitored bool) string {
	if kind == consumption {
		if r.Responses == 0 && !monitored {
			return "—"
		}
		return short(r.Total())
	}
	v, ok := r.Generation()
	if !ok {
		return "—"
	}
	if v < .1 {
		return "<0.1"
	}
	if v >= 1000 {
		return glance(int64(math.Round(v)))
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", v), ".0")
}

// Preserve an upper-bound reading without combining two qualifiers.
func estimate(value string) string {
	if value == "—" || strings.HasPrefix(value, "<") {
		return value
	}
	return "≈" + value
}

func (kind speedKind) hint(r usage.Rate, monitored bool) string {
	if kind == generation {
		if r.Timed == 0 {
			return "近 60 秒没有带完整计时的 Codex 回复。Claude Code 和 Antigravity 当前只统计消耗速度。"
		}
		if r.FromMessages {
			return fmt.Sprintf("近 60 秒完成了 %d 条可计时的回复。按回复内容 Token 数和各自耗时估算，不计工具执行时间。", r.Timed)
		}
		return fmt.Sprintf("近 60 秒有 %d / %d 条响应可估算。按生成时长加权，含推理输出。", r.Timed, r.Responses)
	}
	if !monitored && r.Responses == 0 {
		return "没有可用的已开启来源。"
	}
	return "近 60 秒已记录的输入与输出之和，含缓存读取，共 " + number(r.Total()) + " tokens。"
}

func tracking(d *monitor.Snapshot, filter usage.Tool) bool {
	if d == nil {
		return false
	}
	for t, src := range d.Sources {
		if (filter == "" || filter == t) && src.Enabled && !src.Missing && !src.Failed && src.LastEvent != 0 {
			return true
		}
	}
	return false
}

func hasRates(r *usage.Rates, kind speedKind) bool {
	for _, p := range r.Points {
		if (kind == generation && p.Timed > 0) || (kind == consumption && p.Responses > 0) {
			return true
		}
	}
	return false
}

func anySpeeds(r *usage.Rates) bool {
	return hasRates(r, generation) || hasRates(r, consumption)
}

// A past reading may help explain a gap, but must never become the live
// primary value or be sent to the menu bar as a current speed.
func latestGeneration(r *usage.Rates) (usage.Rate, int) {
	for i := len(r.Points) - 1; i >= 0; i-- {
		if r.Points[i].Timed > 0 {
			return r.Points[i], len(r.Points) - 1 - i
		}
	}
	return r.Current(), 0
}

func chartSpeed(r *usage.Rates, pref speedKind) speedKind {
	if pref != automatic && hasRates(r, pref) {
		return pref
	}
	if !hasRates(r, consumption) && hasRates(r, generation) {
		return generation
	}
	return primary(r.Current())
}

// The two clocks have different denominators. Never put them on one axis.
// The primary readout follows available evidence, even during a manual
// inspection of the other curve.
func speedHeader(r *usage.Rates, monitored bool, pref *ui.Signal[speedKind], tray bool) {
	cur := r.Current()
	first, second := primary(cur), generation
	if first == generation {
		second = consumption
	}
	selected := chartSpeed(r, pref.Get())
	size := ui.Current().Size()
	narrow := func() bool { return size.Get().Width < 975 }
	style := s.Of(row, grow, s.Gap(29), s.When(narrow, s.Gap(17)))
	if tray {
		style = s.Of(row, s.Height(64), s.MarginTop(8), s.Gap(14))
	}
	ui.Row().Style(style).Children(func() {
		for i, kind := range []speedKind{first, second} {
			if i == 1 {
				ui.Box().Style(s.Width(1), s.Height(41), s.Background(faint), s.NoShrink(true))
			}
			labelSize, numSize, unitSize, height, top := 14, 38, 15, 45, 0
			if tray {
				labelSize, numSize, unitSize, height = 12, 27, 12, 34
			} else if i == 1 {
				numSize, top = 30, 7
			}
			color, indicator := ink, axis
			if kind == selected {
				indicator = flame
			} else {
				color = bodyText
			}
			sample, ago := cur, 0
			if kind == generation {
				sample, ago = latestGeneration(r)
			}
			value := kind.text(sample, monitored)
			if ago > 0 {
				value = estimate(value)
			}
			if kind == consumption && len(value) > 6 {
				value = glance(cur.Total())
			}
			if tray && len(value) > 5 {
				numSize, top = 22, 4
			}
			if value == "—" {
				color = axis
			}
			hint := kind.hint(cur, monitored)
			if ago > 0 {
				hint = fmt.Sprintf("近 60 秒无计时样本。显示 %d 分钟前的估算值。", ago)
			}
			available := hasRates(r, kind)
			if available {
				hint += " 点击查看近 15 分钟趋势。"
			}
			b := ui.ButtonBase().Style(s.Align(s.Center), s.Justify(s.Start), s.Radius(8), s.Gap(4)).
				Label("查看" + kind.label()).Tooltip(hint)
			if tray {
				b.Style(equal)
			} else {
				b.Style(s.MinWidth(0))
				if i == 0 {
					// Keep the second reading stable as the leading digits change.
					if kind == generation {
						b.Style(s.Width(146), s.When(narrow, s.Width(132)), s.NoShrink(true))
					} else {
						b.Style(s.Width(192), s.When(narrow, s.Width(175)), s.NoShrink(true))
					}
				}
			}
			if available {
				b.OnClick(func() {
					if kind == first {
						pref.Set(automatic)
					} else {
						pref.Set(kind)
					}
				})
			}
			b.Children(func() {
				ui.Column().Style(s.Gap(4), s.MinWidth(0)).Children(func() {
					ui.Row().Style(row, s.Gap(6)).Children(func() {
						dot(indicator, 6)
						word(kind.label(), labelSize, s.Medium, bodyText)
						if kind == generation && (cur.Responses > 0 || sample.Timed > 0) {
							status := "估算"
							if ago > 0 {
								status = fmt.Sprintf("%d 分钟前", ago)
							} else if cur.Timed == 0 {
								status = "未计时"
							}
							word(status, 11, s.Medium, muted).Style(s.Background(field), s.Radius(4), s.Padding(1, 5))
						}
					})
					ui.Row().Style(s.Align(s.Baseline), s.PaddingTop(top), s.Gap(6), s.Height(height)).Children(func() {
						n := word(value, numSize, s.Semibold, color).Style(s.LetterSpacing(-1.25), s.FontFeatures("tnum"))
						if !tray {
							n.Style(s.When(narrow, s.FontSize(numSize-4)))
						}
						word(kind.unit(), unitSize, s.Medium, muted)
					})
				})
			})
		}
	})
}

func rateTip(p *ui.Painter, b ui.Rect, pt ui.Point, i int, r usage.Rate) {
	const w, h = 224, 88
	left := pt.X + 15
	if left+w > b.X+b.W {
		left = pt.X - w - 15
	}
	box := ui.Rect{X: max(b.X, left), Y: max(b.Y, min(pt.Y-h/2, b.Y+b.H-h)), W: w, H: h}
	p.Shadow(box, 11, 0, 4, 18, 0, black.Alpha(.15))
	p.Fill(box, paper, 11)
	p.Border(box, edge, 1, 11)
	ago := usage.RatePoints - i - 1
	when := fmt.Sprintf("%d – %d 分钟前", ago+1, ago)
	if ago == 0 {
		when = "最近 60 秒"
	}
	drawLabel(p, when, box.X+13, box.Y+17, 0, 12, s.Semibold, ink)
	detail := fmt.Sprintf("%d 条记录", r.Responses)
	if r.FromMessages {
		detail = fmt.Sprintf("%d 条计时回复", r.Timed)
	}
	drawLabel(p, detail, box.X+w-13, box.Y+17, 1, 11, s.Regular, muted)
	for j, k := range []speedKind{generation, consumption} {
		yy := box.Y + 42 + float32(j)*23
		label := k.label()
		value := k.text(r, true)
		if k == generation && r.Timed > 0 {
			label += " · 估算"
		}
		if k == consumption {
			value = number(r.Total())
		}
		if value != "—" {
			value += " " + k.unit()
		}
		drawLabel(p, label, box.X+13, yy, 0, 12, s.Regular, muted)
		drawLabel(p, value, box.X+w-13, yy, 1, 12, s.Semibold, ink)
	}
}

func speedTrend(r *usage.Rates, pref speedKind, report usage.Report, d *monitor.Snapshot) {
	kind := chartSpeed(r, pref)
	available := hasRates(r, kind)
	ui.Row().Style(row, s.Height(23), s.MarginBottom(4), s.NoShrink(true)).Children(func() {
		title, detail := kind.label()+" · "+kind.unit(), "近 15 分钟 · 每点 60 秒"
		if !available {
			title, detail = "今日用量 · 按小时", "近 15 分钟暂无记录"
		}
		word(title, 13, s.Medium, bodyText)
		ui.Spacer()
		word(detail, 12, s.Regular, muted)
	})
	if !available {
		trend(report, usage.Today, d.Time, totalView)
		return
	}
	const n = usage.RatePoints
	values, known, labels := make([]float64, n), make([]bool, n), make([]string, n)
	for i, p := range r.Points {
		values[i], known[i] = kind.value(p)
		ago := n - 1 - i
		switch ago {
		case 0:
			labels[i] = "现在"
		case 5, 10, 14:
			labels[i] = fmt.Sprintf("%d 分钟前", ago)
		}
	}
	plot(kind.label()+"趋势", values, known, labels, flame, false, func(p *ui.Painter, b ui.Rect, pt ui.Point, i int) {
		rateTip(p, b, pt, i, r.Points[i])
	})
}
