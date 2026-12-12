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
	stamp := time.Date(2026, 12, 12, 17, 21, 45, 0, time.Local)
	v := newView()
	v.apply(demo(stamp))
	v.navigate(trends)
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
	expect("生成速度", "估算", "86", "tok/s", "分钟用量", "tok", "生成速度 · tok/s")
	click("模型分析")
	expect("生成 tok/s", "本分钟用量", "≈86")
	click("展开 gpt-5.3-codex")
	expect("生成速度 · tok/s")
	click("收起 gpt-5.3-codex")
	click("项目统计")
	expect("生成 tok/s", "本分钟用量", "≈86")
	click("展开 Orbit API")
	expect("生成速度 · tok/s")
	click("收起 Orbit API")
	click("用量趋势")
	click("查看分钟用量")
	expect("分钟用量 · tok")
	click("查看生成速度")
	expect("生成速度 · tok/s")
	if err := tt.Hover("生成速度趋势"); err != nil {
		t.Fatal(err)
	}
	snapshot(t, "inspector", tt.Image())
	click("筛选")
	expect("工具", "模型", "项目", "应用筛选")
	snapshot(t, "filters", tt.Image())
	click("筛选工具")
	click("Claude Code")
	click("应用筛选")
	expect("分钟用量 · tok")
	if tt.HasText("估算") || v.tabs[trends].filter.Peek().Tool != usage.Claude {
		t.Fatal(tt.Texts())
	}
	click("重置")
	expect("生成速度 · tok/s")
	click("查看输入 Token趋势")
	expect("输入 Token · 按分钟", "返回速度")
	click("返回速度")
	expect("生成速度 · tok/s")
	click("今日")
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
	now := time.Date(2026, 12, 12, 17, 21, 45, 0, time.Local)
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
	var builder usage.ActivityBuilder
	for _, sample := range recent {
		builder.Add("session", usage.Boundary{Turn: "q"}, sample)
	}
	d.Activity = builder.Build()
	title, tip := scopedTrayText(d, usage.Focus{})
	if title.generated != "" || title.consumed == "" || !title.tokens || strings.Contains(tip, "tok/min") || !strings.Contains(tip, "部分数据") || strings.Contains(tip, "tok/s") {
		t.Fatal(title, tip)
	}
	v := newView()
	v.apply(d)
	v.navigate(trends)
	main := ui.NewTester(v.main, 880, 610)
	main.SetTitleBar(ui.TitleBar{Height: 56, Right: 138, Bottom: 56})
	main.Frame()
	if title, ok := main.Find("更多选项"); !ok || title.X+title.W > 880-138 {
		t.Fatal("Windows controls overlap", title)
	}
	if !main.HasText("分钟用量 · tok") || main.HasText("估算") || !main.HasText("tok/s") {
		t.Fatal(main.Texts())
	}
	a, _ := main.Find("查看分钟用量")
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
	v.tabs[trends].setFilter(usage.Filter{Project: "Nova Studio"})
	main.Frame()
	snapshot(t, "filtered", main.Image())
	v.tabs[trends].clearFilter()
	idle := *d
	idle.RateTime = now.Add(usage.RateHistory)
	v.apply(&idle)
	main.Frame()
	if !main.HasText("近 15 分钟暂无记录") {
		t.Fatal(main.Texts())
	}
	if got, _ := scopedTrayText(&idle, usage.Focus{}); got != title {
		t.Fatalf("answer disappeared without a new one: %v", got)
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
	if s, _ := scopedTrayText(nil, usage.Focus{}); s != (menuSpeed{}) {
		t.Fatal(s)
	}
	d := demo(time.Now())
	// Answer scope never expires because a trend minute changed.
	d.RateTime = d.Time.Add(54 * time.Second)
	if s, _ := scopedTrayText(d, usage.Focus{}); s.generated != "≈86" || s.consumed == "" {
		t.Fatal(s)
	}
	d.Sources = map[usage.Tool]monitor.Source{}
	if s, _ := scopedTrayText(d, usage.Focus{}); s != (menuSpeed{}) {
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
func TestTrendKeepsMetricAndExplainsGaps(t *testing.T) {
	stamp := time.Date(2026, 12, 12, 17, 21, 5, 0, time.Local)
	d := demo(stamp)
	d.Recent = []usage.Sample{{Record: usage.Record{At: stamp.Add(-5 * time.Minute).UnixMilli(), Tool: usage.Codex, Counts: usage.Counts{Input: 1021, Output: 120}}}}
	v := newView()
	v.apply(d)
	v.navigate(trends)
	main := ui.NewTester(v.main, 1040, 712)
	if !main.HasText("分钟用量 · tok") {
		t.Fatal(main.Texts())
	}
	next := *d
	next.RateTime = stamp.Add(30 * time.Second)
	next.Recent = append(next.Recent, usage.Sample{Record: usage.Record{At: next.RateTime.UnixMilli(), Tool: usage.Codex}, MessageTokens: 324, GenerationMS: 4000})
	v.apply(&next)
	main.Frame()
	if !main.HasText("分钟用量 · tok") {
		t.Fatal("new sample replaced the selected chart")
	}
	tap(t, main, "查看生成速度")
	if !main.HasText("空心点未计时 · 连线仅示意") {
		t.Fatal("missing gap legend")
	}
	r := usage.Filter{}.Rates(next.Recent, next.RateTime)
	if timingStatus(r.Points[9], true) != "有用量，缺少生成计时" || timingStatus(r.Points[10], true) != "空闲 · 无消耗" || timingStatus(r.Current(), true) != "1 条计时回复" {
		t.Fatal("cannot distinguish gaps")
	}
	if minuteName(r.Minute, 9) != "17:16" {
		t.Fatal("wrong hover minute")
	}
	for i, rate := range []int64{54, 68, 0, 63, 31, 49, 32, 38, 56, 0, 54, 43, 0, 0, 81} {
		if rate == 0 || i == 14 {
			continue
		}
		next.Recent = append(next.Recent, usage.Sample{Record: usage.Record{At: stamp.Add(time.Duration(i-14) * time.Minute).UnixMilli(), Tool: usage.Codex}, MessageTokens: rate * 3, GenerationMS: 3000})
	}
	gaps := next
	v.apply(&gaps)
	main.Frame()
	box, _ := main.Find("生成速度趋势")
	main.MoveTo(ui.Point{X: box.X + 46 + (box.W-66)*9/14, Y: box.Y + box.H*.55})
	snapshot(t, "gaps", main.Image())
}

func TestIdleGenerationLineReachesCurrentMinute(t *testing.T) {
	now := time.Date(2026, 12, 12, 19, 10, 15, 0, time.Local)
	d := demo(now)
	d.Recent = nil
	for i, speed := range []int64{46, 0, 66, 62, 40, 70, 60} {
		if speed == 0 {
			continue
		}
		d.Recent = append(d.Recent, usage.Sample{
			Record:       usage.Record{Tool: usage.Codex, At: usage.TrendStart(now).Add(time.Duration(i) * time.Minute).UnixMilli(), Counts: usage.Counts{Input: 80, Output: speed + 1}},
			GenerationMS: 1000,
		})
	}
	v := newView()
	v.apply(d)
	v.navigate(trends)
	main := ui.NewTester(v.main, 1040, 712)
	box, ok := main.Find("生成速度趋势")
	if !ok || !main.HasText("上次 19:02") || main.HasText("空心点未计时 · 连线仅示意") {
		t.Fatal(main.Texts())
	}
	img := main.Image()
	snapshot(t, "idle-line", img)
	// Check the middle of each idle segment, not just the end marker.
	for i := 7; i < usage.RatePoints-1; i++ {
		x := int(box.X + 46 + (box.W-66)*(float32(i)+.5)/(usage.RatePoints-1))
		y := int(box.Y + box.H - 28)
		red, green, _, _ := img.At(x, y).RGBA()
		if red <= green+0x3000 {
			t.Fatalf("baseline missing between minutes %d and %d", i, i+1)
		}
	}
	main.SetScale(2)
	snapshot(t, "idle-line@2x", main.Image())
	main.SetScale(1)
	main.MoveTo(ui.Point{X: box.X + box.W - 20, Y: box.Y + box.H - 28})
	snapshot(t, "idle-tip", main.Image())
}

func TestGenerationBaselineIsDisplayOnly(t *testing.T) {
	for _, tc := range []struct {
		name                string
		rate                usage.Rate
		monitored, baseline bool
	}{
		{"idle", usage.Rate{}, true, true},
		{"explicit zero", usage.Rate{Responses: 1}, true, true},
		{"untimed", usage.Rate{Responses: 1, Counts: usage.Counts{Input: 3}}, true, false},
		{"partial", usage.Rate{Responses: 1, Partial: true}, true, false},
		{"source offline", usage.Rate{}, false, false},
	} {
		v, ok := generation.value(tc.rate, tc.monitored)
		if v != 0 || ok != tc.baseline {
			t.Fatalf("%s: got %v, %v", tc.name, v, ok)
		}
		if _, measured := tc.rate.Generation(); measured || generation.text(tc.rate, tc.monitored) != "—" {
			t.Fatal("chart baseline used as a speed sample", tc.name)
		}
	}
}

func TestGenerationTrendBridgesUntimedMinutes(t *testing.T) {
	now := time.Date(2026, 12, 12, 19, 46, 15, 0, time.Local)
	d := demo(now)
	d.Recent = nil
	// Negative values stand for usage with no clock. Zero means idle.
	for i, speed := range []int64{-1, 42, 69, 51, 49, 70, 0, 0, 0, 68, 41, 60, -1, 41, 0} {
		if speed == 0 {
			continue
		}
		record := usage.Sample{Record: usage.Record{Tool: usage.Codex, At: usage.TrendStart(now).Add(time.Duration(i) * time.Minute).UnixMilli(), Counts: usage.Counts{Input: 100, Output: 1}}}
		if speed > 0 {
			record.Output += speed
			record.GenerationMS = 1000
		}
		d.Recent = append(d.Recent, record)
	}
	v := newView()
	v.apply(d)
	v.navigate(trends)
	screen := ui.NewTester(v.main, 1040, 712)
	box, ok := screen.Find("生成速度趋势")
	if !ok || !screen.HasText("上次 19:45") {
		t.Fatal("expected the last timed reply")
	}
	img := screen.Image()
	snapshot(t, "connected", img)
	// There must be a stroke on both sides of the missing sample at 19:44
	// and between the left edge and the first timed reply.
	for _, xIndex := range []float32{.5, 11.5, 12.5, 13.5} {
		x := int(box.X + 46 + (box.W-66)*xIndex/14)
		found := false
		for y := int(box.Y); y <= int(box.Y+box.H-27); y++ {
			red, green, _, _ := img.At(x, y).RGBA()
			if red > green+0x4000 {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("generation line breaks at %.1f", xIndex)
		}
	}
	r := usage.Filter{}.Rates(d.Recent, now)
	missed := r.Points[12]
	if _, ok := missed.Generation(); ok || generation.text(missed, true) != "—" || missed.Total() != 101 || idleMinute(missed, true) {
		t.Fatal("a visual bridge became a measurement")
	}
	screen.SetScale(2)
	snapshot(t, "connected@2x", screen.Image())
	screen.SetScale(1)
	screen.MoveTo(ui.Point{X: box.X + 46 + (box.W-66)*12/14, Y: box.Y + box.H*.4})
	snapshot(t, "connected-tip", screen.Image())
}

func TestConnectGapsOnlyMovesUntimedCoordinates(t *testing.T) {
	points := []ui.Point{{X: 0}, {X: 1}, {X: 2, Y: 20}, {X: 3}, {X: 4}, {X: 5, Y: 50}, {X: 6}, {X: 7}}
	known := []bool{false, false, true, false, false, true, false, false}
	connectGaps(points, known)
	for i, y := range []float32{20, 20, 20, 30, 40, 50, 50, 50} {
		if points[i].X != float32(i) || points[i].Y != y || known[i] != (i == 2 || i == 5) {
			t.Fatal("incorrect bridge", points, known)
		}
	}
	allMissing := []ui.Point{{Y: 5}, {Y: 9}}
	connectGaps(allMissing, []bool{false, false})
	if allMissing[0].Y != 5 || allMissing[1].Y != 9 {
		t.Fatal("fabricated observation")
	}
}
