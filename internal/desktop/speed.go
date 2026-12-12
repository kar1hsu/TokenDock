package desktop

import (
	"fmt"
	"math"
	"strings"
	"time"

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
	return "分钟用量"
}

func (kind speedKind) unit() string {
	if kind == generation {
		return "tok/s"
	}
	return "tok"
}

// Idle minutes sit on the baseline of the live chart only. They never
// become timing samples or dilute answer and session speeds.
func idleMinute(r usage.Rate, monitored bool) bool {
	return r.Timed == 0 && r.Total() == 0 && !r.Partial && (monitored || r.Responses > 0)
}

func (kind speedKind) value(r usage.Rate, monitored bool) (float64, bool) {
	if idleMinute(r, monitored) {
		return 0, true
	}
	if kind == generation {
		return r.Generation()
	}
	return float64(r.Total()), r.Responses > 0
}

func (kind speedKind) text(r usage.Rate, monitored bool) string {
	if kind == consumption {
		if r.Responses == 0 && (!monitored || r.Timed > 0) {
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
			return "本分钟没有可计时的回复。Claude Code 和 Antigravity 日志目前不提供可用的生成计时。"
		}
		if r.FromMessages {
			return fmt.Sprintf("本分钟完成了 %d 条可计时的回复。按回复内容 Token 数和各自耗时估算，不计工具执行时间。", r.Timed)
		}
		return fmt.Sprintf("本分钟有 %d / %d 条响应可估算。按生成时长加权，含推理输出。", r.Timed, r.Responses)
	}
	if r.Responses == 0 && r.Timed > 0 {
		return "回复计时已到，尚未收到本分钟的用量记录。"
	}
	if !monitored && r.Responses == 0 {
		return "没有可用的已开启来源。"
	}
	return "本分钟已记录的输入与输出之和，含缓存读取，共 " + number(r.Total()) + " tokens。"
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

// The trend can show the last measured minute, with its actual time.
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
	if hasRates(r, generation) {
		return generation
	}
	return consumption
}

// Keep the first available curve until an explicit choice. Otherwise a
// late timing record can replace the usage plot while the user reads it.
func rememberSpeed(data *ui.Memo[*statsReport], pref *ui.Signal[speedKind]) {
	ui.Watch(data.Get, func(state, _ *statsReport) {
		if pref.Peek() == automatic && state != nil && state.rates != nil && anySpeeds(state.rates) {
			pref.Set(chartSpeed(state.rates, automatic))
		}
	})
}

