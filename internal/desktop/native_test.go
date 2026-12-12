//go:build darwin || windows

package desktop

import (
	"fmt"
	"os"
	"path/filepath"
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
	dir := filepath.Join(home, ".gemini", "antigravity-cli", "brain", "synthetic", ".system_generated", "logs")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(dir, "transcript_full.jsonl")
	row := func(i int) string {
		return fmt.Sprintf(`{"created_at":%q,"type":"PLANNER_RESPONSE","source":"MODEL","status":"DONE","step_index":%d,"input_tokens":10,"cache_read_tokens":90,"output_tokens":8}`+"\n", time.Now().UTC().Format(time.RFC3339Nano), i)
	}
	one := row(1)
	if err := os.WriteFile(log, []byte(one), 0600); err != nil {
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
	waitFor("visible window, native tray and no grants", func() bool {
		s := d.v.live.Peek()
		return d.win.IsVisible() && d.tray != nil && s != nil && !s.HasSources() && d.v.page.Peek() == sources
	})
	d.worker.Submit(monitor.Command{Action: monitor.Enable, Tool: usage.Gravity})
	waitFor("synthetic Antigravity consumption", func() bool {
		title, _ := trayText(d.v.live.Peek())
		return title == "108 tok/min"
	})
	mygo.RunOnMain(func() { d.win.Close() })
	waitFor("closing hides window without exiting", func() bool { return !d.win.IsVisible() && !d.win.IsDestroyed() })
	mygo.RunOnMain(d.toggle)
	waitFor("native flyout visible", func() bool { return d.pop != nil && d.pop.IsVisible() })
	if err := os.WriteFile(log, []byte(one+row(2)), 0600); err != nil {
		t.Fatal(err)
	}
	waitFor("OS file notification updates the tray in the background", func() bool {
		title, _ := trayText(d.v.live.Peek())
		return title == "216 tok/min"
	})
	codex := filepath.Join(home, ".codex", "sessions")
	if err := os.MkdirAll(codex, 0700); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Add(-time.Second)
	data := fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"task_started","turn_id":"one"}}
{"timestamp":%q,"type":"token_usage_record","payload":{"turn_id":"one","response_id":"only","usage":{"input_tokens":1000,"output_tokens":81}}}
{"timestamp":%q,"type":"event_msg","payload":{"type":"task_complete","turn_id":"one","duration_ms":2500,"time_to_first_token_ms":500}}
`, now.Add(-2500*time.Millisecond).Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
	if err := os.WriteFile(filepath.Join(codex, "rollout-example.jsonl"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	d.worker.Submit(monitor.Command{Action: monitor.Enable, Tool: usage.Codex})
	waitFor("timed Codex response takes priority over total consumption", func() bool {
		title, _ := trayText(d.v.live.Peek())
		return title == "≈40 tok/s"
	})
	if d.v.toggleSpeed != nil {
		mygo.RunOnMain(d.v.toggleSpeed)
		waitFor("icon only preference saved", func() bool { return d.v.hideSpeed.Peek() && readIconOnly(d.prefFile) })
		mygo.RunOnMain(d.v.toggleSpeed)
	}
	mygo.RunOnMain(func() { d.show(overview) })
	waitFor("dashboard reopened and flyout closed", func() bool { return d.pop == nil && d.win.IsVisible() && d.v.page.Peek() == overview })
	d.worker.Submit(monitor.Command{Action: monitor.Clear, Tool: usage.Codex})
	waitFor("removing timed source restores consumption speed", func() bool {
		title, _ := trayText(d.v.live.Peek())
		return title == "216 tok/min"
	})
	d.worker.Submit(monitor.Command{Action: monitor.Clear, Tool: usage.Gravity})
	waitFor("revocation clears derived data", func() bool { return !d.v.live.Peek().HasSources() && len(d.v.live.Peek().Rows) == 0 })
}
