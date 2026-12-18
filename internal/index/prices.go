package index

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

func readPrices(ctx context.Context, tx *sql.Tx) (usage.PriceBook, error) {
	rows, err := tx.QueryContext(ctx, `SELECT model,input,output,cache_read,cache_write FROM model_prices`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	book := make(usage.PriceBook)
	for rows.Next() {
		var name string
		var p usage.Prices
		if err := rows.Scan(&name, &p.Input, &p.Output, &p.Read, &p.Write); err != nil {
			return nil, err
		}
		if usage.EditableModel(name) && p.Valid() {
			book[name] = p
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
