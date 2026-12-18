package monitor

import (
	"context"
	"time"

	"github.com/kar1hsu/TokenDock/internal/index"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

type PriceStatus struct {
	index.PriceSync
	Busy, Failed bool
}

type download struct {
	fetch  func(context.Context) (usage.Catalog, error)
	cancel context.CancelFunc
	done   <-chan usage.Catalog
	retry  time.Time
}

func (w *Worker) syncDue(now time.Time) bool {
	s := w.state.PriceStatus
	return s.Automatic && !s.Busy && !now.Before(w.download.retry) &&
		(s.Updated == 0 || s.Updated > now.Unix() || now.Sub(time.Unix(s.Updated, 0)) >= 24*time.Hour)
}

// The network task only returns parsed tariffs. All writes, report rebuilds
// and UI notifications stay on the worker. Never block indexing on the network.
func (w *Worker) startPrices(ctx context.Context) {
	if w.download.done != nil {
		return
	}
	job, cancel := context.WithCancel(ctx)
	done := make(chan usage.Catalog, 1)
	w.download.cancel, w.download.done = cancel, done
	w.state.PriceStatus.Busy, w.state.PriceStatus.Failed = true, false
	w.emit()
	fetch := w.download.fetch
	w.watching.Go(func() {
		defer cancel()
		catalog, err := fetch(job)
		if err != nil {
			catalog = nil
		}
		done <- catalog
	})
}

func (w *Worker) stopPrices() {
	if w.download.cancel != nil {
		w.download.cancel()
		w.download.cancel = nil
		w.download.done = nil // ignore a canceled response, even if already queued
	}
	w.state.PriceStatus.Busy = false
}

func (w *Worker) setAuto(ctx context.Context, on bool) {
	if err := w.db.SetPriceAuto(ctx, on); err != nil {
		w.state.Error = "无法保存自动同步设置"
		w.emit()
		return
	}
	w.state.Error = ""
	w.state.PriceStatus.Automatic = on
	if !on {
		w.stopPrices()
	}
	if w.syncDue(time.Now()) {
		w.startPrices(ctx)
	} else {
		w.emit()
	}
}

func (w *Worker) finishPrices(ctx context.Context, catalog usage.Catalog) {
	w.stopPrices()
	now := time.Now()
	status := &w.state.PriceStatus
	if len(catalog) == 0 || w.db.ReplaceCatalog(ctx, catalog, now) != nil {
		status.Failed = true
		w.download.retry = now.Add(time.Hour)
	} else {
		status.Updated = now.Unix()
		status.Failed = false
		w.download.retry = time.Time{}
		if !w.state.Regrouping() && w.load(ctx) != nil {
			w.state.Error = "价表已保存，请刷新本机统计"
		}
	}
	w.emit()
}
