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
	if result.Prices[id] != p || len(old.Prices) != 0 || old.Activity.Total.Cost.NanoUSD() != 5*standard {
		t.Fatal("price wrote through to previous snapshot")
	}
	check(t, db.Close())
	db = reopen()
	assertCosts(db, 5*local, 2, 3)
	check(t, db.SetPrice(ctx, id, nil))
	assertCosts(db, 5*standard, 2, 0)
}
