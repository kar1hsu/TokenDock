// Package desktop binds the independent local index to native MyGo windows.
package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/index"
	"github.com/kar1hsu/TokenDock/internal/monitor"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

type desktop struct {
	prefFile string
	v        *view
	win, pop *mygo.Window
	tray     *mygo.Tray
	lastMenu menuSpeed
	worker   *monitor.Worker
	cancel   context.CancelFunc
	finished chan struct{}
	quitting bool
}

func (d *desktop) show(page int) {
	if d.win == nil {
		return
	}
	if d.pop != nil {
		d.pop.Close()
	}
	if page >= 0 {
		d.v.preview.Set(nil)
		d.v.reset()
		if page == trends {
			d.v.period.Set(livePeriod)
		}
		d.v.navigate(page)
	}
	if runtime.GOOS == "darwin" {
		mygo.App.Dock.Show()
	}
	if d.win.IsMinimized() {
		d.win.Restore()
	}
	d.win.Show()
	d.win.Focus()
}

func (d *desktop) choose(tool usage.Tool) {
	go func() {
		title := "选择 " + tool.Name() + " 的日志目录"
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: d.win, Title: title, ButtonLabel: "开启此目录", Directory: true, ShowHiddenFiles: true})
		d.win.Update(func() {
			if err != nil {
				d.v.errorText.Set("无法打开目录选择器")
				return
			}
			if len(paths) != 1 {
				return
			}
			d.v.submit(monitor.Command{Action: monitor.Enable, Tool: tool, Folder: paths[0]})
		})
	}()
}

func watch(ctx context.Context, root index.Root, notify func()) {
	if ctx.Err() != nil || !root.Available() {
		return
	}
	files, err := mygo.WatchFiles(ctx, root.Path, mygo.FileWatchOptions{
		Recursive: true, HintsOnly: true, Debounce: 1200 * time.Millisecond, MaxDelay: 4 * time.Second,
		Ignore: func(rel string, dir bool) bool { return !root.Allow(rel, dir) },
	})
	if err != nil {
		return
	} // a periodic reconciliation also runs on every platform
	defer files.Close()
	for {
		if _, err := files.Next(ctx); err != nil {
			return
		}
		notify()
	}
}

func (d *desktop) publish(snap *monitor.Snapshot) {
	d.win.Update(func() {
		if d.quitting {
			return
		}
		d.v.apply(snap)
		d.updateTray(snap)
	})
}

func (d *desktop) ready(store *index.Store) {
	d.v = newView()
	d.initScope()
	if runtime.GOOS == "darwin" {
		d.v.hideSpeed.Set(readIconOnly(d.prefFile))
		d.v.toggleSpeed = func() {
			next := !d.v.hideSpeed.Peek()
			if err := saveIconOnly(d.prefFile, next); err != nil {
				d.v.errorText.Set("无法保存菜单栏偏好")
				return
			}
			d.v.hideSpeed.Set(next)
			d.updateTray(d.v.live.Peek())
		}
	}
	d.worker = monitor.New(store, watch, d.publish)
	d.v.send = d.worker.Submit
	d.v.choose = d.choose
	d.v.quit = mygo.App.Quit
	d.v.open = d.show
	d.win = mygo.NewWindow(mygo.WindowOptions{
		Title: "TokenDock", Width: 1040, Height: 712, MinWidth: 880, MinHeight: 610,
		TrafficLightPosition: &mygo.Point{X: 18, Y: 22}, TitleBarHeight: toolbarH,
		TitleBarStyle: mygo.TitleBarHidden, Content: ui.View(d.v.main),
	})
	if err := d.installTray(); err != nil {
		// Keep the app usable if the desktop does not provide a tray.
		d.win.OnClosed(func() {
			if !d.quitting {
				mygo.App.Quit()
			}
		})
	} else {
		d.win.OnClose(func(e *mygo.CloseEvent) {
			if d.quitting {
				return
			}
			e.PreventDefault()
			d.win.Hide()
			if runtime.GOOS == "darwin" {
				mygo.App.Dock.Hide()
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	d.finished = make(chan struct{})
	go func() { defer close(d.finished); d.worker.Run(ctx) }()
	mygo.Power.OnResume(func() { d.worker.Submit(monitor.Command{Action: monitor.Refresh}) })
}

func Run() error {
	mygo.App.SetName("TokenDock")
	mygo.App.SetVersion(Version)
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	if runtime.GOOS == "windows" && os.Getenv("LOCALAPPDATA") != "" {
		dir = os.Getenv("LOCALAPPDATA")
	}
	// Only settings, the local salt and derived usage data live here.
	db, err := index.Open(filepath.Join(dir, "TokenDock"), home)
	if err != nil {
		return errors.New("无法打开 TokenDock 本地索引")
	}
	defer db.Close()
	d := &desktop{prefFile: filepath.Join(dir, "TokenDock", "menubar")}
	d.bindLifecycle()
	mygo.App.WhenReady(func() { d.ready(db) })
	err = mygo.App.Run()
	d.stop()
	return err
}

func (d *desktop) stop() {
	if d.cancel != nil {
		d.cancel()
		<-d.finished
	}
}

func (d *desktop) bindLifecycle() {
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { d.quitting = true })
	mygo.App.OnQuitCanceled(func() { d.quitting = false })
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		if d.cancel != nil {
			d.cancel()
		}
		if d.tray != nil {
			d.tray.Destroy()
		}
	})
	mygo.App.OnSecondInstance(func([]string, string) { d.show(-1) })
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnActivate(func(visible bool) {
		if !visible && d.pop == nil && d.win != nil && mygo.App.ActivationPolicy() == mygo.ActivationPolicyRegular {
			d.show(-1)
		}
	})
}

func (d *desktop) updateTray(snap *monitor.Snapshot) {
	if d.tray == nil {
		return
	}
	menu, tip := scopedTrayText(snap, d.v.focus.Peek())
	if runtime.GOOS == "darwin" {
		if d.v.hideSpeed.Peek() {
			menu = menuSpeed{}
		}
		if menu != d.lastMenu {
			if err := d.tray.SetIcon(menu.template(), true); err == nil {
				d.lastMenu = menu
			}
		}
	}
	d.tray.SetToolTip(tip)
}

// A display preference is local to this installation, independent of grants.
// The default shows compact readouts while active.
func readIconOnly(path string) bool {
	if path == "" {
		return false
	}
	b, err := os.ReadFile(path)
	return err == nil && string(b) == "icon"
}

func saveIconOnly(path string, iconOnly bool) error {
	if path == "" {
		return nil
	}
	value := "speed"
	if iconOnly {
		value = "icon"
	}
	return savePreference(path, value)
}

func savePreference(path, value string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tokendock-pref-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.WriteString(value)
	if err := tmp.Close(); err != nil {
		return err
	}
	if writeErr != nil {
		return writeErr
	}
	return os.Rename(tmp.Name(), path)
}
