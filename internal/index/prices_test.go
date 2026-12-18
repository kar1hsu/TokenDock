package index

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

func TestFastMigrationAndPriceOverrides(t *testing.T) {
	s, home := setup(t)
	ctx := t.Context()
	const id = "gpt-6.3-astra"
	check(t, s.Enable(ctx, usage.Codex, ""))
	hdr := ctxLine + `{"type":"event_msg","payload":{"type":"thread_settings_applied","thread_settings":{"model":"gpt-6.3-astra","service_tier":"priority"}}}` + "\n"
	line := strings.Replace(record, "2026-12-11T16:00:00Z", now.UTC().Format(time.RFC3339), 1) + "\n"
	path := save(t, home, ".codex/sessions/rollout-priority.jsonl", hdr+line)
	scan(t, s, usage.Codex)
	assertCosts := func(db *Store, amount int64, fast, custom int) Reports {
		t.Helper()
		got, err := db.Reports(ctx, now)
		check(t, err)
		f := usage.Filter{Days: usage.Today}
		hist := f.Report(got.Rows, now)
		for _, c := range []usage.Estimate{hist.Cost, hist.ByModel[id].Cost, got.Activity.Total.Cost, f.Rates(got.Recent, now).Current().Cost} {
			if c.NanoUSD() != amount || c.Fast != fast || c.Custom != custom || c.Unpriced != 0 || hist.Total() != int64(c.Priced)*120 {
				t.Fatalf("want %d (%d Fast, %d custom), got %+v, volume %d", amount, fast, custom, c, hist.Total())
			}
		}
		return got
	}
	const standard = 1_068_000
	assertCosts(s, 2*standard, 1, 0)
	_, err := s.db.Exec(`UPDATE files SET version=6 WHERE tool='codex'; UPDATE events SET model='gpt-5'; ALTER TABLE events DROP COLUMN fast; DROP TABLE model_prices;`)
	check(t, err)
	check(t, s.Close())
	reopen := func() *Store {
		db, err := Open(filepath.Join(home, "local # data"), home)
		check(t, err)
		t.Cleanup(func() { db.Close() })
		return db
	}
	db := reopen()
	before, err := db.Reports(ctx, now)
	check(t, err)
	if before.Activity.Total.Total() != 120 || before.Activity.Total.Cost.Fast != 0 || before.Rows[0].Model != "gpt-5" {
		t.Fatal("pre-upgrade counts or model changed")
	}
	_, err = db.db.Exec(`CREATE TEMP TRIGGER keep_counts BEFORE UPDATE OF input,output ON events BEGIN SELECT RAISE(ABORT,'changed counts'); END;
	CREATE TEMP TRIGGER keep_rows BEFORE DELETE ON events BEGIN SELECT RAISE(ABORT,'lost usage'); END;`)
	check(t, err)
	scan(t, db, usage.Codex)
	assertCosts(db, 2*standard, 1, 0)
	appendText(t, path, strings.Replace(line, "response-raw-id", "second", 1)+`{"type":"turn_context","payload":{"service_tier":null}}`+"\n"+strings.Replace(line, "response-raw-id", "third", 1))
	scan(t, db, usage.Codex)
	old := assertCosts(db, 5*standard, 2, 0)
	p := usage.Prices{Input: 1000, Output: 5000, Read: 100, Write: 1250}
	if db.SetPrice(ctx, "openai/codex-auto-review", &p) == nil || db.SetPrice(ctx, id, &usage.Prices{Input: -1}) == nil {
		t.Fatal("invalid price accepted")
	}
	check(t, db.SetPrice(ctx, strings.ToUpper(id), &p))
	const local = 30*1000 + 20*5000 + 70*100
	result := assertCosts(db, 5*local, 2, 3)
	if result.Prices.Manual[id] != p || len(old.Prices.Manual) != 0 || old.Activity.Total.Cost.NanoUSD() != 5*standard {
		t.Fatal("price wrote through to previous snapshot")
	}
	check(t, db.Close())
	db = reopen()
	assertCosts(db, 5*local, 2, 3)
	check(t, db.SetPrice(ctx, id, nil))
	assertCosts(db, 5*standard, 2, 0)
}

func TestSyncedPricePersistenceAndRecalculation(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	const id = "gpt-6.3-astra"
	check(t, s.Enable(ctx, usage.Codex, ""))
	line := strings.Replace(record, "2026-12-11T16:00:00Z", now.UTC().Format(time.RFC3339), 1)
	save(t, home, ".codex/sessions/rollout-price.jsonl", ctxLine+line+"\n")
	scan(t, s, usage.Codex)
	_, err := s.db.Exec(`UPDATE events SET model='gpt-6.3-astra',fast=1`)
	check(t, err)
	get := func(s *Store, expected int64) Reports {
		t.Helper()
		got, err := s.Reports(ctx, now)
		check(t, err)
		f := usage.Filter{Days: usage.Today}
		r := f.Report(got.Rows, now)
		if r.Total() != 120 || r.Cost.NanoUSD() != expected || got.Activity.Total.Cost != r.Cost || f.Rates(got.Recent, now).Current().Cost != r.Cost {
			t.Fatal("report mismatch", r.Cost, expected)
		}
		return got
	}
	old := get(s, 2*1_068_000)
	catalog := usage.Catalog{id: {Prices: usage.Prices{Input: 1000, Read: 100, Output: 2000}, Threshold: 99, Long: usage.Prices{Input: 3000, Read: 250, Output: 5000}}}
	check(t, s.ReplaceCatalog(ctx, catalog, now))
	const synced = 2 * (30*3000 + 70*250 + 20*5000)
	fresh := get(s, synced)
	if old.Activity.Total.Cost.Synced != 0 || fresh.Activity.Total.Cost.Synced != 1 || fresh.Activity.Total.Cost.Fast != 1 {
		t.Fatal("wrong attribution")
	}
	check(t, s.SetPrice(ctx, id, &usage.Prices{}))
	get(s, 0)
	check(t, s.SetPrice(ctx, id, nil))
	get(s, synced)
	check(t, s.SetPriceAuto(ctx, true))
	if s.ReplaceCatalog(ctx, usage.Catalog{id: {}}, now.Add(time.Hour)) == nil {
		t.Fatal("accepted empty rate")
	}
	check(t, s.Close())
	reopened, err := Open(filepath.Join(home, "local # data"), home)
	check(t, err)
	defer reopened.Close()
	state, err := reopened.PriceSync(ctx)
	check(t, err)
	if !state.Automatic || state.Updated != now.Unix() {
		t.Fatal(state)
	}
	get(reopened, synced)
}
