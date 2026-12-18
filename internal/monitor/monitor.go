// Package monitor serializes user operations and refreshes on one background
// worker. The UI receives immutable numeric summaries without raw log lines.
package monitor

import (
	"context"
	"errors"
	"maps"
	"strings"
	"sync"
	"time"

	"github.com/kar1hsu/TokenDock/internal/index"
	"github.com/kar1hsu/TokenDock/internal/pricefeed"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

type Action int

const (
	Refresh Action = iota
	Enable
	Pause
	Clear
	Alias
	SetPrice
	ResetPrice
	SyncPrices
	EnablePriceAuto
	DisablePriceAuto
)

type Command struct {
	Action                   Action
	Tool                     usage.Tool
	Folder, ProjectID, Title string
	Model                    string
	Price                    usage.Prices
}

type Source struct {
	index.Status
	index.Progress
	Busy, Failed bool
}
type Snapshot struct {
	Prices      usage.PriceBook
	PriceStatus PriceStatus
	Activity    *usage.Activity
	Sources     map[usage.Tool]Source
	Rows        []usage.Bucket
	Recent      []usage.Sample
	Aliases     []index.Alias
	Time        time.Time
	RateTime    time.Time
	Error       string
}

// Now advances calendar minutes even when the last scan saw no writes.
func (s *Snapshot) Now() time.Time {
	if s.RateTime.After(s.Time) {
		return s.RateTime
	}
	return s.Time
}

func (s *Snapshot) HasSources() bool {
	for _, src := range s.Sources {
		if src.Authorized {
			return true
		}
	}
	return false
}

func (s *Snapshot) Regrouping() bool {
	for _, src := range s.Sources {
		if src.NeedsRegroup && src.Busy {
			return true
		}
	}
	return false
}

type Watcher func(context.Context, index.Root, func())

type Worker struct {
	db       *index.Store
	publish  func(*Snapshot)
	watch    Watcher
	commands chan Command
	changes  chan struct{}
	mu       sync.Mutex
	cancel   context.CancelFunc

	// Owned by Run.
	state    Snapshot
	download download
	watches  map[string]context.CancelFunc
	watching sync.WaitGroup
}

func New(db *index.Store, watch Watcher, publish func(*Snapshot)) *Worker {
	return &Worker{
		db: db, watch: watch, publish: publish,
		download: download{fetch: pricefeed.Fetch},
		commands: make(chan Command, 16), changes: make(chan struct{}, 1),
		state:   Snapshot{Sources: map[usage.Tool]Source{}},
		watches: map[string]context.CancelFunc{},
	}
}

// Submit is safe from the UI thread, even while indexing a large archive.
func (w *Worker) Submit(cmd Command) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	select {
	case w.commands <- cmd:
		if cmd.Action != Refresh && cmd.Action != SyncPrices && cmd.Action != EnablePriceAuto && cmd.Action != DisablePriceAuto && w.cancel != nil {
			w.cancel()
		}
		return true
	default:
		return false
	}
}

func (w *Worker) emit() {
	copy := w.state
	copy.Sources = maps.Clone(copy.Sources)
	w.publish(&copy)
}

func (w *Worker) tick(now time.Time) {
	next := usage.NextRateChange(w.state.Recent, w.state.Now())
	if !next.IsZero() && !now.Before(next) {
		w.state.RateTime = now
		w.emit()
	}
}

func (w *Worker) load(ctx context.Context) error {
	now := time.Now()
	reports, err := w.db.Reports(ctx, now)
	if err != nil {
		return err
	}
	aliases, err := w.db.Aliases(ctx)
	if err != nil {
		return err
	}
	w.state.Rows, w.state.Aliases, w.state.Activity = reports.Rows, aliases, reports.Activity
	w.state.Prices = reports.Prices
	w.state.Recent, w.state.RateTime = reports.Recent, now
	return nil
}

func (w *Worker) configure(ctx context.Context, c Command) error {
	var err error
	w.state.Error = ""
	if w.state.Time.IsZero() {
		w.state.PriceStatus.PriceSync, err = w.db.PriceSync(ctx)
		if err != nil {
			return err
		}
	}
	switch c.Action {
	case Enable:
		err = w.db.Enable(ctx, c.Tool, c.Folder)
	case Pause:
		err = w.db.Pause(ctx, c.Tool)
	case Clear:
		err = w.db.Clear(ctx, c.Tool)
	case Alias:
		err = w.db.SetAlias(ctx, c.ProjectID, strings.TrimSpace(c.Title))
	case SetPrice:
		err = w.db.SetPrice(ctx, c.Model, &c.Price)
	case ResetPrice:
		err = w.db.SetPrice(ctx, c.Model, nil)
	}
	if err != nil {
		return err
	}
	for _, tool := range usage.Tools {
		st, err := w.db.Status(ctx, tool)
		if err != nil {
			return err
		}
		w.state.Sources[tool] = Source{Status: st}
	}
	w.updateWatches(ctx)
	if w.state.Time.IsZero() || c.Action != Refresh {
		if c.Action == Pause || c.Action == Clear {
			w.state.Recent = nil
			w.state.Activity = nil
		}
		if c.Action == Clear {
			w.state.Rows, w.state.Aliases = nil, nil
		}
		// Do not flash the previous version's per-thread answers or speed
		// on launch. The first scan publishes the regrouped view.
		for tool, src := range w.state.Sources {
			if src.Enabled && src.NeedsRegroup {
				src.Busy = true
				w.state.Sources[tool] = src
			}
		}
		if !w.state.Regrouping() {
			if err = w.load(ctx); err != nil {
				return err
			}
		}
	}
	w.state.Time = time.Now()
	w.emit()
	return nil
}

