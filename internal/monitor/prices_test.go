package monitor

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/kar1hsu/TokenDock/internal/index"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

func TestPriceSchedule(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	var w Worker
	if w.syncDue(now) {
		t.Fatal("network enabled by default")
	}
	s := &w.state.PriceStatus
	s.Automatic = true
	if !w.syncDue(now) {
		t.Fatal("no first refresh")
	}
	s.Updated = now.Unix()
	if w.syncDue(now.Add(24*time.Hour-time.Second)) || !w.syncDue(now.Add(24*time.Hour)) {
		t.Fatal("daily cadence")
	}
	s.Busy = true
	if w.syncDue(now.Add(25 * time.Hour)) {
		t.Fatal("duplicate refresh")
	}
	s.Busy = false
	w.download.retry = now.Add(25 * time.Hour)
	if w.syncDue(now.Add(24*time.Hour)) || !w.syncDue(now.Add(25*time.Hour)) {
		t.Fatal("failure backoff")
	}
}

func TestPriceSyncWorker(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	db, err := index.Open(filepath.Join(home, "data"), home)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithCancel(t.Context())
	updates := make(chan *Snapshot, 64)
	w := New(db, nil, func(s *Snapshot) { updates <- s })
	started := make(chan context.Context, 8)
	reply := make(chan usage.Catalog)
	w.download.fetch = func(ctx context.Context) (usage.Catalog, error) {
		started <- ctx
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case v := <-reply:
			if v == nil {
				return nil, errors.New("offline")
			}
			return v, nil
		}
	}
	done := make(chan struct{})
	go func() { defer close(done); w.Run(ctx) }()
	deadline := time.After(5 * time.Second)
	defer func() { cancel(); <-done }()
	next := func(match func(*Snapshot) bool) *Snapshot {
		t.Helper()
		for {
			select {
			case s := <-updates:
				if s.Error != "" {
					t.Fatal(s.Error)
				}
				if match(s) {
					return s
				}
			case <-deadline:
				t.Fatal("worker timeout")
			}
		}
	}
	request := func() context.Context {
		t.Helper()
		select {
		case job := <-started:
			return job
		case <-deadline:
			t.Fatal("no download")
			return nil
		}
	}
	send := func(data usage.Catalog) {
		t.Helper()
		select {
		case reply <- data:
		case <-deadline:
			t.Fatal("download not running")
		}
	}
	next(func(s *Snapshot) bool { return !s.Time.IsZero() })
	const name = "gpt-5"
	local := usage.Prices{Input: 777, Output: 1234}
	rates := usage.Catalog{name: {Prices: usage.Prices{Input: 9000, Output: 17000}}}
	w.Submit(Command{Action: EnablePriceAuto})
	request()
	next(func(s *Snapshot) bool { return s.PriceStatus.Automatic && s.PriceStatus.Busy })
	w.Submit(Command{Action: SyncPrices})
	w.Submit(Command{Action: SetPrice, Model: name, Price: local})
	next(func(s *Snapshot) bool { return s.Prices.Manual[name] == local && s.PriceStatus.Busy })
	if len(started) != 0 {
		t.Fatal("started a second download")
	}
	send(rates)
	first := next(func(s *Snapshot) bool { return s.PriceStatus.Updated > 0 && !s.PriceStatus.Busy })
	if first.Prices.Lookup(name).Prices != local || first.Prices.Synced[name] != rates[name] {
		t.Fatal("manual price lost")
	}
	w.Submit(Command{Action: ResetPrice, Model: name})
	next(func(s *Snapshot) bool { return s.Prices.Lookup(name).Synced })
	w.Submit(Command{Action: SyncPrices})
	request()
	send(nil)
	fail := next(func(s *Snapshot) bool { return s.PriceStatus.Failed })
	if fail.PriceStatus.Updated != first.PriceStatus.Updated || fail.Prices.Synced[name] != rates[name] {
		t.Fatal("lost last good snapshot")
	}
	w.Submit(Command{Action: SyncPrices})
	job := request()
	w.Submit(Command{Action: DisablePriceAuto})
	next(func(s *Snapshot) bool { return !s.PriceStatus.Automatic && !s.PriceStatus.Busy })
	select {
	case <-job.Done():
	case <-deadline:
		t.Fatal("disable did not cancel download")
	}
	w.Submit(Command{Action: SyncPrices})
	request()
	send(rates)
	next(func(s *Snapshot) bool {
		return !s.PriceStatus.Busy && !s.PriceStatus.Failed && !s.PriceStatus.Automatic
	})
	s, err := db.PriceSync(ctx)
	if err != nil || s.Automatic || s.Updated == 0 {
		t.Fatal(s, err)
	}
}
