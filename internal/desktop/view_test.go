package desktop

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/index"
	"github.com/kar1hsu/TokenDock/internal/monitor"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

func snapshot(t *testing.T, name string, img image.Image) {
	t.Helper()
	dir := os.Getenv("TOKENDOCK_SNAPSHOTS")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err = png.Encode(file, img); err != nil {
		t.Fatal(err)
	}
}

func TestBrand(t *testing.T) {
	for _, template := range []bool{true, false} {
		img, err := png.Decode(bytes.NewReader(trayImage(template)))
		side := 48
		if template {
			side = 36
		}
		if err != nil || img.Bounds() != image.Rect(0, 0, side, side) {
			t.Fatalf("invalid tray image, template %v: %v", template, err)
		}
		if _, _, _, a := img.At(side*69/100, side*52/100).RGBA(); a == 0 {
			t.Fatalf("missing icon, template %v", template)
		}
		if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
			t.Fatalf("opaque tray background, template %v", template)
		}
		if template {
			if _, _, _, a := img.At(10, 10).RGBA(); a != 0 {
				t.Fatal("template must preserve holes in the glyph")
			}
			snapshot(t, "template", img)
		} else {
			snapshot(t, "badge", img)
		}
	}
	app := dockImage()
	if app.Bounds() != image.Rect(0, 0, 1024, 1024) {
		t.Fatal("unexpected asset canvas")
	}
	for _, pt := range []image.Point{{86, 512}, {940, 512}, {512, 86}, {512, 940}} {
		if app.RGBAAt(pt.X, pt.Y).A >= 128 {
			t.Fatalf("excess icon footprint %v", pt)
		}
	}
	for _, pt := range []image.Point{{103, 512}, {920, 512}, {512, 103}, {512, 920}} {
		if app.RGBAAt(pt.X, pt.Y).A < 240 {
			t.Fatalf("undersized body %v", pt)
		}
	}
	snapshot(t, "icon", app)
}

func TestEmbeddedLightToolIcons(t *testing.T) {
	seen := make(map[string]bool)
	for _, tool := range usage.Tools {
		icon := toolIcons[tool]
		if icon == nil {
			t.Fatalf("missing embedded %s icon", tool)
		}
		if w, h := ui.ImageSize(icon); w != 128 || h != w {
			t.Fatalf("%s bitmap size %v x %v", tool, w, h)
		}
		view := ui.NewTester(func() {
			// Hold the surface fixed so only the icon pixels can change.
			ui.Current().Root().Style(s.Background(white))
			toolIcon(tool, 32)
		}, 32, 32)
		light := view.Image()
		if light.RGBAAt(16, 16).A < 240 || seen[string(light.Pix)] {
			t.Fatalf("empty or duplicate %s artwork", tool)
		}
		seen[string(light.Pix)] = true
		view.SetDark(true)
		view.Frame()
		if !bytes.Equal(view.Image().Pix, light.Pix) {
			t.Fatalf("%s artwork changed with the theme", tool)
		}
	}
}

func TestTray(t *testing.T) {
	v := newView()
	now := time.Date(2026, 12, 12, 17, 21, 45, 0, time.Local)
	v.apply(&monitor.Snapshot{Time: now})
	v.sample()
	tt := ui.NewTester(v.panel, popW, popH)
	if !tt.HasText("暂无可核算记录") {
		t.Fatalf("preview leaked to tray: %v", tt.Texts())
	}
	if title, _ := scopedTrayText(v.live.Peek(), v.focus.Peek()); title != (menuSpeed{}) {
		t.Fatal(title)
	}
	snapshot(t, "tray-empty", tt.Image())
	d := demo(now)
	v.apply(d)
	tt.Frame()
	if !tt.HasText(number(d.Activity.Resolve(usage.Focus{}).Total())) {
		t.Fatal(tt.Texts())
	}
	snapshot(t, "tray", tt.Image())
	tt.SetScale(2)
	snapshot(t, "tray@2x", tt.Image())
	tt.SetScale(1)
	if title, _ := scopedTrayText(d, v.focus.Peek()); title.generated != "86" || title.total == "" {
		t.Fatal(title)
	}
	d.Sources[usage.Gravity] = monitor.Source{Status: index.Status{Authorized: true, Enabled: true}, Progress: index.Progress{Missing: true}}
	if title, _ := scopedTrayText(d, v.focus.Peek()); title.generated != "86" || title.total == "" {
		t.Fatal(title)
	}
	if err := tt.Click("数据来源"); err != nil || v.page.Peek() != sources || v.preview.Peek() != nil {
		t.Fatalf("sources button: %v", err)
	}
	if err := tt.Click("打开面板"); err != nil || v.page.Peek() != sources {
		t.Fatalf("dashboard button: %v", err)
	}
}