func (w *Worker) updateWatches(ctx context.Context) {
	if w.watch == nil {
		return
	}
	wanted := map[string]bool{}
	for _, src := range w.state.Sources {
		for _, root := range w.db.Roots(src.Status) {
			if !root.Available() {
				continue
			}
			wanted[root.Path] = true
			if _, ok := w.watches[root.Path]; ok {
				continue
			}
			job, cancel := context.WithCancel(ctx)
			w.watches[root.Path] = cancel
			w.watching.Go(func() {
				w.watch(job, root, func() {
					select {
					case w.changes <- struct{}{}:
					default:
					}
				})
			})
		}
	}
	for path, stop := range w.watches {
		if !wanted[path] {
			stop()
			delete(w.watches, path)
		}
	}
}

func (w *Worker) scan(parent context.Context, manual bool) {
	ctx, cancel := context.WithCancel(parent)
	w.mu.Lock()
	w.cancel = cancel
	// A pause may already be queued between configure and scan.
	if len(w.commands) > 0 {
		cancel()
	}
	w.mu.Unlock()
	defer func() { cancel(); w.mu.Lock(); w.cancel = nil; w.mu.Unlock() }()

	dirty := w.state.Time.Format(time.DateOnly) != time.Now().Format(time.DateOnly)
	lastPublish := time.Now()
	lastRead := lastPublish
	for _, tool := range usage.Tools {
		if ctx.Err() != nil {
			return
		}
		src := w.state.Sources[tool]
		if !src.Enabled {
			continue
		}
		progress, err := w.db.Scan(ctx, tool, func(p index.Progress) {
			if time.Since(lastPublish) < 350*time.Millisecond && !(manual && p.Done == 0) {
				return
			}
			if !w.state.Regrouping() && p.Changed > 0 && time.Since(lastRead) > 3*time.Second {
				_ = w.load(ctx)
				lastRead = time.Now()
			}
			src.Progress, src.Busy = p, true
			w.state.Sources[tool] = src
			w.state.RateTime = time.Now()
			w.emit()
			lastPublish = time.Now()
		})
		if ctx.Err() != nil {
			return
		}
		src.Progress, src.Busy, src.Failed = progress, false, err != nil
		if progress.Changed > 0 || progress.TitlesChanged {
			dirty = true
		}
		if st, err := w.db.Status(ctx, tool); err == nil {
			src.Status = st
		} else {
			src.Failed = true
		}
		w.state.Sources[tool] = src
	}
	if dirty || manual {
		if err := w.load(ctx); err != nil {
			w.state.Error = "读取统计失败，请重试"
		}
	}
	if ctx.Err() != nil {
		return
	}
	w.state.Time = time.Now()
	w.emit()
}

func (w *Worker) Run(ctx context.Context) {
	defer func() {
		w.stopPrices()
		for _, stop := range w.watches {
			stop()
		}
		w.watching.Wait()
	}()
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	// This only moves existing samples across minute boundaries. No file
	// system or database polling on the rate clock.
	clock := time.NewTimer(time.Minute)
	clock.Stop()
	defer clock.Stop()
	initial := true
	for ctx.Err() == nil {
		var cmd Command
		manual := true
		if !initial {
			var expiry <-chan time.Time
			if next := usage.NextRateChange(w.state.Recent, w.state.Now()); !next.IsZero() {
				// Coalesce bursts of closely spaced responses.
				clock.Reset(max(250*time.Millisecond, time.Until(next)))
				expiry = clock.C
			} else {
				clock.Stop()
			}
			select {
			case <-ctx.Done():
				return
			case <-expiry:
				w.tick(time.Now())
				continue
			case catalog := <-w.download.done:
				w.finishPrices(ctx, catalog)
				continue
			case cmd = <-w.commands:
				switch cmd.Action {
				case SyncPrices:
					w.startPrices(ctx)
					continue
				case EnablePriceAuto, DisablePriceAuto:
					w.setAuto(ctx, cmd.Action == EnablePriceAuto)
					continue
				}
			case <-w.changes:
				manual = false
			case <-ticker.C:
				manual = false
				w.updateWatches(ctx)
			}
		}
		if manual {
			if err := w.configure(ctx, cmd); err != nil {
				for tool, src := range w.state.Sources {
					src.Busy = false
					w.state.Sources[tool] = src
				}
				if errors.Is(err, index.ErrFolder) {
					w.state.Error = "请选择对应的本地日志目录，不能使用链接或网络共享"
				} else {
					w.state.Error = "无法更新本地索引，请检查目录权限后重试"
				}
				w.emit()
				initial = false
				continue
			}
			initial = false
			if cmd.Action == SetPrice || cmd.Action == ResetPrice {
				// Pricing changes only require the local index, never an extra log scan.
				continue
			}
		}
		if w.syncDue(time.Now()) {
			w.startPrices(ctx)
		}
		w.scan(ctx, manual)
	}
}
