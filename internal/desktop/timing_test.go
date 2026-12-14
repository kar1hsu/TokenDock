package desktop

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/monitor"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

func TestNativeTimingConsent(t *testing.T) {
	d := demo(time.Date(2026, 12, 14, 16, 40, 30, 0, time.Local))
	v := newView()
	v.apply(d)
	v.page.Set(sources)
	var cmds []monitor.Command
	v.send = func(cmd monitor.Command) bool { cmds = append(cmds, cmd); return true }
	uiTest := ui.NewTester(v.main, 884, 612)
	tap(t, uiTest, "开启 Antigravity 原生计时")
	snapshot(t, "native-consent", uiTest.Image())
	tap(t, uiTest, "取消")
	if len(cmds) != 0 {
		t.Fatal("granted without confirmation")
	}
	tap(t, uiTest, "开启 Antigravity 原生计时")
	tap(t, uiTest, "允许只读计时")
	if len(cmds) != 1 || cmds[0].Tool != usage.Gravity || cmds[0].Action != monitor.EnableNativeTiming {
		t.Fatal(cmds)
	}
	next := demo(d.Time)
	src := next.Sources[usage.Gravity]
	src.NativeTiming, src.TimedSteps, src.EligibleSteps = true, 117, 120
	next.Sources[usage.Gravity] = src
	v.apply(next)
	uiTest.Frame()
	if !uiTest.HasText("原生计时   117 / 120 条回复") {
		t.Fatal(uiTest.Texts())
	}
	snapshot(t, "native-enabled", uiTest.Image())
	tap(t, uiTest, "关闭 Antigravity 原生计时")
	if len(cmds) != 2 || cmds[1].Action != monitor.DisableNativeTiming || cmds[1].Tool != usage.Gravity {
		t.Fatal(cmds)
	}
	next = demo(d.Time)
	src = next.Sources[usage.Gravity]
	src.Folder = "/selected/brain"
	next.Sources[usage.Gravity] = src
	v.apply(next)
	uiTest.Frame()
	if uiTest.HasText("开启计时") || uiTest.HasText("关闭计时") || len(uiTest.Untracked()) > 0 {
		t.Fatal(uiTest.Texts(), uiTest.Untracked())
	}
}

func timedView(clock usage.ClockKind) *monitor.Snapshot {
	now := time.Date(2026, 12, 14, 16, 40, 30, 0, time.Local)
	snap := demo(now)
	tool, model := usage.Claude, "claude-sonnet-4-6"
	if clock == usage.StreamClock {
		tool, model = usage.Gravity, "gemini-3-pro"
	}
	sample := usage.Sample{Record: usage.Record{
		Tool: tool, Model: model, At: now.Add(-time.Second).UnixMilli(), Project: usage.Project{ID: "p", Name: "Orbit API"},
		Counts: usage.Counts{Input: 10000, Output: 240, Read: 1400}},
		Clock: clock, GenerationMS: 4000}
	if clock != usage.RequestClock {
		sample.FirstMS = 650
	}
	snap.Recent = []usage.Sample{sample}
	snap.Rows = []usage.Bucket{sample.Bucket(now)}
	var b usage.ActivityBuilder
	b.Add("session", usage.Boundary{Turn: "answer", Start: sample.At - 5000, End: sample.At}, sample)
	snap.Activity = b.Build()
	snap.Activity.Sessions[0].Home = sample.Project
	return snap
}

func TestResponseWaitLabelEverywhere(t *testing.T) {
	d := timedView(usage.RequestClock)
	v := newView()
	v.apply(d)
	main := ui.NewTester(v.main, 884, 612)
	tray := ui.NewTester(v.panel, popW, popH)
	menu, tip := scopedTrayText(d, usage.Focus{})
	top, bottom, width := menu.rows()
	if top != "响应 60 tok/s" || bottom == "" || width > 52 || !strings.Contains(tip, "含首字等待") || strings.Contains(tip, "≈") {
		t.Fatal(top, bottom, tip)
	}
	if !main.HasText("响应速度（含首字等待） · tok/s") || !main.HasText("含等待") || !main.HasText("响应 60") {
		t.Fatal(main.Texts())
	}
	snapshot(t, "response-trend", main.Image())
	tap(t, main, "用量总览")
	for _, tt := range []*ui.Tester{main, tray} {
		if !tt.HasText("含等待") || !tt.HasText("响应速度") || !tt.HasText("60") || tt.HasText("生成速度") {
			t.Fatal(tt.Texts())
		}
	}
	snapshot(t, "response-overview", main.Image())
	snapshot(t, "response-tray", tray.Image())
	tap(t, main, "逐问响应速度")
	if !main.HasText("响应速度 · tok/s（含等待）") {
		t.Fatal(main.Texts())
	}
	next := timedView(usage.ThinkingClock)
	v.apply(next)
	main.Frame()
	tray.Frame()
	menu, tip = scopedTrayText(next, usage.Focus{})
	if !main.HasText("生成速度 · tok/s") || !tray.HasText("生成速度") || !strings.Contains(tip, "首字等待 650 ms") || menu.includesWait || menu.generated != "60" {
		t.Fatal(main.Texts(), tray.Texts(), tip)
	}
	if len(main.Untracked())+len(tray.Untracked()) > 0 {
		t.Fatal(main.Untracked(), tray.Untracked())
	}
}

func TestNativeGenerationInScopeAndTray(t *testing.T) {
	d := timedView(usage.StreamClock)
	v := newView()
	v.apply(d)
	v.page.Set(overview)
	main := ui.NewTester(v.main, 1040, 712)
	tray := ui.NewTester(v.panel, popW, popH)
	x := d.Activity.Resolve(usage.Focus{})
	if !strings.Contains(selectionDetail(x, d.Activity), "首字等待 650 ms") || !strings.Contains(genHint(x.Metrics), "650 ms") {
		t.Fatal(x)
	}
	for _, tt := range []*ui.Tester{main, tray} {
		if !tt.HasText("生成速度") || !tt.HasText("59.8") || tt.HasText("响应速度") {
			t.Fatal(tt.Texts())
		}
	}
	snapshot(t, "native-overview", main.Image())
	snapshot(t, "native-tray", tray.Image())
	fallback := timedView(usage.RequestClock)
	old := d.Recent[0]
	old.At -= 60000
	rates := (usage.Filter{}).Rates([]usage.Sample{old, fallback.Recent[0]}, d.Time)
	sample, ago := latestGeneration(&rates)
	if sample.IncludesWait() || ago != 1 {
		t.Fatal("response throughput mixed with generation speed")
	}
}
