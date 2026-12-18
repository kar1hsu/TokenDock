package index

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"path/filepath"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

// Only salted identifiers and the same display label used for a normal cwd
// are kept in the local index. Parentage never supplies a question number.
type workspaceLink struct {
	usage.Project
	root string
}

type workspaceSession struct {
	hasQuestion bool
	first, last string // bounds of known transcript origins, empty if absent
}

// Never let a catalog entry alone introduce a session or override a
// conflicting transcript. Even a short/full pair shares one session key.
func (s *Store) workspaceSessions(ctx context.Context) (map[string]workspaceSession, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT t.session_id, MAX(t.turn_id<>t.session_id),
		COALESCE(MIN(p.project_id),''), COALESCE(MAX(p.project_id),'')
		FROM turn_info t LEFT JOIN session_projects p USING(tool,file_id,session_id)
		WHERE t.tool='antigravity' GROUP BY t.session_id
		HAVING MAX(EXISTS(SELECT 1 FROM events e WHERE e.tool=t.tool AND e.file_id=t.file_id AND e.turn_id=t.turn_id))`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]workspaceSession)
	for rows.Next() {
		var id string
		var session workspaceSession
		if err := rows.Scan(&id, &session.hasQuestion, &session.first, &session.last); err != nil {
			return nil, err
		}
		out[id] = session
	}
	return out, rows.Err()
}

// Look up only IDs already seen in a granted transcript. The optional
// title is independent of workspace validity. Never select summaries.
func (s *Store) workspaceCatalog(ctx context.Context, variant string, keys, titles map[string]string) (map[string]workspaceLink, error) {
	path := filepath.Join(s.home, ".gemini", variant, "conversation_summaries.db")
	info, wal, err := nativeFiles(path, true)
	if err != nil {
		return nil, err
	}
	out := make(map[string]workspaceLink)
	names := make(map[string]string)
	err = readNativeDB(ctx, path, info, wal, func(ctx context.Context, db *sql.DB) error {
		var table, parent, title bool
		if err := db.QueryRowContext(ctx, `SELECT
			EXISTS(SELECT 1 FROM pragma_table_list WHERE schema='main' AND name='conversation_summaries' AND type='table'),
			EXISTS(SELECT 1 FROM pragma_table_info('conversation_summaries') WHERE name='parent_conversation_id'),
			EXISTS(SELECT 1 FROM pragma_table_info('conversation_summaries') WHERE name='title')`).Scan(&table, &parent, &title); err != nil {
			return err
		}
		if !table {
			return ErrFolder
		}
		column := "''"
		if parent {
			column = `CASE WHEN typeof(parent_conversation_id)='text' AND length(CAST(parent_conversation_id AS blob))<=128 THEN parent_conversation_id ELSE '' END`
		}
		label := "''"
		if title {
			label = `CASE WHEN typeof(title)='text' AND length(CAST(title AS blob)) BETWEEN 1 AND 4096 THEN title ELSE '' END`
		}
		// A duplicate key or unsupported workspace encoding isn't evidence.
		query, err := db.PrepareContext(ctx, `SELECT CASE WHEN typeof(workspace_uris)='text'
			AND length(CAST(workspace_uris AS blob)) BETWEEN 2 AND 65536 THEN workspace_uris ELSE '' END,`+column+","+label+`
			FROM main.conversation_summaries WHERE conversation_id=? GROUP BY conversation_id HAVING COUNT(*)=1`)
		if err != nil {
			return err
		}
		defer query.Close()
		for raw, key := range keys {
			var roots, parentID, name string
			err := query.QueryRowContext(ctx, raw).Scan(&roots, &parentID, &name)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			if name = displayTitle(name); name != "" {
				names[key] = name
			}
			project := usage.WorkspaceProject(s.salt, roots)
			if project.ID != "" {
				out[key] = workspaceLink{project, keys[parentID]}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	maps.Copy(titles, names)
	return out, nil
}

// A fork with user questions stays independently selectable. Only follow
// explicit parents within the same client and directory to a known user
// session. Missing parents, cycles and excess nesting never hide a row.
func workspaceRoot(key string, links map[string]workspaceLink, sessions map[string]workspaceSession) string {
	if sessions[key].hasQuestion {
		return ""
	}
	link := links[key]
	parent := link.root
	for depth := 0; depth < 32 && parent != ""; depth++ {
		next, ok := links[parent]
		if !ok || next.ID != link.ID || parent == key {
			return ""
		}
		if sessions[parent].hasQuestion {
			return parent
		}
		parent = next.root
	}
	return ""
}

func (s *Store) storedLinks(ctx context.Context) (map[string]workspaceLink, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT session_id, project_id,project_name,root_session FROM gravity_projects`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]workspaceLink)
	for rows.Next() {
		var id string
		var l workspaceLink
		if err := rows.Scan(&id, &l.ID, &l.Name, &l.root); err != nil {
			return nil, err
		}
		out[id] = l
	}
	return out, rows.Err()
}

// The catalog and transcripts are updated separately. Reconcile even when
// no transcript changed, without replaying or editing an accounting row.
func (s *Store) syncProjects(ctx context.Context, files []candidate, titles map[string]string) (bool, error) {
	sessions, err := s.workspaceSessions(ctx)
	if err != nil {
		return false, err
	}
	prev, err := s.storedLinks(ctx)
	if err != nil {
		return false, err
	}
	next := maps.Clone(prev)
	clients := make(map[string]map[string]string)
	for _, item := range files {
		if _, ok := sessions[item.session]; !ok {
			continue
		}
		raw := s.nativeSession(item)
		if raw == "" {
			continue
		}
		variant := item.root.Variant
		if clients[variant] == nil {
			clients[variant] = make(map[string]string)
		}
		clients[variant][raw] = item.session
	}
	for variant, keys := range clients {
		found, err := s.workspaceCatalog(ctx, variant, keys, titles)
		if err != nil {
			if ctx.Err() != nil {
				return false, ctx.Err()
			}
			continue // optional lookup is busy or unsupported, keep last good links
		}
		for _, key := range keys {
			delete(next, key)
		}
		maps.Copy(next, found)
	}
	for key, link := range next {
		session, ok := sessions[key]
		if !ok || session.first != "" && (session.first != link.ID || session.last != link.ID) {
			delete(next, key)
		}
	}
	resolved := make(map[string]workspaceLink, len(next))
	for id, link := range next {
		link.root = workspaceRoot(id, next, sessions)
		resolved[id] = link
	}
	if maps.Equal(prev, resolved) {
		return false, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	for key, l := range prev {
		if resolved[key] != l {
			if _, err := tx.ExecContext(ctx, `DELETE FROM gravity_projects WHERE session_id=?`, key); err != nil {
				return false, err
			}
		}
	}
	for key, l := range resolved {
		if prev[key] != l {
			if _, err := tx.ExecContext(ctx, `INSERT INTO gravity_projects(session_id,tool,project_id,project_name,root_session)
				VALUES(?,'antigravity',?,?,?)`, key, l.ID, l.Name, l.root); err != nil {
				return false, err
			}
		}
	}
	return true, tx.Commit()
}