// The two clocks have different denominators. Never put them on one axis.
// The primary readout follows available evidence, even during a manual
// inspection of the other curve.
func speedHeader(r *usage.Rates, monitored bool, tab *reportTab) {
	pref, mode := tab.pref, tab.liveMode
	cur := r.Current()
	first, second := chartSpeed(r, automatic), generation
	if first == generation {
		second = consumption
	}
	selected := chartSpeed(r, pref.Get())
	size := ui.Current().Size()
	narrow := func() bool { return size.Get().Width < 975 }
	style := s.Of(row, grow, s.Gap(29), s.When(narrow, s.Gap(17)))

	ui.Row().Style(style).Children(func() {
		for i, kind := range []speedKind{first, second} {
			if i == 1 {
				ui.Box().Style(s.Width(1), s.Height(41), s.Background(faint), s.NoShrink(true))
			}
			labelSize, numSize, unitSize, height, top := 14, 38, 15, 45, 0
			if i == 1 {
				numSize, top = 30, 7
			}
			color, indicator := ink, axis
			if kind == selected && mode.Get() == totalView {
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

			if value == "—" {
				color = axis
			}
			hint := kind.hint(cur, monitored)
			if ago > 0 {
				hint = "本分钟无计时样本。显示 " + minuteName(r.Minute, usage.RatePoints-1-ago) + " 的估算值。"
			}
			available := hasRates(r, kind)
			if available {
				hint += " 点击查看近 15 分钟趋势。"
			}
			b := ui.ButtonBase().Style(s.Align(s.Center), s.Justify(s.Start), s.Radius(8), s.Gap(4)).
				Label("查看" + kind.label()).Tooltip(hint).Disabled(!available)
			b.Style(s.MinWidth(0))
			if i == 0 {
				// Keep the second reading stable as the leading digits change.
				if kind == generation {
					b.Style(s.Width(146), s.When(narrow, s.Width(132)), s.NoShrink(true))
				} else {
					b.Style(s.Width(192), s.When(narrow, s.Width(175)), s.NoShrink(true))
				}
			}
			if available {
				b.OnClick(func() {
					tab.manualSpeed = true
					pref.Set(kind)
					mode.Set(totalView)
				})
			}
			b.Children(func() {
				ui.Column().Style(s.Gap(4), s.MinWidth(0)).Children(func() {
					ui.Row().Style(row, s.Gap(6)).Children(func() {
						dot(indicator, 6)
						word(kind.label(), labelSize, s.Medium, bodyText)
						if kind == consumption && cur.Timed > 0 && cur.Responses == 0 {
							word("待记录", 11, s.Medium, muted).Style(s.Background(field), s.Radius(4), s.Padding(1, 5))
						}
						if kind == generation && (cur.Responses > 0 || sample.Timed > 0) {
							status := "估算"
							if ago > 0 {
								status = "上次 " + minuteName(r.Minute, usage.RatePoints-1-ago)
							} else if cur.Timed == 0 {
								status = "未计时"
							}
							word(status, 11, s.Medium, muted).Style(s.Background(field), s.Radius(4), s.Padding(1, 5))
						}
					})
					ui.Row().Style(s.Align(s.Baseline), s.PaddingTop(top), s.Gap(6), s.Height(height)).Children(func() {
						n := word(value, numSize, s.Semibold, color).Style(s.LetterSpacing(-1.25), s.FontFeatures("tnum"))
						n.Style(s.When(narrow, s.FontSize(numSize-4)))
						word(kind.unit(), unitSize, s.Medium, muted)
					})
				})
			})
		}
	})
}

func minuteName(now time.Time, i int) string {
	return now.Add(time.Duration(i-usage.RatePoints+1) * time.Minute).Format("15:04")
}

func timingStatus(r usage.Rate, monitored bool) string {
	if r.Timed > 0 {
		return fmt.Sprintf("%d 条计时回复", r.Timed)
	}
	if idleMinute(r, monitored) {
		return "空闲 · 无消耗"
	}
	if r.Responses > 0 {
		return "有用量，缺少生成计时"
	}
	return "来源不可用"
}

func rateTip(p *ui.Painter, b ui.Rect, pt ui.Point, i int, rates *usage.Rates, monitored bool) {
	const w, h = 239, 88
	r := rates.Points[i]
	left := pt.X + 15
	if left+w > b.X+b.W {
		left = pt.X - w - 15
	}
	box := ui.Rect{X: max(b.X, left), Y: max(b.Y, min(pt.Y-h/2, b.Y+b.H-h)), W: w, H: h}
	p.Shadow(box, 11, 0, 4, 18, 0, black.Alpha(.15))
	p.Fill(box, paper, 11)
	p.Border(box, edge, 1, 11)
	when := minuteName(rates.Minute, i)
	if i == usage.RatePoints-1 {
		when += " · 累计中"
	}
	drawLabel(p, when, box.X+13, box.Y+17, 0, 12, s.Semibold, ink)
	drawLabel(p, timingStatus(r, monitored), box.X+w-13, box.Y+17, 1, 11, s.Regular, muted)
	for j, k := range []speedKind{generation, consumption} {
		yy := box.Y + 42 + float32(j)*23
		label := k.label()
		value := k.text(r, monitored)
		if k == generation && r.Timed > 0 {
			label += " · 估算"
		}
		if idleMinute(r, monitored) {
			value = "0"
		} else if k == consumption {
			value = number(r.Total())
			if r.Responses == 0 {
				value = "—"
			}
		}
		if value != "—" {
			value += " " + k.unit()
		}
		drawLabel(p, label, box.X+13, yy, 0, 12, s.Regular, muted)
		drawLabel(p, value, box.X+w-13, yy, 1, 12, s.Semibold, ink)
	}
}

func minuteLabels(now time.Time) []string {
	labels := make([]string, usage.RatePoints)
	for _, ago := range []int{5, 10, 14} {
		i := usage.RatePoints - 1 - ago
		labels[i] = minuteName(now, i)
	}
	labels[usage.RatePoints-1] = "本分钟"
	return labels
}

func minuteTrend(r *usage.Rates, m measure, monitored bool, back func()) {
	ui.Row().Style(row, s.Height(23), s.MarginBottom(4), s.NoShrink(true)).Children(func() {
		word(m.title()+" · 按分钟", 13, s.Medium, bodyText)
		action("返回速度", nil, quiet, back).Style(s.FontSize(11), s.Height(22), s.TextColor(accent))
		ui.Spacer()
		word("近 15 分钟 · 本分钟累计中", 12, s.Regular, muted)
	})
	values, known := make([]float64, usage.RatePoints), make([]bool, usage.RatePoints)
	for i, p := range r.Points {
		values[i] = float64(m.value(p.Counts))
		known[i] = idleMinute(p, monitored) || p.Responses > 0 && (m != readView || p.Missing&usage.NoRead == 0)
	}
	plot(m.title()+"趋势", values, known, minuteLabels(r.Minute), m.color(), true, false, func(p *ui.Painter, b ui.Rect, pt ui.Point, i int) {
		rate := r.Points[i]
		chartTip(p, b, pt.X, pt.Y, minuteName(r.Minute, i), rate.Counts, rate.Responses > 0)
	})
}

func speedTrend(r *usage.Rates, pref speedKind, report usage.Report, d *monitor.Snapshot, monitored bool) {
	kind := chartSpeed(r, pref)
	available := hasRates(r, kind)
	ui.Row().Style(row, s.Height(23), s.MarginBottom(4), s.NoShrink(true)).Children(func() {
		title, detail := kind.label()+" · "+kind.unit(), "按整分钟 · 本分钟累计中"
		if kind == generation && available {
			for _, p := range r.Points {
				if _, known := kind.value(p, monitored); !known {
					detail = "空心点未计时 · 连线仅示意"
					break
				}
			}
		}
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
	values, known, labels := make([]float64, n), make([]bool, n), minuteLabels(r.Minute)
	for i, p := range r.Points {
		values[i], known[i] = kind.value(p, monitored)
	}
	plot(kind.label()+"趋势", values, known, labels, flame, kind == consumption, kind == generation, func(p *ui.Painter, b ui.Rect, pt ui.Point, i int) {
		rateTip(p, b, pt, i, r, monitored)
	})
}
