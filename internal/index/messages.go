package index

import (
	"context"
	"database/sql"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

// A turn often spans multiple writes. An early marker may be repeated
// and a later completion must not overwrite the original start time.
const putTurn = `INSERT INTO turn_info(tool,file_id,turn_id,session_id,started,finished,duration)
    VALUES(?,?,?,?,?,?,?)
    ON CONFLICT(tool,file_id,turn_id) DO UPDATE SET
    started=CASE WHEN turn_info.started=0 THEN excluded.started WHEN excluded.started=0 THEN turn_info.started
                 ELSE MIN(turn_info.started,excluded.started) END,
    finished=MAX(turn_info.finished,excluded.finished),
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
