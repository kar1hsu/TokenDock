package index

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

func readPrices(ctx context.Context, tx *sql.Tx) (usage.PriceBook, error) {
	var book usage.PriceBook
	var data string
	if err := tx.QueryRowContext(ctx, "SELECT catalog FROM price_sync WHERE id=1").Scan(&data); err != nil {
		return book, err
	}
	if err := json.Unmarshal([]byte(data), &book.Synced); err != nil {
		return book, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT model,input,output,cache_read,cache_write FROM model_prices`)
	if err != nil {
		return book, err
	}
	defer rows.Close()
	book.Manual = make(map[string]usage.Prices)
	for rows.Next() {
		var name string
		var p usage.Prices
		if err := rows.Scan(&name, &p.Input, &p.Output, &p.Read, &p.Write); err != nil {
			return book, err
		}
		if usage.EditableModel(name) && p.Valid() {
			book.Manual[name] = p
		}
	}
	return book, rows.Err()
}

// SetPrice only changes local configuration. Rebuild all derived costs from
// the same deduplicated events on the next report, including historical ones.
func (s *Store) SetPrice(ctx context.Context, model string, p *usage.Prices) error {
	model = strings.ToLower(strings.TrimSpace(model))
	if !usage.EditableModel(model) || p != nil && !p.Valid() {
		return errors.New("invalid price or model")
	}
	s.reportMu.Lock()
	defer s.reportMu.Unlock()
	var err error
	if p == nil {
		_, err = s.db.ExecContext(ctx, "DELETE FROM model_prices WHERE model=?", model)
	} else {
		_, err = s.db.ExecContext(ctx, `INSERT OR REPLACE INTO model_prices(model,input,output,cache_read,cache_write)
			VALUES(?,?,?,?,?)`, model, p.Input, p.Output, p.Read, p.Write)
	}
	if err == nil {
		s.reports = nil
	}
	return err
}

// PriceSync stores only the user's preference and the last successful refresh.
type PriceSync struct {
	Automatic bool
	Updated   int64
}

func (s *Store) PriceSync(ctx context.Context) (PriceSync, error) {
	var state PriceSync
	err := s.db.QueryRowContext(ctx, "SELECT automatic,updated FROM price_sync WHERE id=1").Scan(&state.Automatic, &state.Updated)
	return state, err
}

func (s *Store) SetPriceAuto(ctx context.Context, enabled bool) error {
	_, err := s.db.ExecContext(ctx, "UPDATE price_sync SET automatic=? WHERE id=1", enabled)
	return err
}

// ReplaceCatalog atomically stores only validated prices and their timestamp.
// The downloaded document never goes into the local index. Leave local
// overrides intact and avoid replaying events for an unchanged catalog.
func (s *Store) ReplaceCatalog(ctx context.Context, rates usage.Catalog, now time.Time) error {
	if len(rates) == 0 {
		return errors.New("empty catalog")
	}
	for name, price := range rates {
		if !usage.EditableModel(name) || !price.Valid() {
			return errors.New("invalid catalog")
		}
	}
	data, err := json.Marshal(rates)
	if err != nil {
		return err
	}
	s.reportMu.Lock()
	defer s.reportMu.Unlock()
	var old string
	if err = s.db.QueryRowContext(ctx, "SELECT catalog FROM price_sync WHERE id=1").Scan(&old); err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, "UPDATE price_sync SET updated=?,catalog=? WHERE id=1", now.Unix(), string(data))
	if err == nil && old != string(data) {
		s.reports = nil
	}
	return err
}
