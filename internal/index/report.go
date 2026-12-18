package index

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
	"strings"
	"time"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

// Choose one copy before grouping by session, turn or local date. Replayed
// rollouts, compressed archives and legacy snapshots must agree in every view.
// Resolve timing independently, but only across exact copies of the
// winning response. Prefer a timed output to a whole turn (clock 0) or
// an elapsed request. A richer copy must never change token ownership.
// The hashed turn includes its physical thread. Link evidence can come
// from a different copy than the winning response. Conflicting root turn
// IDs leave the spend on its session only.
const samples = `WITH eligible AS (
    SELECT e.*,t.session_id,t.started,t.finished,t.duration,t.first_ms,
       ROW_NUMBER() OVER (PARTITION BY e.tool,e.event_id ORDER BY e.rank DESC,e.at DESC,e.output DESC,
         (t.turn_id<>t.session_id) DESC,(t.finished>0) DESC,(t.started>0) DESC,e.file_id) AS winner
    FROM events e
    LEFT JOIN turn_info t ON (t.tool,t.file_id,t.turn_id)=(e.tool,e.file_id,e.turn_id)
    WHERE /* changed usage */ (legacy=0 OR NOT EXISTS(SELECT 1 FROM events m
       WHERE m.tool='codex' AND m.legacy=0 AND m.turn_id=e.turn_id))
), messages AS (
    SELECT m.*,t.session_id,t.started,t.finished,t.duration,t.first_ms,
       ROW_NUMBER() OVER (PARTITION BY m.tool,m.message_id ORDER BY m.at DESC,
        (t.turn_id<>t.session_id) DESC,(t.finished>0) DESC,(t.started>0) DESC,
        (m.project_id<>'') DESC,(m.model<>'') DESC,m.file_id) AS winner
    FROM message_times m
    LEFT JOIN turn_info t ON (t.tool,t.file_id,t.turn_id)=(m.tool,m.file_id,m.turn_id)
    /* changed messages */
), links AS (
    SELECT turn_id,
        CASE WHEN MIN(root_session)=MAX(root_session) THEN MIN(root_session) ELSE '' END AS root_session,
        CASE WHEN COUNT(root_turn)=COUNT(*) AND MIN(NULLIF(root_turn,''))=MAX(root_turn)
             THEN MAX(root_turn) ELSE '' END AS root_turn
    FROM turn_links /* changed links */
    GROUP BY turn_id
)
SELECT e.at,e.tool,e.model,COALESCE(NULLIF(e.project_id,''),p.project_id,''),
       CASE WHEN e.project_id='' THEN COALESCE(p.project_name,'') ELSE e.project_name END,COALESCE(a.title,''),
       e.input,e.output,e.cache_read,e.cache_write,e.reasoning,e.missing,e.partial,COALESCE(g.elapsed_ms,0),0,
       s.enabled,COALESCE(e.session_id,''),e.turn_id,COALESCE(e.started,0),COALESCE(e.finished,0),COALESCE(e.duration,0),
       CASE WHEN l.root_session='' THEN e.session_id ELSE COALESCE(l.root_session,p.root_session,'') END,COALESCE(l.root_turn,''),
       COALESCE(g.clock,0),COALESCE(g.first_ms,0),COALESCE(e.first_ms,0),e.fast
FROM eligible e
JOIN sources s ON s.tool=e.tool
LEFT JOIN links l ON e.tool='codex' AND l.turn_id=e.turn_id
LEFT JOIN gravity_projects p ON e.tool='antigravity' AND p.session_id=e.session_id
LEFT JOIN aliases a ON a.id=COALESCE(NULLIF(e.project_id,''),p.project_id)
LEFT JOIN generation_times g ON g.rowid=(
    SELECT c.rowid FROM generation_times c JOIN events h USING(tool,file_id,event_id)
    WHERE c.tool=e.tool AND c.event_id=e.event_id AND h.turn_id=e.turn_id
      AND h.at=e.at AND h.model=e.model AND h.rank=e.rank AND h.partial=e.partial
      AND h.input=e.input AND h.output=e.output AND h.reasoning=e.reasoning
      AND h.cache_read=e.cache_read AND h.cache_write=e.cache_write AND h.missing=e.missing
    ORDER BY (c.clock=0),c.clock,c.file_id LIMIT 1)
    AND NOT EXISTS(SELECT 1 FROM message_times m WHERE m.turn_id=e.turn_id AND m.turn_id<>'')
WHERE e.winner=1
UNION ALL
SELECT m.at,m.tool,m.model,m.project_id,m.project_name,COALESCE(a.title,''),
       0,0,0,0,0,0,0,m.elapsed_ms,m.content_tokens,
       s.enabled,COALESCE(m.session_id,''),m.turn_id,COALESCE(m.started,0),COALESCE(m.finished,0),COALESCE(m.duration,0),
       '','',0,0,COALESCE(m.first_ms,0),0
FROM messages m
JOIN sources s ON s.tool=m.tool AND s.enabled=1
LEFT JOIN aliases a ON a.id=m.project_id
WHERE m.winner=1 AND NOT EXISTS(SELECT 1 FROM links l WHERE l.turn_id=m.turn_id) ORDER BY 1`

