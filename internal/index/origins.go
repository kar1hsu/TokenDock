package index

import (
	"context"
	"database/sql"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

// A later cwd is not a move. Only an explicit relocation can replace the
// first directory in a transcript, including during incremental imports.
func saveOrigin(ctx context.Context, tx *sql.Tx, file string, p *usage.Parser) error {
	o := p.Origin
	if o == nil {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO session_projects
        (tool,file_id,session_id,project_id,project_name,relocated) VALUES(?,?,?,?,?,?)
        ON CONFLICT(tool,file_id,session_id) DO UPDATE SET
        project_id=excluded.project_id,project_name=excluded.project_name,relocated=excluded.relocated
        WHERE excluded.relocated`, p.Tool, file, p.Cursor.Session, o.ID, o.Name, o.Relocated)
	return err
}

// Resolve once per session instead of joining directory hints onto every
// token record. Archive duplicates cannot multiply spend or answers.
// Explicit moves win, then the most recently updated copy.
func (c *reportCache) readOrigins(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT p.tool || '/' || p.session_id,p.project_id,p.project_name,COALESCE(a.title,'')
        FROM session_projects p JOIN files f USING (tool,file_id)
        LEFT JOIN aliases a ON a.id=p.project_id
        ORDER BY p.relocated, f.modified, p.file_id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	c.origins = make(map[string]usage.Project)
	for rows.Next() {
		var session, alias string
		var project usage.Project
		if err := rows.Scan(&session, &project.ID, &project.Name, &alias); err != nil {
			return err
		}
		c.origins[session] = namedProject(project, alias)
	}
	return rows.Err()
}
