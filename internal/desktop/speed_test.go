package desktop

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/monitor"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

func TestSwitchLiveChartsAndFilter(t *testing.T) {
	stamp := time.Date(2026, 12, 12, 17, 21, 0, 0, time.Local)
	v := newView()
	v.apply(demo(stamp))
	tt := ui.NewTester(v.main, 1040, 712)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(labels ...string) {
		t.Helper()
		for _, label := range labels {
			if !tt.HasText(label) {
				t.Fatalf("expected %s in %v", label, tt.Texts())
			}
		}
	}
	expect("生成速度", "估算", "86", "tok/s", "消耗速度", "tok/min", "生成速度 · tok/s")
	click("模型分析")
	expect("生成 tok/s", "消耗 tok/min", "≈86")
	click("筛选 gpt-5.3-codex")
	expect("生成速度 · tok/s")
	click("重置")
	click("项目统计")
	expect("生成 tok/s", "消耗 tok/min", "≈86")
	click("筛选 Orbit API")
	expect("生成速度 · tok/s")
	click("重置")
	click("查看消耗速度")
	expect("消耗速度 · tok/min")
	click("查看生成速度")
	expect("生成速度 · tok/s")
	if err := tt.Hover("生成速度趋势"); err != nil {
		t.Fatal(err)
	}
	snapshot(t, "inspector", tt.Image())
	click("筛选")
	expect("工具", "模型", "项目", "完成筛选")
	snapshot(t, "filters", tt.Image())
	click("筛选工具")
	click("Claude Code")
	click("完成筛选")
	expect("消耗速度 · tok/min")
	if tt.HasText("估算") || v.tool.Peek() != "Claude Code" {
		t.Fatal(tt.Texts())
	}
	click("重置")
	expect("生成速度 · tok/s")
	click("查看输入 Token趋势")
	expect("输入 Token", "返回总量")
	click("返回总量")
	expect("Token 总量")
	click("实时")
	expect("生成速度 · tok/s")
	click("近 7 天")
	if err := tt.Hover("Token 总量趋势"); err != nil {
		t.Fatal(err)
	}
	snapshot(t, "history-inspector", tt.Image())
	click("更多选项")
	expect("退出 TokenDock")
	click("数据来源")
	if v.page.Peek() != sources {
		t.Fatal("menu did not navigate")
	}
}

func TestUntimedAndIdleLayouts(t *testing.T) {
	now := time.Date(2026, 12, 12, 17, 21, 0, 0, time.Local)
	// A heavily cached day, an untimed tool, and an unavailable source.
	d := demo(now)
	var rows []usage.Bucket
	for _, b := range d.Rows {
		if b.Tool == usage.Claude {
			continue
		}
		b.Input *= 295
		b.Read = b.Input * 96 / 100
		b.Output *= 10
		rows = append(rows, b)
	}
	d.Rows = rows
	src := d.Sources[usage.Claude]
	src.LastEvent = 0
	src.Missing = true
	d.Sources[usage.Claude] = src
	var recent []usage.Sample
	for _, a := range d.Recent {
		if a.Tool == usage.Claude || a.MessageTokens > 0 {
			continue
		}
		a.GenerationMS = 0
		a.Input *= 295
		a.Read = a.Input * 96 / 100
		a.Output *= 10
		recent = append(recent, a)
	}
	d.Recent = recent
	title, tip := trayText(d)
	if title.generated != "" || title.consumed == "" || !strings.Contains(tip, " tok/min") || strings.ContainsAny(title.consumed, "*≈") || !strings.Contains(tip, "部分数据") || strings.Contains(tip, "tok/s") {
		t.Fatal(title, tip)
	}
	v := newView()
	v.apply(d)
	main := ui.NewTester(v.main, 880, 610)
	main.SetTitleBar(ui.TitleBar{Height: 56, Right: 138, Bottom: 56})
	main.Frame()
	if title, ok := main.Find("更多选项"); !ok || title.X+title.W > 880-138 {
		t.Fatal("Windows controls overlap", title)
	}
	if !main.HasText("消耗速度 · tok/min") || main.HasText("估算") || !main.HasText("tok/s") {
		t.Fatal(main.Texts())
	}
	a, _ := main.Find("查看消耗速度")
	b, _ := main.Find("查看生成速度")
	if a.X >= b.X {
		t.Fatal("fallback must be primary")
	}
	snapshot(t, "windows-small", main.Image())
	panel := ui.NewTesterWith(v.panel, popW, popH, ui.TesterOptions{Dark: true})
	snapshot(t, "tray-untimed", panel.Image())
	full := ui.NewTesterWith(v.main, 1072, 750, ui.TesterOptions{Dark: true})
	full.SetTitleBar(ui.TitleBar{Height: 56, Left: 70, Bottom: 34, ControlsLeft: 18})
	full.Frame()
	if name, ok := full.Find("TokenDock"); !ok || name.X < 70 {
		t.Fatal("macOS controls overlap", name)
	}
	snapshot(t, "untimed", full.Image())
	// Exercise a long project filter at the smallest window size.
	v.project.Set("Nova Studio")
	main.Frame()
	snapshot(t, "filtered", main.Image())
	v.reset()
	idle := *d
	idle.RateTime = now.Add(usage.RateHistory)
	v.apply(&idle)
	main.Frame()
	if !main.HasText("近 15 分钟暂无记录") {
		t.Fatal(main.Texts())
	}
	if got, _ := trayText(&idle); got != (menuSpeed{}) {
		t.Fatalf("stale tray rate: %q", got)
	}
	snapshot(t, "idle", main.Image())
	panel.Frame()
	snapshot(t, "tray-idle", panel.Image())
}

func TestTrayTitleBoundaries(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 987: "987", 1200: "1.2K", 999200: "999K", 999500: "1M", 378711230: "379M", 1000000000: "1B"} {
		if got := glance(n); got != want {
			t.Fatalf("glance(%d)=%q", n, got)
		}
	}
	if s, _ := trayText(nil); s != (menuSpeed{}) {
		t.Fatal(s)
	}
	d := demo(time.Now())
	// Only the newest minute is eligible for the persistent title.
	d.RateTime = d.Time.Add(54 * time.Second)
	if s, _ := trayText(d); s != (menuSpeed{}) {
		t.Fatal(s)
	}
	d.Sources = map[usage.Tool]monitor.Source{}
	if s, _ := trayText(d); s != (menuSpeed{}) {
		t.Fatal("no grant", s)
	}
}

func TestMenuBarPreference(t *testing.T) {
	path := filepath.Join(t.TempDir(), "menubar")
	if readIconOnly(path) {
		t.Fatal("hidden by default")
	}
	for _, want := range []bool{true, false, true} {
		if err := saveIconOnly(path, want); err != nil {
			t.Fatal(err)
		}
		if got := readIconOnly(path); got != want {
			t.Fatal("preference did not persist")
		}
	}
}