// GroupID is the report key of the directory with its current alias.
func (a Alias) GroupID() string {
	return namedProject(a.Project, a.Title).ID
}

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
	Prices   usage.PriceBook
	Activity *usage.Activity
	Recent   []usage.Sample
	Rows     []usage.Bucket
}

var changedSamples = strings.NewReplacer(
	"/* changed usage */", "e.turn_id IN report_changes AND",
	"/* changed messages */", "WHERE m.turn_id IN report_changes",
	"/* changed links */", "WHERE turn_id IN report_changes",
).Replace(samples)

type bucketKey struct {
	tool       usage.Tool
	project    usage.Project
	model, day string
	hour       int
}

type turnSummary struct {
	tool    usage.Tool
	session string
	hours   []usage.Bucket
}

type timedSample struct {
	turn   string
	sample usage.Sample
}

type reportCache struct {
	prices   usage.PriceBook
	day      time.Time
	activity usage.ActivityBuilder
	origins  map[string]usage.Project
	turns    map[string]*turnSummary
	recent   []timedSample
	last     time.Time
}

// Only aggregates and short-lived trend samples are kept in memory. Group
// by the opaque turn key, which already includes the tool and session.
func (c *reportCache) read(ctx context.Context, tx *sql.Tx, now time.Time, changed map[string]bool) error {
	if changed == nil || changed["@origins"] {
		if err := c.readOrigins(ctx, tx); err != nil {
			return err
		}
		delete(changed, "@origins")
	}
	query := samples
	if changed == nil {
		c.turns = make(map[string]*turnSummary)
	} else {
		query = changedSamples
		for turn := range changed {
			if prior := c.turns[turn]; prior != nil {
				c.activity.Forget(prior.tool, prior.session, turn)
				delete(c.turns, turn)
			}
		}
	}
	recent := usage.TrendStart(now).UnixMilli()
	c.recent = slices.DeleteFunc(c.recent, func(r timedSample) bool { return r.sample.At < recent || changed[r.turn] })
	c.last = now
	if changed != nil && len(changed) == 0 {
		return nil
	}
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()
	from, to := c.day.AddDate(0, 0, -29).UnixMilli(), c.day.AddDate(0, 0, 1).UnixMilli()
	type entry struct {
		turn string
		key  bucketKey
	}
	positions := make(map[entry]int)
	for rows.Next() {
		var v usage.Sample
		var alias, session string
		var clock usage.Boundary
		var enabled bool
		if err := rows.Scan(&v.At, &v.Tool, &v.Model, &v.Project.ID, &v.Project.Name, &alias,
			&v.Input, &v.Output, &v.Read, &v.Write, &v.Reason, &v.Missing, &v.Partial, &v.GenerationMS, &v.MessageTokens,
			&enabled, &session, &clock.Turn, &clock.Start, &clock.End, &clock.Duration, &clock.RootSession, &clock.RootTurn,
			&v.Clock, &v.FirstMS, &clock.FirstMS, &v.Fast); err != nil {
			return err
		}
		// Timing-only review samples were omitted by the query. Don't use
		// whole-turn estimates for background work in the minute chart either.
		if clock.RootSession != "" {
			v.GenerationMS = 0
		}
		v.Project = namedProject(v.Project, alias)
		if v.Model == "" {
			v.Model = "未知模型"
		}
		c.prices.Apply(&v.Record)
		group := c.turns[clock.Turn]
		if group == nil {
			group = &turnSummary{tool: v.Tool, session: session}
			c.turns[clock.Turn] = group
		}
		if enabled {
			c.activity.Add(session, clock, v)
			if v.At >= recent && v.At < to {
				c.recent = append(c.recent, timedSample{clock.Turn, v})
			}
		}
		if v.MessageTokens > 0 || v.At < from || v.At >= to {
			continue
		}
		t := time.UnixMilli(v.At).In(now.Location())
		bucket := v.Record.Bucket(t)
		key := bucketKey{v.Tool, v.Project, v.Model, bucket.Day, bucket.Hour}
		k := entry{clock.Turn, key}
		group.hours = addBucket(group.hours, positions, k, bucket)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// Concurrent turns can share the same millisecond. Keep the same
	// order whether a turn was appended late or read in the initial pass.
	slices.SortStableFunc(c.recent, func(x, y timedSample) int {
		return cmp.Or(cmp.Compare(x.sample.At, y.sample.At), cmp.Compare(x.turn, y.turn))
	})
	return nil
}

func addBucket[K comparable](rows []usage.Bucket, indices map[K]int, k K, v usage.Bucket) []usage.Bucket {
	if i, ok := indices[k]; ok {
		b := &rows[i]
		b.Totals = b.Totals.Plus(v.Totals)
		b.Partial = b.Partial || v.Partial
		return rows
	}
	indices[k] = len(rows)
	return append(rows, v)
}

// Freeze a new view without changing anything the UI may still be reading.
func (c *reportCache) snapshot() Reports {
	out := Reports{Activity: c.activity.Build(), Prices: c.prices}
	for i := range out.Activity.Sessions {
		s := &out.Activity.Sessions[i]
		if home, ok := c.origins[s.ID]; ok {
			s.Home = home
		}
	}
	indices := make(map[bucketKey]int)
	for _, r := range c.recent {
		if r.sample.At <= c.last.UnixMilli() {
			out.Recent = append(out.Recent, r.sample)
		}
	}
	for _, group := range c.turns {
		for _, b := range group.hours {
			k := bucketKey{b.Tool, b.Project, b.Model, b.Day, b.Hour}
			out.Rows = addBucket(out.Rows, indices, k, b)
		}
	}
	slices.SortFunc(out.Rows, func(a, b usage.Bucket) int {
		return cmp.Or(cmp.Compare(a.Day, b.Day), cmp.Compare(a.Hour, b.Hour), cmp.Compare(a.Tool, b.Tool),
			cmp.Compare(a.Model, b.Model), cmp.Compare(a.Project.ID, b.Project.ID), cmp.Compare(a.Project.Name, b.Project.Name))
	})
	return out
}

func changes(ctx context.Context, tx *sql.Tx) (map[string]bool, error) {
	rows, err := tx.QueryContext(ctx, "SELECT id FROM report_changes")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		if id == "*" || len(ids) >= 512 {
			return nil, nil
		}
		ids[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) > 0 {
		var cross bool
		if err := tx.QueryRowContext(ctx, competingCopies).Scan(&cross); err != nil {
			return nil, err
		}
		if cross {
			return nil, nil
		}
	}
	return ids, nil
}

// Reports streams one consistent set of winners. Appending logs replays
// the affected questions only. Reconfiguration, day or timezone changes
// and interrupted transactions get a fresh view.
func (s *Store) Reports(ctx context.Context, now time.Time) (Reports, error) {
	s.reportMu.Lock()
	defer s.reportMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Reports{}, err
	}
	defer tx.Rollback()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	c := s.reports
	s.reports = nil
	// database/sql may reopen the connection after an interrupted read.
	// In that case all TEMP objects disappeared and a full pass is required.
	var tracking bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_temp_schema WHERE name='report_changes')").Scan(&tracking); err != nil {
		return Reports{}, err
	}
	if !tracking {
		if _, err = tx.ExecContext(ctx, reportTracking); err != nil {
			return Reports{}, err
		}
		c = nil
	}
	var changed map[string]bool
	if c != nil && c.day == day && !now.Before(c.last) {
		changed, err = changes(ctx, tx)
		if err != nil {
			return Reports{}, err
		}
	}
	if changed == nil {
		prices, err := readPrices(ctx, tx)
		if err != nil {
			return Reports{}, err
		}
		c = &reportCache{day: day, prices: prices}
	}
	if err := c.read(ctx, tx, now, changed); err != nil {
		return Reports{}, err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM report_changes"); err != nil {
		return Reports{}, err
	}
	out := c.snapshot()
	for i := range out.Activity.Sessions {
		session := &out.Activity.Sessions[i]
		session.Title = s.titles[session.Tool][strings.TrimPrefix(session.ID, string(session.Tool)+"/")]
	}
	if err = tx.Commit(); err != nil {
		return Reports{}, err
	}
	s.reports = c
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
