//go:build darwin || windows

package desktop

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/kar1hsu/TokenDock/internal/index"
	"github.com/kar1hsu/TokenDock/internal/monitor"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

// The real event loop must own the process's main thread on macOS. Ordinary
// unit tests need no GUI. Opt in only from an interactive desktop session.
func TestMain(m *testing.M) {
	if os.Getenv("TOKENDOCK_NATIVE_SMOKE") != "1" {
		os.Exit(m.Run())
	}
	mygo.App.SetName("TokenDock Test")
	result := make(chan int, 1)
	mygo.App.WhenReady(func() {
		go func() { result <- m.Run(); mygo.App.Quit() }()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(<-result)
}

func TestNativeSmoke(t *testing.T) {
	if os.Getenv("TOKENDOCK_NATIVE_SMOKE") != "1" {
		t.Skip("requires an interactive macOS or Windows desktop")
	}
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	client := filepath.Join(home, ".gemini", "antigravity-cli")
	dir := filepath.Join(client, "brain", "synthetic", ".system_generated", "logs")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(dir, "transcript_full.jsonl")
	row := func(i int) string {
		return fmt.Sprintf(`{"created_at":%q,"type":"PLANNER_RESPONSE","source":"MODEL","status":"DONE","step_index":%d,"input_tokens":10,"cache_read_tokens":90,"output_tokens":8}`+"\n", time.Now().UTC().Format(time.RFC3339Nano), i)
	}
	one := fmt.Sprintf(`{"created_at":%q,"type":"USER_INPUT","step_index":0}`+"\n", time.Now().UTC().Format(time.RFC3339Nano)) + row(1)
	if err := os.WriteFile(log, []byte(one), 0600); err != nil {
		t.Fatal(err)
	}
	catalog, err := sql.Open("sqlite", filepath.Join(client, "conversation_summaries.db"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = catalog.Exec(`CREATE TABLE conversation_summaries(conversation_id TEXT PRIMARY KEY,workspace_uris TEXT,title TEXT);
		INSERT INTO conversation_summaries VALUES('synthetic','["file:///workspace/Studio"]','交互设计')`)
	if err != nil {
		catalog.Close()
		t.Fatal(err)
	}
	if err := catalog.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := index.Open(filepath.Join(home, "app-data"), home)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	d := &desktop{prefFile: filepath.Join(home, "app-data", "menubar")}
	mygo.RunOnMain(func() { d.bindLifecycle(); d.ready(db) })
	defer d.stop()
	waitFor := func(label string, cond func() bool) {
		t.Helper()
		end := time.Now().Add(12 * time.Second)
		for time.Now().Before(end) {
			var ok bool
			mygo.RunOnMain(func() { ok = cond() })
			if ok {
				t.Log(label)
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("timeout: %s", label)
	}
	waitFor("realtime trend, native tray and no grants", func() bool {
		s := d.v.live.Peek()
		return d.win.IsVisible() && d.tray != nil && s != nil && !s.HasSources() && d.v.page.Peek() == trends && d.v.tabs[trends].period.Peek() == livePeriod
	})

	// Compare actual AppKit bounds including the system's padding.
	var idle, previous, single, both int
	if runtime.GOOS == "darwin" {
		waitFor("macOS glyph", func() bool {
			idle = d.tray.Bounds().Width
			return idle > 0
		})
		mygo.RunOnMain(func() { d.tray.SetTitle("381K tokens") })
		waitFor("previous single-line layout", func() bool {
			previous = d.tray.Bounds().Width
			return previous > idle
		})
		mygo.RunOnMain(func() { d.tray.SetTitle("") })
		waitFor("reset for compact readouts", func() bool { return d.tray.Bounds().Width == idle })
	}
	d.worker.Submit(monitor.Command{Action: monitor.Enable, Tool: usage.Gravity})
	waitFor("one enable includes project and timing, missing clock retains usage", func() bool {
		snap := d.v.live.Peek()
		grant := snap.Sources[usage.Gravity]
		title, _ := scopedTrayText(snap, d.v.focus.Peek())
		return d.v.page.Peek() == trends && title == (menuSpeed{total: "108"}) &&
			grant.NativeTiming && grant.ProjectLinks && grant.LinkedSessions == 1 &&
			len(snap.Activity.Sessions) == 1 && snap.Activity.Sessions[0].Home.Name == "Studio" && snap.Activity.Sessions[0].Title == "交互设计"
	})
	if runtime.GOOS == "darwin" {
		waitFor("single speed takes less space", func() bool {
			single = d.tray.Bounds().Width
			return single > idle && single < previous
		})
	}
	mygo.RunOnMain(func() {
		d.v.tabs[trends].setPeriod(1)
		d.v.tabs[trends].setFilter(usage.Filter{Tool: usage.Gravity})
		d.win.Close()
	})
	waitFor("closing hides window without exiting", func() bool { return !d.win.IsVisible() && !d.win.IsDestroyed() })
	mygo.RunOnMain(d.toggle)
	waitFor("native flyout visible", func() bool { return d.pop != nil && d.pop.IsVisible() })
	if err := os.WriteFile(log, []byte(one+row(2)), 0600); err != nil {
		t.Fatal(err)
	}
	waitFor("OS file notification updates the tray in the background", func() bool {
		title, _ := scopedTrayText(d.v.live.Peek(), d.v.focus.Peek())
		return title == (menuSpeed{total: "216"})
	})
	codex := filepath.Join(home, ".codex", "sessions")
	if err := os.MkdirAll(codex, 0700); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	data := fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"task_started","turn_id":"one"}}
{"type":"response_item","payload":{"type":"function_call"}}
{"timestamp":%q,"type":"event_msg","payload":{"type":"item_completed","turn_id":"one","item":{"type":"AgentMessage","id":"msg"},"started_at_ms":%d,"completed_at_ms":%d,"content_token_count":80}}
`, now.Add(-2500*time.Millisecond).Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), now.UnixMilli()-2000, now.UnixMilli())
	path := filepath.Join(codex, "rollout-example.jsonl")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	d.worker.Submit(monitor.Command{Action: monitor.Enable, Tool: usage.Codex})
	waitFor("message clock appears before usage or task completion", func() bool {
		menu, _ := scopedTrayText(d.v.live.Peek(), d.v.focus.Peek())
		return menu == (menuSpeed{generated: "40"}) && d.v.live.Peek().Activity.Total.Total() == 216
	})
	data += fmt.Sprintf(`{"timestamp":%q,"type":"token_usage_record","payload":{"turn_id":"one","response_id":"only","model":"gpt-6.3-astra","service_tier":"priority","usage":{"input_tokens":1000,"output_tokens":81}}}
{"timestamp":%q,"type":"event_msg","payload":{"type":"task_complete","turn_id":"one","duration_ms":2500}}
`, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	waitFor("late usage updates only the selected token total", func() bool {
		title, _ := scopedTrayText(d.v.live.Peek(), d.v.focus.Peek())
		return title == (menuSpeed{generated: "40", total: "1.1K"}) && d.v.live.Peek().Activity.Total.Total() == 1297
	})
	checkPrice := func(label string, base int64) {
		waitFor(label, func() bool {
			snap := d.v.live.Peek()
			c := snap.Activity.Resolve(d.v.focus.Peek()).Cost
			return c.Fast == 1 && c.FastExtra == base && c.NanoUSD() == 2*base &&
				snap.Activity.Total.Total() == 1297 && snap.Activity.ByTool[usage.Codex].Cost == c
		})
	}
	checkPrice("Fast pricing reaches the selected answer", 1000*8000+81*40000)
	d.worker.Submit(monitor.Command{Action: monitor.SetPrice, Model: "gpt-6.3-astra", Price: usage.Prices{Input: 1000, Output: 5000}})
	checkPrice("local price updates the open tray", 1000*1000+81*5000)
	d.worker.Submit(monitor.Command{Action: monitor.ResetPrice, Model: "gpt-6.3-astra"})
	checkPrice("removing the override restores bundled prices", 1000*8000+81*40000)
	if d.v.toggleSpeed != nil {
		waitFor("both speeds take less space", func() bool {
			both = d.tray.Bounds().Width
			return both > single && both < previous
		})
		t.Logf("AppKit menu width (pt): previous %d, dual %d, single %d, idle %d", previous, both, single, idle)
		mygo.RunOnMain(d.v.toggleSpeed)
		waitFor("icon only preference saved", func() bool { return d.v.hideSpeed.Peek() && readIconOnly(d.prefFile) && d.tray.Bounds().Width == idle })
		mygo.RunOnMain(d.v.toggleSpeed)
		waitFor("both speeds restored", func() bool { return d.tray.Bounds().Width == both })
	}
	// Exercise the same scope binding as the popup and dashboard. The
	// unmeasured Antigravity task counts towards global tokens, never
	// towards the measured Codex speed.
	surface := &scopeView{v: d.v, tray: true}
	mygo.RunOnMain(func() { surface.choose(usage.Focus{Scope: usage.Global}) })
	waitFor("scope shared by tray and window", func() bool {
		snap := d.v.live.Peek()
		x := snap.Activity.Resolve(d.v.focus.Peek())
		title, _ := scopedTrayText(snap, d.v.focus.Peek())
		return x.Total() == 1297 && x.Questions == 2 && title == (menuSpeed{generated: "40", total: "1.3K"}) && readScope(filepath.Join(home, "app-data", "scope")) == usage.Global
	})
	mygo.RunOnMain(func() {
		a := d.v.live.Peek().Activity
		surface.choose(usage.Focus{Scope: usage.Conversation, Session: a.Sessions[1].ID})
	})
	waitFor("pin to one Antigravity session", func() bool {
		title, _ := scopedTrayText(d.v.live.Peek(), d.v.focus.Peek())
		return title == (menuSpeed{total: "216"})
	})
	mygo.RunOnMain(func() { surface.choose(usage.Focus{}); d.show(resumePage) })
	waitFor("flyout resumes the hidden report with its original period and tool", func() bool {
		tab := d.v.tabs[trends]
		return d.pop == nil && d.win.IsVisible() && d.v.page.Peek() == trends && tab.period.Peek() == 1 && tab.filter.Peek().Tool == usage.Gravity
	})
	mygo.RunOnMain(func() { d.show(sources) })
	waitFor("explicit source navigation remembers the report", func() bool {
		return d.v.page.Peek() == sources && d.v.sourceBack == trends
	})
	d.worker.Submit(monitor.Command{Action: monitor.DisableProjectLinks, Tool: usage.Gravity})
	waitFor("disabling project links preserves timing and usage", func() bool {
		snap := d.v.live.Peek()
		grant := snap.Sources[usage.Gravity]
		return grant.NativeTiming && !grant.ProjectLinks && snap.Activity != nil && len(snap.Activity.Sessions) == 2 &&
			snap.Activity.ByTool[usage.Gravity].Total() == 216 &&
			snap.Activity.Sessions[1].Home.ID == "unknown" && snap.Activity.Sessions[1].Title == ""
	})
	d.worker.Submit(monitor.Command{Action: monitor.EnableProjectLinks, Tool: usage.Gravity})
	waitFor("restoring project links regroups existing usage", func() bool {
		snap := d.v.live.Peek()
		return snap.Sources[usage.Gravity].LinkedSessions == 1 && snap.Activity != nil &&
			len(snap.Activity.Sessions) == 2 && snap.Activity.Sessions[1].Home.Name == "Studio" && snap.Activity.Sessions[1].Title == "交互设计"
	})
	mygo.RunOnMain(func() { d.show(overview) })
	waitFor("dashboard reopened and flyout closed", func() bool { return d.pop == nil && d.win.IsVisible() && d.v.page.Peek() == overview })
	d.worker.Submit(monitor.Command{Action: monitor.Clear, Tool: usage.Codex})
	waitFor("removing timed source restores actual untimed count", func() bool {
		title, _ := scopedTrayText(d.v.live.Peek(), d.v.focus.Peek())
		return title == (menuSpeed{total: "216"})
	})
	d.worker.Submit(monitor.Command{Action: monitor.Clear, Tool: usage.Gravity})
	waitFor("revocation clears derived data", func() bool { return !d.v.live.Peek().HasSources() && len(d.v.live.Peek().Rows) == 0 })
}
