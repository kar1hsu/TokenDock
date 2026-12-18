package index

import (
	"context"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

// Both options start enabled for a new default source. Pausing preserves
// them, while custom sources always stay confined to the chosen folder.
func (s *Store) SetNativeTiming(ctx context.Context, on bool) error {
	return s.setGravityAccess(ctx, on, false)
}

// Workspace grouping can be disabled independently of response timing.
func (s *Store) SetProjectLinks(ctx context.Context, on bool) error {
	return s.setGravityAccess(ctx, on, true)
}

func (s *Store) setGravityAccess(ctx context.Context, on, projects bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if on {
		var allowed bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sources WHERE tool='antigravity' AND enabled=1 AND folder='')`).Scan(&allowed); err != nil {
			return err
		}
		if !allowed {
			return ErrFolder
		}
		grant := `INSERT OR IGNORE INTO native_sources VALUES('antigravity')`
		if projects {
			grant = `INSERT OR IGNORE INTO workspace_sources VALUES('antigravity')`
		}
		if _, err := tx.ExecContext(ctx, grant); err != nil {
			return err
		}
	} else if projects {
		// Keep user aliases for when the same directory is linked again.
		if _, err = tx.ExecContext(ctx, `DELETE FROM workspace_sources WHERE tool='antigravity'`); err != nil {
			return err
		}
	} else {
		if _, err = tx.ExecContext(ctx, `DELETE FROM native_sources WHERE tool='antigravity';
			DELETE FROM generation_times WHERE tool='antigravity'`); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE files SET version=? WHERE tool='antigravity' AND version=?`,
			groupingVersion(usage.Gravity), parserVersion(usage.Gravity, true)); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if !on {
		s.reportMu.Lock()
		if projects {
			delete(s.titles, usage.Gravity)
		}
		s.reports = nil
		s.reportMu.Unlock()
		_, err = s.db.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	}
	return err
}

func (s *Store) plannerResponses(ctx context.Context, file string) ([]plannerResponse, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT e.event_id,p.ordinal,e.at,p.raw_input,e.output,e.cache_read,e.missing
		FROM gravity_steps p JOIN events e USING(tool,file_id,event_id)
		WHERE p.tool='antigravity' AND p.file_id=? ORDER BY p.ordinal`, file)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []plannerResponse
	for rows.Next() {
		var p plannerResponse
		var missing usage.Missing
		if err = rows.Scan(&p.id, &p.step, &p.at, &p.input, &p.output, &p.read, &missing); err != nil {
			return nil, err
		}
		p.hasRead = missing&usage.NoRead == 0
		out = append(out, p)
	}
	return out, rows.Err()
}

// Either side can be flushed first. A changed native file updates just
// timing rows, without replaying the transcript or touching its cursor.
func (s *Store) syncNative(ctx context.Context, item candidate, prior dbStamp) (bool, error) {
	if prior.size < 0 {
		return false, nil
	}
	path := s.nativePath(item)
	info, err := nativeStat(path)
	if err != nil || stamp(info) == prior {
		return false, nil
	}
	steps, err := s.plannerResponses(ctx, item.id)
	if err != nil {
		return false, err
	}
	next := stamp(info)
	var clocks []usage.Timing
	if len(steps) > 0 {
		clocks, err = nativeClocks(ctx, path, info, steps)
		if err != nil {
			// Busy, unreadable or unsupported: keep the last good sample.
			// Native timing is optional and never an accounting warning.
			return false, ctx.Err()
		}
	} else {
		next = dbStamp{size: -1}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `DELETE FROM generation_times WHERE tool='antigravity' AND file_id=?`, item.id)
	if err != nil {
		return false, err
	}
	removed, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	for _, clock := range clocks {
		if _, err = tx.ExecContext(ctx, putTiming, usage.Gravity, item.id, clock.EventID, clock.Millis, clock.Clock, clock.FirstMS); err != nil {
			return false, err
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT OR REPLACE INTO gravity_sync(tool,file_id,size,modified) VALUES('antigravity',?,?,?)`, item.id, next.size, next.modified); err != nil {
		return false, err
	}
	return removed > 0 || len(clocks) > 0, tx.Commit()
}
