package desktop

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/monitor"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

var scopeNames = [...]string{"单次问答", "当前会话", "全局"}
var scopeValues = [...]string{"answer", "session", "global"}

func readScope(path string) usage.Scope {
	value, err := os.ReadFile(path)
	if err == nil {
		for i, known := range scopeValues {
			if string(value) == known {
				return usage.Scope(i)
			}
		}
	}
	return usage.Latest
}

func (d *desktop) initScope() {
	path := ""
	if d.prefFile != "" {
		path = filepath.Join(filepath.Dir(d.prefFile), "scope")
		d.v.focus.Set(usage.Focus{Scope: readScope(path)})
	}
	// Only the chosen scope persists. No session or turn key leaves the
	// in-memory selection, and launching again follows the latest answer.
	d.v.onFocus = func(before, after usage.Scope) {
		if before != after && path != "" {
			if err := savePreference(path, scopeValues[after]); err != nil {
				d.v.errorText.Set("无法保存统计范围")
			}
		}
		d.updateTray(d.v.live.Peek())
	}
}

type scopeView struct {
	v         *view
	tray      bool
	book      *ui.Memo[*usage.Activity]
	focus     *ui.Memo[usage.Focus]
	selection *ui.Memo[usage.Selection]
}

func (v *view) scopes(tray bool) *scopeView {
	c := &scopeView{v: v, tray: tray}
	c.book = ui.NewMemo(func() *usage.Activity {
		var d *monitor.Snapshot
		if tray {
			d = v.live.Get()
		} else {
			d = v.current()
		}
		if d == nil {
			return nil
		}
		return d.Activity
	})
	c.focus = ui.NewMemo(func() usage.Focus {
		if !tray && v.preview.Get() != nil {
			return v.sampleFocus.Get()
		}
		return v.focus.Get()
	})
	c.selection = ui.NewMemo(func() usage.Selection { return c.book.Get().Resolve(c.focus.Get()) })
	return c
}

func (c *scopeView) choose(next usage.Focus) {
	v := c.v
	if next.Session != "" && next.Turn != "" {
		c.browsing().answerView(next.Session).turn = next.Turn
	}
	if !c.tray && v.preview.Peek() != nil {
		v.sampleFocus.Set(next)
		return
	}
	before := v.focus.Peek()
	if before == next {
		return
	}
	v.focus.Set(next)
	if v.onFocus != nil {
		v.onFocus(before.Scope, next.Scope)
	}
}

func (c *scopeView) switchTo(scope usage.Scope) {
	f := c.focus.Peek()
	if f.Scope == scope {
		return
	}
	// A deliberate switch to this conversation pins it. Switching
	// scopes preserves any explicit question until "回到最新".
	if scope == usage.Conversation && f.Session == "" {
		sel := c.selection.Peek()
		if sel.Session == nil {
			sel = c.book.Peek().Resolve(usage.Focus{})
		}
		if sel.Session != nil {
			f.Session = sel.Session.ID
		}
	}
	f.Scope = scope
	c.choose(f)
}

func (c *scopeView) selector() {
	style := s.Of(row, s.Padding(3), s.Radius(10), s.Background(field), s.Gap(2), s.NoShrink(true))
	if c.tray {
		style = s.Of(style, s.Width(s.Fill))
	}
	ui.Row().Style(style).Children(func() {
		for i, label := range scopeNames {
			scope := usage.Scope(i)
			on := func() bool { return c.focus.Get().Scope == scope }
			button := ui.ButtonBase().Label(label).Style(s.Radius(7), s.Height(27), s.PaddingX(12), s.TextColor(muted),
				s.Hover(s.TextColor(ink)), s.When(on, s.Background(paper), s.TextColor(ink), lift)).
				OnClick(func() { c.switchTo(scope) })
			if c.tray {
				button.Style(equal)
			}
			button.Children(func() { ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(s.Medium)) })
		}
	})
}

func sessionTitle(s *usage.Session) string {
	if s.Home.Name != "" {
		return s.Home.Name
	}
	return "未归属项目"
}

func localStamp(at int64) string {
	if at <= 0 {
		return "—"
	}
	return time.UnixMilli(at).Local().Format("01/02 15:04")
}

