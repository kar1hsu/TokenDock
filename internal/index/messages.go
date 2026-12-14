package index

import (
	"context"
	"database/sql"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

// A turn often spans multiple writes. An early marker may be repeated
// and a later completion must not overwrite the original start time.
const putTurn = `INSERT INTO turn_info(tool,file_id,turn_id,session_id,started,finished,duration,first_ms)
    VALUES(?,?,?,?,?,?,?,?)
    ON CONFLICT(tool,file_id,turn_id) DO UPDATE SET
    started=CASE WHEN turn_info.started=0 THEN excluded.started WHEN excluded.started=0 THEN turn_info.started
                 ELSE MIN(turn_info.started,excluded.started) END,
    finished=MAX(turn_info.finished,excluded.finished),
    first_ms=CASE WHEN excluded.finished>0 AND excluded.finished>=turn_info.finished
                  THEN excluded.first_ms ELSE turn_info.first_ms END,
    duration=CASE WHEN excluded.duration>0 AND excluded.finished>=turn_info.finished
                  THEN excluded.duration ELSE turn_info.duration END`

// Empty means the root turn has not arrived. Conflicting links become
// NULL and stay unassigned until the file is replaced. putTurn always
// runs first so the incremental report also replays late links.
const putLink = `INSERT INTO turn_links(tool,file_id,turn_id,root_session,root_turn)
    VALUES('codex',?,?,?,?)
    ON CONFLICT(tool,file_id,turn_id) DO UPDATE SET
    root_turn=CASE WHEN turn_links.root_turn='' THEN excluded.root_turn ELSE NULL END
    WHERE excluded.root_turn<>'' AND turn_links.root_turn<>excluded.root_turn`

func saveMessage(ctx context.Context, tx *sql.Tx, fileID string, m *usage.MessageTiming) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO message_times
		(tool,file_id,message_id,turn_id,at,elapsed_ms,content_tokens,model,project_id,project_name)
		VALUES('codex',?,?,?,?,?,?,?,?,?)
		ON CONFLICT(tool,file_id,message_id) DO UPDATE SET
			turn_id=excluded.turn_id,at=excluded.at,elapsed_ms=excluded.elapsed_ms,content_tokens=excluded.content_tokens,
			model=excluded.model,project_id=excluded.project_id,project_name=excluded.project_name
		WHERE excluded.at>=message_times.at`, fileID, m.ID, m.Turn, m.At, m.Millis, m.Tokens, m.Model, m.Project.ID, m.Project.Name)
	return err
}

// A non-planner correction can supersede a response at the same ordinal.
// Invalidate the old link immediately, even if the native DB is busy.
func savePlannerStep(ctx context.Context, tx *sql.Tx, file string, e *usage.Event, step *usage.PlannerStep) error {
	if step == nil {
		_, err := tx.ExecContext(ctx, `DELETE FROM gravity_steps WHERE tool='antigravity' AND file_id=? AND event_id=?`, file, e.ID)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM generation_times WHERE tool='antigravity' AND file_id=? AND event_id=?`, file, e.ID)
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO gravity_steps(tool,file_id,event_id,ordinal,raw_input)
		VALUES('antigravity',?,?,?,?)`, file, e.ID, step.Index, step.Input)
	return err
}

// On a stable file, retain every accounting row, alias and previous clock.
// A repeated / superseded block may only supply timing for its exact winner.
func backfillClock(ctx context.Context, tx *sql.Tx, file string, p *usage.Parser, e *usage.Event) error {
	if b := p.Boundary; b != nil && b.FirstMS > 0 {
		_, err := tx.ExecContext(ctx, `UPDATE turn_info SET first_ms=? WHERE tool=? AND file_id=? AND turn_id=? AND finished=?`,
			b.FirstMS, p.Tool, file, b.Turn, b.End)
		return err
	}
	if e == nil {
		return nil
	}
	if p.Tool == usage.Gravity {
		var matches bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM events WHERE tool=? AND file_id=? AND event_id=?
			AND at=? AND input=? AND output=? AND rank=? AND cache_read=? AND model=?)`,
			p.Tool, file, e.ID, e.At, e.Input, e.Output, e.Rank, e.Read, e.Model).Scan(&matches); err != nil || !matches {
			return err
		}
		return savePlannerStep(ctx, tx, file, e, p.Step)
	}
	if c := p.Timing; c != nil {
		_, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO generation_times(tool,file_id,event_id,elapsed_ms,clock,first_ms)
			SELECT tool,file_id,event_id,?,?,? FROM events WHERE tool=? AND file_id=? AND event_id=?
			AND at=? AND input=? AND output=? AND rank=? AND cache_read=? AND model=?`,
			c.Millis, c.Clock, c.FirstMS, p.Tool, file, e.ID, e.At, e.Input, e.Output, e.Rank, e.Read, e.Model)
		return err
	}
	return nil
}
