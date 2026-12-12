package index

import (
	"context"
	"time"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

// Choose one copy before grouping by session, turn or local date. Replayed
// rollouts, compressed archives and legacy snapshots must agree in every view.
const samples = `WITH eligible AS (
    SELECT e.*,ROW_NUMBER() OVER (PARTITION BY tool,event_id
       ORDER BY rank DESC, at DESC, output DESC, file_id) AS winner
    FROM events e WHERE legacy=0 OR NOT EXISTS(SELECT 1 FROM events m
       WHERE m.tool='codex' AND m.legacy=0 AND m.turn_id=e.turn_id)
), messages AS (
    SELECT m.*,ROW_NUMBER() OVER (PARTITION BY tool,message_id ORDER BY at DESC,
        (project_id<>'') DESC,(model<>'') DESC,file_id) AS winner
    FROM message_times m
)
SELECT e.at,e.tool,e.model,e.project_id,e.project_name,COALESCE(a.title,''),
       e.input,e.output,e.cache_read,e.cache_write,e.reasoning,e.missing,e.partial,COALESCE(g.elapsed_ms,0),0,
       s.enabled,COALESCE(t.session_id,''),e.turn_id,COALESCE(t.started,0),COALESCE(t.finished,0),COALESCE(t.duration,0)
FROM eligible e
JOIN sources s ON s.tool=e.tool
LEFT JOIN aliases a ON a.id=e.project_id
LEFT JOIN turn_info t ON (t.tool,t.file_id,t.turn_id)=(e.tool,e.file_id,e.turn_id)
LEFT JOIN generation_times g ON (g.tool,g.file_id,g.event_id)=(e.tool,e.file_id,e.event_id)
    AND NOT EXISTS(SELECT 1 FROM message_times m WHERE m.turn_id=e.turn_id AND m.turn_id<>'')
WHERE e.winner=1
UNION ALL
SELECT m.at,m.tool,m.model,m.project_id,m.project_name,COALESCE(a.title,''),
       0,0,0,0,0,0,0,m.elapsed_ms,m.content_tokens,
       s.enabled,COALESCE(t.session_id,''),m.turn_id,COALESCE(t.started,0),COALESCE(t.finished,0),COALESCE(t.duration,0)
FROM messages m
JOIN sources s ON s.tool=m.tool AND s.enabled=1
LEFT JOIN turn_info t ON (t.tool,t.file_id,t.turn_id)=(m.tool,m.file_id,m.turn_id)
LEFT JOIN aliases a ON a.id=m.project_id
WHERE m.winner=1 ORDER BY 1`

func namedProject(project usage.Project, alias string) usage.Project {
	if alias != "" {
		return usage.Project{ID: "alias/" + alias, Name: alias}
	}
	if project.ID == "" {
		project.ID = "unknown"
	}
	if project.Name == "" {
		project.Name = "未归属项目"
	}
	return project
}

type Reports struct {
	Activity *usage.Activity
	Recent   []usage.Sample
	Rows     []usage.Bucket
}

// Reports streams a single consistent result. Session totals include all
// available answers. Only the separate trend views have time boundaries.
func (s *Store) Reports(ctx context.Context, now time.Time) (Reports, error) {
	rows, err := s.db.QueryContext(ctx, samples)
	if err != nil {
		return Reports{}, err
	}
	defer rows.Close()
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	from, to := midnight.AddDate(0, 0, -29).UnixMilli(), midnight.AddDate(0, 0, 1).UnixMilli()
	recent := now.Add(-usage.RateHistory).UnixMilli()
	type key struct {
		tool       usage.Tool
		project    usage.Project
		model, day string
		hour       int
	}
	indices := make(map[key]int)
	var out Reports
	var activity usage.ActivityBuilder
	for rows.Next() {
		var v usage.Sample
		var alias, session string
		var clock usage.Boundary
		var enabled bool
		if err := rows.Scan(&v.At, &v.Tool, &v.Model, &v.Project.ID, &v.Project.Name, &alias,
			&v.Input, &v.Output, &v.Read, &v.Write, &v.Reason, &v.Missing, &v.Partial, &v.GenerationMS, &v.MessageTokens,
			&enabled, &session, &clock.Turn, &clock.Start, &clock.End, &clock.Duration); err != nil {
			return Reports{}, err
		}
		v.Project = namedProject(v.Project, alias)
		if v.Model == "" {
			v.Model = "未知模型"
		}
		if enabled {
			activity.Add(session, clock, v)
			if v.At > recent && v.At <= now.UnixMilli() {
				out.Recent = append(out.Recent, v)
			}
		}
		if v.MessageTokens > 0 || v.At < from || v.At >= to {
			continue
		}
		t := time.UnixMilli(v.At).In(now.Location())
		k := key{v.Tool, v.Project, v.Model, t.Format(time.DateOnly), t.Hour()}
		if i, ok := indices[k]; ok {
			b := &out.Rows[i]
			b.Counts = b.Counts.Plus(v.Counts)
			b.Partial = b.Partial || v.Partial
		} else {
			indices[k] = len(out.Rows)
			out.Rows = append(out.Rows, usage.Bucket{Tool: v.Tool, Project: v.Project, Model: v.Model, Day: k.day, Hour: k.hour, Counts: v.Counts, Partial: v.Partial})
		}
	}
	if err := rows.Err(); err != nil {
		return Reports{}, err
	}
	out.Activity = activity.Build()
	return out, nil
}

func (s *Store) Recent(ctx context.Context, now time.Time) ([]usage.Sample, error) {
	result, err := s.Reports(ctx, now)
	return result.Recent, err
}

func (s *Store) Buckets(ctx context.Context, now time.Time) ([]usage.Bucket, error) {
	result, err := s.Reports(ctx, now)
	return result.Rows, err
}