func TestPreviewAndOptIn(t *testing.T) {
	v := newView()
	var cmds []monitor.Command
	v.send = func(c monitor.Command) bool { cmds = append(cmds, c); return true }
	v.apply(&monitor.Snapshot{Time: time.Now()})
	tt := ui.NewTester(v.main, 1072, 732)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %s: %v %v", label, err, tt.Texts())
		}
	}
	if v.page.Peek() != trends || !tt.HasText("管理来源") || !tt.HasText("查看示例") {
		t.Fatal(tt.Texts())
	}
	snapshot(t, "first-launch", tt.Image())
	click("查看示例")
	if v.page.Peek() != trends || !tt.HasText("生成速度") || !tt.HasText("退出示例") {
		t.Fatal(tt.Texts())
	}
	click("模型分析")
	if !tt.HasText("gemini-3-pro") {
		t.Fatal(tt.Texts())
	}
	click("项目统计")
	if !tt.HasText("Orbit API") {
		t.Fatal(tt.Texts())
	}
	click("用量趋势")
	click("近 30 天")
	if v.tabs[trends].period.Peek() != 2 {
		t.Fatal("range did not change")
	}
	click("查看 Claude Code")
	if v.tabs[trends].filter.Peek().Tool != usage.Claude {
		t.Fatal("tool filter failed")
	}
	click("重置")
	if v.tabs[trends].filter.Peek().Tool != "" {
		t.Fatal("reset failed")
	}
	click("退出示例")
	if v.page.Peek() != trends || v.preview.Peek() != nil || len(cmds) > 0 {
		t.Fatal("preview submitted a command")
	}
	click("管理来源")
	snapshot(t, "sources", tt.Image())
	click("开启 Codex")
	if len(cmds) != 1 || cmds[0].Tool != usage.Codex || cmds[0].Action != monitor.Enable {
		t.Fatal(cmds)
	}
	v.apply(demo(time.Now()))
	tt.Frame()
	click("返回用量趋势")
	if v.page.Peek() != trends {
		t.Fatal("unexpected page after enabling a source")
	}
}

func TestDashboardSizes(t *testing.T) {
	stamp := time.Date(2026, 12, 12, 17, 21, 45, 0, time.Local)
	for _, tc := range []struct {
		name             string
		page, days, w, h int
		dark             bool
	}{
		{"overview", overview, livePeriod, 1040, 712, false},
		{"trends", trends, livePeriod, 1040, 712, false},
		{"history", trends, 1, 1072, 732, false},
		{"small", overview, livePeriod, 880, 610, true},
		{"compact", trends, 2, 888, 630, true},
		{"projects", projects, livePeriod, 1072, 732, false},
		{"models", models, livePeriod, 940, 660, false},
		{"project-history", projects, 1, 888, 630, true},
		{"enabled", sources, 1, 888, 630, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := newView()
			v.apply(demo(stamp))
			v.page.Set(tc.page)
			if tc.page >= trends && tc.page <= projects {
				v.tabs[tc.page].setPeriod(tc.days)
			}
			tt := ui.NewTesterWith(v.main, float32(tc.w), float32(tc.h), ui.TesterOptions{Dark: tc.dark})
			if !tt.HasText("TokenDock") {
				t.Fatal("missing app name")
			}
			if u := tt.Untracked(); len(u) > 0 {
				t.Errorf("untracked %v", u)
			}
			snapshot(t, tc.name, tt.Image())
			if tc.name == "models" {
				tt.MoveTo(ui.Point{})
				tt.SetScale(2)
				tt.Frame()
				total := today(v.live.Peek())
				if !tt.HasText(number(total.Total())) {
					t.Fatal("demo does not reconcile approval and user usage", tt.Texts())
				}
				snapshot(t, "system-usage", tt.Image())
				tap(t, tt, "展开 "+usage.AutoReviewModel)
			}
			if tc.name == "trends" || tc.name == "overview" || tc.name == "projects" || tc.name == "history" {
				tt.SetScale(2)
				snapshot(t, tc.name+"@2x", tt.Image())
			}
		})
	}
}

