package desktop

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/monitor"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

func TestMenuTemplates(t *testing.T) {
	// Preview AppKit's light tint on an example menu bar using the
	// same alpha masks as the real status item, at Retina resolution.
	strip := image.NewRGBA(image.Rect(0, 0, 300, 56))
	draw.Draw(strip, strip.Bounds(), image.NewUniform(color.RGBA{103, 106, 191, 255}), image.Point{}, draw.Src)
	for _, x := range []int{136, 232} {
		draw.Draw(strip, image.Rect(x, 12, x+1, 44), image.NewUniform(color.NRGBA{255, 255, 255, 100}), image.Point{}, draw.Over)
	}
	for i, menu := range []menuSpeed{
		{generated: "86", total: "381K"}, {total: "381K"}, {},
		{generated: "99.9", total: "10K", includesWait: true},
		{generated: "86"}, {total: "91.1K"}, {total: "≥999K"}, {generated: "86", total: "91.1K"}, {generated: "999.9", total: "99.9M"}, {generated: "<0.1", total: "1"}, {generated: "99.9M"},
	} {
		img, err := png.Decode(bytes.NewReader(menu.template()))
		if err != nil {
			t.Fatal(err)
		}
		bounds := img.Bounds()
		top, bottom, width := menu.rows()
		if width == 0 {
			if bounds != image.Rect(0, 0, 36, 36) {
				t.Fatal("unexpected idle size", bounds)
			}
		} else if bounds.Dx() != 2*width || bounds.Dy() != 36 || width > 52 || top == "" || bottom == "" {
			t.Fatalf("unexpected bounds for %v: %v", menu, bounds)
		}
		var ink [2]int
		for y := range bounds.Dy() {
			for x := range bounds.Dx() {
				r, g, b, a := img.At(x, y).RGBA()
				if a == 0 {
					continue
				}
				if r+g+b > 0 {
					t.Fatal("unwanted color in template")
				}
				if y == 0 || y == bounds.Dy()-1 || x == 0 || x == bounds.Dx()-1 {
					if a > 0x4000 {
						t.Errorf("%v touches edge at (%d,%d)", menu, x, y)
						break
					}
				}
				ink[y/18]++
			}
		}
		if ink[0] < 20 || ink[1] < 20 {
			t.Fatal("missing line", menu, ink)
		}
		if i < 3 {
			at := image.Pt([]int{16, 152, 248}[i], 10)
			draw.DrawMask(strip, bounds.Add(at), image.White, image.Point{}, img, image.Point{}, draw.Over)
		}
	}
	snapshot(t, "menubar", strip)
}

func TestMessageBeforeUsageAndLastReading(t *testing.T) {
	now := time.Date(2026, 12, 12, 17, 21, 0, 0, time.Local)
	d := demo(now)
	d.Rows = nil
	source := d.Sources[usage.Codex]
	source.LastEvent = 0
	d.Sources = map[usage.Tool]monitor.Source{usage.Codex: source}
	msg := usage.Sample{Record: usage.Record{Tool: usage.Codex, At: now.UnixMilli(), Model: "example", Project: usage.Project{ID: "a", Name: "A"}}, MessageTokens: 172, GenerationMS: 2000}
	d.Recent = []usage.Sample{msg}
	var builder usage.ActivityBuilder
	clock := usage.Boundary{Turn: "turn", Start: now.Add(-2 * time.Second).UnixMilli()}
	builder.Add("session", clock, msg)
	d.Activity = builder.Build()
	menu, tip := scopedTrayText(d, usage.Focus{})
	if menu != (menuSpeed{generated: "86"}) || strings.Contains(tip, "≈") || !strings.Contains(tip, "86 tok/s（估算）") || strings.Contains(tip, "tok/min") {
		t.Fatal(menu, tip)
	}
	v := newView()
	v.apply(d)
	tray := ui.NewTester(v.panel, popW, popH)
	if !tray.HasText("等待用量记录") || !tray.HasText("86") {
		t.Fatal(tray.Texts())
	}
	snapshot(t, "tray-message", tray.Image())
	if err := tray.Click("打开面板"); err != nil || v.page.Peek() != trends {
		t.Fatal(err)
	}
	main := ui.NewTester(v.main, 880, 610)
	if !main.HasText("生成速度 · tok/s") || !main.HasText("86") || slices.Contains(main.Texts(), "0") || main.HasText("$0.00") || !slices.Contains(main.Texts(), "缓存读取  —") {
		t.Fatal(main.Texts())
	}
	if o := options(d); o.idByName["A"] != "a" || len(o.models) != 2 {
		t.Fatal(o)
	}
	snapshot(t, "message-only", main.Image())

	// The consumption ledger can arrive in a different minute. Never
	// lose the generation clock of this answer or count the message twice.
	after := *d
	after.RateTime = now.Add(2 * time.Minute)
	usageEntry := usage.Sample{Record: msg.Record}
	usageEntry.At = after.RateTime.UnixMilli()
	usageEntry.Input, usageEntry.Output = 380800, 200
	after.Recent = []usage.Sample{msg, usageEntry}
	clock.End = usageEntry.At
	builder.Add("session", clock, usageEntry)
	after.Activity = builder.Build()
	after.Rows = []usage.Bucket{{Tool: usage.Codex, Model: msg.Model, Project: msg.Project, Totals: usageEntry.Record.Totals(), Day: now.Format(time.DateOnly), Hour: now.Hour()}}
	source.LastEvent = usageEntry.At
	after.Sources = map[usage.Tool]monitor.Source{usage.Codex: source}
	v.apply(&after)
	tray.Frame()
	main.Frame()
	menu, tip = scopedTrayText(&after, usage.Focus{})
	if menu != (menuSpeed{generated: "86", total: "381K"}) || !strings.Contains(tip, "tok/s") || !tray.HasText("86") || !tray.HasText("381,000") || !main.HasText("17:21") || !main.HasText("生成速度 · tok/s") {
		t.Fatal(menu, tip, tray.Texts(), main.Texts())
	}
	snapshot(t, "tray-latest", tray.Image())
	snapshot(t, "last-generation", main.Image())
	if err := main.Click("查看今日总量"); err != nil || !main.HasText("今日累计用量") {
		t.Fatal(err, main.Texts())
	}
	expired := after
	expired.RateTime = now.Add(usage.RateHistory)
	v.apply(&expired)
	tray.Frame()
	if later, _ := scopedTrayText(&expired, usage.Focus{}); later != menu || !tray.HasText("86") {
		t.Fatal(menu, tray.Texts())
	}
}
