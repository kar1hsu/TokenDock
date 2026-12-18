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

type liveChart int

const (
	generation liveChart = iota
	cumulative
)

func (kind liveChart) label(sample usage.Rate) string {
	if kind == generation {
		return speedTitle(sample)
	}
	return "今日总量"
}

// Idle minutes sit on the baseline of the live chart only. They never
// become timing samples or dilute answer and session speeds.
func idleMinute(r usage.Rate, monitored bool) bool {
	return !r.HasSpeed() && r.Total() == 0 && !r.Partial && (monitored || r.Responses > 0)
}

func generationPoint(r usage.Rate, monitored bool) (float64, bool) {
	if idleMinute(r, monitored) {
		return 0, true
	}
	return r.Generation()
}

func generationText(r usage.Rate) string {
	v, ok := r.Speed()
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

func speedTitle(r usage.Rate) string {
	if r.IncludesWait() {
		return "响应速度"
	}
	return "生成速度"
}

func speedCell(r usage.Rate) string {
	value := generationText(r)
	if r.IncludesWait() {
		return "响应 " + value
	}
	return estimate(value)
}

func firstTokenText(r usage.Rate) string {
	ms, ok := r.FirstTokenMS()
	if !ok {
		return ""
	}
	label := "首字等待 "
	if r.FirstSamples > 1 {
		label = "平均" + label
	}
	if ms < 1000 {
		return fmt.Sprintf("%s%.0f ms", label, ms)
	}
	return fmt.Sprintf("%s%.2f 秒", label, ms/1000)
}

func clockHint(r usage.Rate) string {
	var hint string
	if r.Timed > 0 {
		hint = fmt.Sprintf("按 %d 条回复的生成时长加权估算，不计首字等待。", r.Timed)
		if n := r.RequestSamples(); n > 0 {
			hint += fmt.Sprintf("\n另有 %d 条仅能估算含等待的响应速度，未混入生成速度。", n)
		}
	} else if r.IncludesWait() {
		hint = fmt.Sprintf("响应速度按 %d 条回复的输出量与请求总耗时估算，含首字等待。", r.RequestSamples())
	} else {
		hint = "缺少回复生成时长，无法计算生成速度。"
	}
	if first := firstTokenText(r); first != "" {
		hint += fmt.Sprintf("\n%s（%d 个样本）", first, r.FirstSamples)
	}
	return hint
}

// Preserve an upper-bound reading without combining two qualifiers.
func estimate(value string) string {
	if value == "—" || strings.HasPrefix(value, "<") {
		return value
	}
	return "≈" + value
}

func generationHint(r usage.Rate) string {
	if !r.HasSpeed() {
		return "本分钟没有可计时的回复。缺少生成时长的记录只计入用量。"
	}
	return clockHint(r)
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

func hasGeneration(r *usage.Rates) bool {
	for _, p := range r.Points {
		if p.HasSpeed() {
			return true
		}
	}
	return false
}

// The trend can show the last measured minute, with its actual time.
func latestGeneration(r *usage.Rates) (usage.Rate, int) {
	fallback := -1
	for i := len(r.Points) - 1; i >= 0; i-- {
		if r.Points[i].Timed > 0 {
			return r.Points[i], len(r.Points) - 1 - i
		}
		if fallback < 0 && r.Points[i].IncludesWait() {
			fallback = i
		}
	}
	if fallback >= 0 {
		return r.Points[fallback], len(r.Points) - 1 - fallback
	}
	return r.Current(), 0
}

func (r *statsReport) available(kind liveChart) bool {
	if kind == generation {
		return r.rates != nil && hasGeneration(r.rates)
	}
	return len(r.totals.ByTool) > 0
}

func (r *statsReport) selected(pref liveChart) liveChart {
	if pref == cumulative && r.available(cumulative) {
		return cumulative
	}
	if r.available(generation) {
		return generation
	}
	return cumulative
}

// MyGo prefers the space above an anchor, including the native title bar.
// Reserve that space in the transparent layer so the bubble opens below
// the reading. Keep the built-in hover delay, keyboard focus and dismissal.
func readingTip(anchor ui.Element, title, detail string) {
	detail = strings.TrimSpace(detail)
	ui.TooltipBase(anchor, strings.TrimSpace(title+"\n"+detail), func(tip ui.Element) {
		tip.Style(s.MinHeight(anchor.Bounds().Y), s.MaxWidth(360), s.PaddingX(10))
		ui.Column().Style(popStyle, s.Padding(10, 13), s.Gap(5), s.Radius(10)).Children(func() {
			if title != "" {
				ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(ink))
			}
			if detail != "" {
				ui.Text(detail).Style(s.FontSize(12), s.LineHeight(1.4), s.TextColor(bodyText))
			}
		})
	})
}

// Keep an explicitly chosen total visible when new timing samples arrive.
func speedHeader(state *statsReport, tab *reportTab) {
	pref, mode := tab.pref, tab.liveMode
	r := state.rates
	sample, ago := latestGeneration(r)
	selected := state.selected(pref.Get())
	size := ui.Current().Size()
	narrow := func() bool { return size.Get().Width < 975 }
	style := s.Of(row, grow, s.Gap(29), s.When(narrow, s.Gap(17)))

	ui.Row().Style(style).Children(func() {
		for i, kind := range []liveChart{generation, cumulative} {
			if i == 1 {
				ui.Box().Style(s.Width(1), s.Height(41), s.Background(faint), s.NoShrink(true))
			}
			labelSize, numSize, unitSize, height, top := 14, 38, 15, 45, 0
			if i == 1 {
				numSize, top = 30, 7
			}
			color, indicator := ink, axis
			if kind == selected && (mode.Get() == totalView || !state.available(cumulative)) {
				indicator = flame
			} else {
				color = bodyText
			}
			available := state.available(kind)
			value, unit, title, hint, status := "—", "tok", "", "", ""
			if kind == generation {
				unit = "tok/s"
				value = generationText(sample)
				estimated := estimate(value)
				hint = generationHint(sample)
				when := minuteName(r.Minute, usage.RatePoints-1-ago)
				if ago > 0 {
					when = "上次 " + when
					status = when
					value = estimated
				} else if sample.IncludesWait() {
					status = "含等待"
				} else if sample.Timed > 0 {
					status = "估算"
				} else if state.available(cumulative) {
					status = "未计时"
				}
				if available {
					title = when + " · " + estimated + " tok/s"
					hint += "\n点击查看近 15 分钟的" + speedTitle(sample) + "。"
				}
			} else if available {
				c := state.totals
				value = breakdown(c.Total(), c.Partial, short)
				if len(value) > 6 {
					value = breakdown(c.Total(), c.Partial, glance)
				}
				title = "今日总量 · " + breakdown(c.Total(), c.Partial, number) + " tok"
				hint = "包含缓存读取和推理用量。点击查看今日累计用量。" + systemHint(c.System)
			} else {
				status = "待记录"
				hint = "今日尚未收到用量记录。"
			}
			if value == "—" {
				color = axis
			}
			b := ui.ButtonBase().Style(s.Align(s.Center), s.Justify(s.Start), s.Radius(8), s.Gap(4)).
				Label("查看" + kind.label(sample)).Disabled(!available)
			readingTip(b, title, hint)
			b.Style(s.MinWidth(0), s.Disabled(s.Opacity(1)))
			if kind == generation {
				// Reserve the full "≈999.9 tok/s" even when the value is short.
				b.Style(s.Width(184), s.When(narrow, s.Width(168)), s.NoShrink(true))
			}
			if available {
				b.OnClick(func() {
					pref.Set(kind)
					mode.Set(totalView)
				})
			}
			b.Children(func() {
				ui.Column().Style(s.Gap(4), s.MinWidth(0)).Children(func() {
					ui.Row().Style(row, s.Gap(6)).Children(func() {
						dot(indicator, 6)
						word(kind.label(sample), labelSize, s.Medium, bodyText)
						if status != "" {
							word(status, 11, s.Medium, muted).Style(s.Background(field), s.Radius(4), s.Padding(1, 5))
						}
					})
					ui.Row().Style(s.Align(s.Baseline), s.PaddingTop(top), s.Gap(6), s.Height(height)).Children(func() {
						n := word(value, numSize, s.Semibold, color).Style(s.LetterSpacing(-1.25), s.FontFeatures("tnum"))
						n.Style(s.When(narrow, s.FontSize(numSize-4)))
						word(unit, unitSize, s.Medium, muted).Style(s.NoShrink(true))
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
	if r.IncludesWait() {
		return fmt.Sprintf("%d 条含等待", r.RequestSamples())
	}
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
	const w, h = 239, 63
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
		when += " · 更新中"
	}
	drawLabel(p, when, box.X+13, box.Y+17, 0, 12, s.Semibold, ink)
	drawLabel(p, timingStatus(r, monitored), box.X+w-13, box.Y+17, 1, 11, s.Regular, muted)
	label, value := speedTitle(r), generationText(r)
	if r.HasSpeed() {
		label += " · 估算"
	}
	if idleMinute(r, monitored) {
		value = "0"
	}
	if value != "—" {
		value += " tok/s"
	}
	drawLabel(p, label, box.X+13, box.Y+42, 0, 12, s.Regular, muted)
	drawLabel(p, value, box.X+w-13, box.Y+42, 1, 12, s.Semibold, ink)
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

// Minute intervals are only for generation speed. Quantities come from
// today's report, including earlier hours outside the speed window.
func liveTrend(state *statsReport, pref liveChart, m measure, back func()) {
	r := state.rates
	monitored := tracking(state.snapshot, state.filter.Tool)
	chosen := state.selected(pref)
	speed := chosen == generation && (m == totalView || !state.available(cumulative))
	// Never connect a response-throughput sample to a decode-speed sample.
	// Only use the fallback series when the whole visible window lacks clocks.
	sample, _ := latestGeneration(r)
	point := func(p usage.Rate) (float64, bool) {
		if sample.IncludesWait() && p.IncludesWait() {
			return p.Speed()
		}
		return generationPoint(p, monitored)
	}
	ui.Row().Style(row, s.Height(23), s.MarginBottom(4), s.NoShrink(true)).Children(func() {
		if !speed {
			title := "今日累计用量"
			if m != totalView {
				title = m.title() + " · 今日累计"
			}
			word(title, 13, s.Medium, bodyText)
			if m != totalView {
				label := "返回总量"
				if chosen == generation {
					label = "返回速度"
				}
				action(label, nil, quiet, back).Style(s.FontSize(11), s.Height(22), s.TextColor(accent))
			}
			ui.Spacer()
			caption := "按小时累计"
			if !state.available(generation) && m == totalView {
				caption = "近 15 分钟无生成计时"
			}
			word(caption, 12, s.Regular, muted)
			return
		}
		detail := "近 15 分钟 · 每点 1 分钟"
		for _, pt := range r.Points {
			if _, known := point(pt); !known {
				detail = "空心点未计时 · 连线仅示意"
				break
			}
		}
		title := speedTitle(sample)
		if sample.IncludesWait() {
			title += "（含首字等待）"
		}
		word(title+" · tok/s", 13, s.Medium, bodyText)
		ui.Spacer()
		word(detail, 12, s.Regular, muted)
	})
	if !speed {
		cumulativeTrend(state.totals, state.snapshot.Now(), m)
		return
	}
	values, known := make([]float64, usage.RatePoints), make([]bool, usage.RatePoints)
	for i, p := range r.Points {
		values[i], known[i] = point(p)
	}
	plot(speedTitle(sample)+"趋势", values, known, minuteLabels(r.Minute), flame, generationLine, axisValue, func(p *ui.Painter, b ui.Rect, pt ui.Point, i int) {
		rateTip(p, b, pt, i, r, monitored)
	})
}