func TestClaudeSourceDistinguishesUsageFromIndexUpdate(t *testing.T) {
	now := time.Date(2026, 12, 12, 17, 21, 0, 0, time.Local)
	d := demo(now)
	src := d.Sources[usage.Claude]
	src.Files = 13
	src.LastEvent = now.AddDate(0, 0, -9).UnixMilli()
	d.Sources[usage.Claude] = src
	v := newView()
	v.apply(d)
	v.navigate(sources)
	tt := ui.NewTester(v.main, 880, 610)
	if !tt.HasText("含 Claude CLI") || !tt.HasText("13 个日志文件   ·   最近用量 12/03 17:21   ·   索引更新 12/12 17:21") {
		t.Fatal(tt.Texts())
	}
	tt.Resize(880, 700)
	snapshot(t, "claude-cli-source", tt.Image())
}

func TestSourceControlsAndProjectAlias(t *testing.T) {
	v := newView()
	var cmds []monitor.Command
	v.send = func(c monitor.Command) bool { cmds = append(cmds, c); return true }
	d := demo(time.Date(2026, 12, 12, 17, 21, 45, 0, time.Local))
	d.Aliases = []index.Alias{{Project: usage.Project{ID: "c34dddc1", Name: "Orbit API"}}}
	v.apply(d)
	tt := ui.NewTester(v.main, 1072, 732)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %s: %v %v", label, err, tt.Texts())
		}
	}
	click("项目统计")
	click("项目别名")
	click("编辑 Orbit API " + localTag(d.Aliases[0].Project.ID))
	click("编辑别名")
	tt.Type("同一")
	next := *d
	next.RateTime = d.Time.Add(time.Minute)
	v.apply(&next)
	tt.Frame()
	if !tt.Focused("编辑别名") {
		t.Fatal("a live update interrupted alias entry")
	}
	tt.Type("工作区")
	click("保存")
	if len(cmds) != 1 || cmds[0].Action != monitor.Alias || cmds[0].Title != "同一工作区" || cmds[0].ProjectID != "c34dddc1" {
		t.Fatal(cmds)
	}
	click("完成")
	click("展开 Orbit API")
	if v.page.Peek() != projects || v.tabs[projects].details["Orbit API"] == nil {
		t.Fatal("project should expand in place")
	}
	click("数据来源")
	click("暂停 Codex")
	click("清除 Antigravity")
	click("取消")
	if len(cmds) != 2 || cmds[1].Action != monitor.Pause {
		t.Fatal(cmds)
	}
	click("清除 Antigravity")
	click("确认清除")
	if len(cmds) != 3 || cmds[2].Action != monitor.Clear || cmds[2].Tool != usage.Gravity {
		t.Fatal(cmds)
	}
}

func TestMissingBreakdown(t *testing.T) {
	if cacheRate(usage.Counts{Input: 100, Read: 1, Missing: usage.NoRead}) != "—" ||
		cacheRate(usage.Counts{Input: 100}) != "0%" || breakdown(0, true, short) != "—" ||
		breakdown(120, true, short) != "≥120" {
		t.Fatal("missing detail confused with zero")
	}
}