func durationText(ms int64) string {
	if ms <= 0 {
		return "—"
	}
	if ms < 60_000 {
		return fmt.Sprintf("%.1f 秒", float64(ms)/1000)
	}
	seconds := ms / 1000
	if seconds >= 3600 {
		return fmt.Sprintf("%d 小时 %d 分", seconds/3600, seconds/60%60)
	}
	return fmt.Sprintf("%d 分 %d 秒", seconds/60, seconds%60)
}

func consumedSpeed(m usage.Metrics) string {
	v, ok := m.Consumption()
	if !ok {
		return "—"
	}
	if v < 1 {
		return "<1"
	}
	return glance(int64(math.Round(v)))
}

func usageHint(m usage.Metrics) string {
	if m.Measured == 0 && m.Partial {
		return "仅有部分用量，暂不计算每分钟消耗。"
	}
	if m.Measured == 0 {
		return "缺少完整问答耗时，无法计算每分钟消耗。"
	}
	return fmt.Sprintf("%d 次有计时的问答，共 %s tokens，合计耗时 %s。包含工具执行，不计问答之间的空闲。", m.Measured, number(m.MeasuredTokens), durationText(m.DurationMS))
}

func backgroundHint(m usage.Metrics) string {
	if m.BackgroundTokens == 0 {
		return ""
	}
	return "\n其中后台任务 " + number(m.BackgroundTokens) + " tokens，已计入总量。后台耗时不参与测速。"
}

func genHint(m usage.Metrics) string {
	if m.Timed == 0 {
		return "缺少回复生成时长，无法计算生成速度。工具执行时间不计入生成速度。"
	}
	return fmt.Sprintf("按 %d 条可计时回复的生成时长加权估算。", m.Timed) + backgroundHint(m)
}

func focusTitle(x usage.Selection) string {
	if x.Scope == usage.Global {
		return "全部会话"
	}
	if x.Session == nil {
		return "等待回答"
	}
	if x.Scope == usage.Conversation {
		return fmt.Sprintf("%s · %d 次问答", sessionTitle(x.Session), x.Session.Questions)
	}
	if x.Answer == nil {
		return "缺少问答标识"
	}
	return fmt.Sprintf("%s · 第 %d 问", sessionTitle(x.Session), x.Number)
}

// Example activity uses the same fictional token counts as the trend page.
func exampleActivity(d *monitor.Snapshot) *usage.Activity {
	var b usage.ActivityBuilder
	old := len(d.Rows)
	for _, v := range d.Recent {
		if v.MessageTokens == 0 {
			old--
		}
	}
	for i, r := range d.Rows[:old] {
		day, _ := time.ParseInLocation(time.DateOnly, r.Day, d.Time.Location())
		at := day.Add(time.Duration(r.Hour) * time.Hour).Add(time.Duration(i%40) * time.Second)
		if at.After(d.Time.Add(-time.Minute)) {
			at = d.Time.Add(-2 * time.Minute)
		}
		ms := int64(15000 + i%12*1050)
		sample := usage.Sample{Record: usage.Record{Tool: r.Tool, Project: r.Project, Model: r.Model, Counts: r.Counts, At: at.UnixMilli()}}
		clock := usage.Boundary{Turn: fmt.Sprintf("history-%d", i), Start: at.UnixMilli() - ms}
		if r.Tool != usage.Gravity {
			clock.Duration = ms
			clock.End = at.UnixMilli()
		}
		if r.Tool == usage.Codex {
			sample.GenerationMS = (r.Output - 1) * 1000 / int64(46+i%50)
		}
		b.Add(r.Project.ID, clock, sample)
	}
	for _, r := range d.Recent {
		ms := int64(13000 + r.At%7000)
		clock := usage.Boundary{Turn: fmt.Sprint(r.At), Start: r.At - ms}
		if r.Tool != usage.Gravity {
			clock.Duration = ms
			clock.End = r.At
		}
		if r.Tool == usage.Codex && r.MessageTokens == 0 {
			// Split out a review already included in the demo's recorded
			// spend, keeping the trend and activity totals identical.
			review := r
			review.Counts = usage.Counts{Input: r.Input / 10, Output: r.Output / 10}
			r.Input -= review.Input
			r.Output -= review.Output
			b.Add("review-"+r.Project.ID, usage.Boundary{Turn: "review-" + clock.Turn, RootSession: r.Project.ID, RootTurn: clock.Turn}, review)
		}
		b.Add(r.Project.ID, clock, r)
	}
	return b.Build()
}
