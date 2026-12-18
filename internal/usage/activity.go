package usage

import (
	"cmp"
	"slices"
)

// Scopes select whole answers. None of these views uses a time window.
type Scope uint8

const (
	Latest Scope = iota
	Conversation
	Global
)

// An empty session follows the latest activity. Explicit selections only
// live in memory and use opaque local digests.
type Focus struct {
	Scope         Scope
	Session, Turn string
}

// Metrics are additive after identifying the winning usage records and
// resolving message-vs-turn timing within each individual answer.
type Metrics struct {
	Rate
	System                                SystemUsage // excluded from Counts
	First, Last                           int64
	DurationMS                            int64
	BackgroundTokens                      int64 // included in Counts
	Questions, TimedQuestions, Unassigned int
	Model                                 string
	Project                               Project
}

type Answer struct {
	ID     string
	Models []string // distinct foreground models, never duplicated by timing records
	Metrics
}

type Session struct {
	ID    string
	Title string `json:"-"` // optional display metadata, never an identity or grouping key
	Tool  Tool
	Home  Project // single navigation group, independent of per-event attribution
	Metrics
	Answers           []Answer // newest activity first
	BackgroundThreads int
}

type Activity struct {
	Sessions []Session
	ByTool   map[Tool]Metrics
	Total    Metrics
}

type Selection struct {
	Scope   Scope
	Session *Session
	Answer  *Answer
	Number  int
	Metrics
}

// Resolve follows new answers unless the user pinned a session or answer.
// A removed selection falls back to the newest available data.
func (a *Activity) Resolve(f Focus) Selection {
	selected := Selection{Scope: f.Scope}
	if a == nil {
		return selected
	}
	if f.Scope == Global {
		selected.Metrics = a.Total
		return selected
	}
	if len(a.Sessions) == 0 {
		return selected
	}
	s := &a.Sessions[0]
	if f.Session != "" {
		for i := range a.Sessions {
			if a.Sessions[i].ID == f.Session {
				s = &a.Sessions[i]
				break
			}
		}
		if s.ID != f.Session {
			return a.Resolve(Focus{Scope: f.Scope})
		}
	} else if f.Scope == Latest {
		// An ungrouped record cannot replace a reliably identified answer.
		for i := range a.Sessions {
			other := &a.Sessions[i]
			if len(other.Answers) > 0 && (len(s.Answers) == 0 || other.Answers[0].Last > s.Answers[0].Last) {
				s = other
			}
			if len(s.Answers) > 0 && s.Answers[0].Last >= other.Last {
				break
			}
		}
	}
	selected.Session = s
	if f.Scope == Conversation {
		selected.Metrics = s.Metrics
		return selected
	}
	if len(s.Answers) == 0 {
		return selected
	}
	pos := 0
	if f.Turn != "" && f.Session == s.ID {
		for i := range s.Answers {
			if s.Answers[i].ID == f.Turn {
				pos = i
				break
			}
		}
	}
	selected.Answer = &s.Answers[pos]
	selected.Number = len(s.Answers) - pos
	selected.Metrics = selected.Answer.Metrics
	return selected
}

type answerKey struct {
	tool          Tool
	session, turn string
}

func (k answerKey) sessionID() string { return string(k.tool) + "/" + k.session }

type activityEntry struct {
	Metrics
	models                           []string
	firstProject                     projectHint
	start, finish, duration, firstMS int64
}

// Old files may have usage but no session header. Keep the first known
// foreground project, independent of arrival order and map iteration.
type projectHint struct {
	project Project
	at      int64
}

func (h *projectHint) add(project Project, at int64) {
	if project.ID == "" || project.ID == "unknown" || project.ID == "mixed" {
		return
	}
	if h.project.ID == "" || at < h.at || at == h.at && project.ID < h.project.ID {
		h.project, h.at = project, at
	}
}

type backgroundEntry struct {
	owner answerKey
	Metrics
}

type ActivityBuilder struct {
	turns      map[answerKey]*activityEntry
	background map[answerKey]*backgroundEntry
}

// Add receives one deduplicated usage or timing record. The session and
// turn come from structured metadata. Timestamps never determine grouping.
func (b *ActivityBuilder) Add(session string, clock Boundary, sample Sample) {
	if session == "" {
		return
	}
	key := answerKey{sample.Tool, session, clock.Turn}
	review := IsSystemReview(sample.Tool, sample.Model)
	if clock.RootSession != "" || review {
		if sample.MessageTokens > 0 {
			return
		}
		if b.background == nil {
			b.background = make(map[answerKey]*backgroundEntry)
		}
		x := b.background[key]
		if x == nil {
			owner := key
			if clock.RootSession != "" {
				owner = answerKey{sample.Tool, clock.RootSession, clock.RootTurn}
			}
			x = &backgroundEntry{owner: owner}
			b.background[key] = x
		}
		if review {
			x.System.add(sample.Counts, sample.Partial)
			return
		}
		sample.GenerationMS = 0
		x.Rate.add(sample)
		x.BackgroundTokens += sample.Total()
		x.note(sample.At, sample.At, sample.Model, sample.Project)
		return
	}
	if b.turns == nil {
		b.turns = make(map[answerKey]*activityEntry)
	}
	m := b.turns[key]
	if m == nil {
		m = &activityEntry{}
		b.turns[key] = m
	}
	m.Rate.add(sample)
	m.note(sample.At, sample.At, sample.Model, sample.Project)
	m.firstProject.add(sample.Project, sample.At)
	if model := sample.Model; model != "" && model != "未知模型" && !slices.Contains(m.models, model) {
		m.models = append(m.models, model)
	}
	if clock.Start > 0 && (m.start == 0 || clock.Start < m.start) {
		m.start = clock.Start
	}
	if clock.End > m.finish || clock.End == m.finish && clock.Duration > 0 {
		m.finish, m.duration, m.firstMS = clock.End, clock.Duration, clock.FirstMS
	}
}

// Forget drops an answer before replaying its corrected, deduplicated
// records. Previously published Activity values never share the builder.
func (b *ActivityBuilder) Forget(tool Tool, session, turn string) {
	key := answerKey{tool, session, turn}
	delete(b.turns, key)
	delete(b.background, key)
}

func (m *Metrics) note(first, last int64, model string, project Project) {
	if first > 0 && (m.First == 0 || first < m.First) {
		m.First = first
	}
	m.Last = max(m.Last, last)
	if model != "" && model != "未知模型" {
		if m.Model == "" {
			m.Model = model
		} else if m.Model != model {
			m.Model = "多个模型"
		}
	}
	if project.ID != "" && project.ID != "unknown" {
		if m.Project.ID == "" {
			m.Project = project
		} else if m.Project.ID != project.ID {
			m.Project = Project{ID: "mixed", Name: "多个项目"}
		}
	}
}

func (m *Metrics) combine(v Metrics) {
	m.note(v.First, v.Last, v.Model, v.Project)
	m.Totals = m.Totals.Plus(v.Totals)
	m.System.add(v.System.Counts, v.System.Partial)
	m.Partial = m.Partial || v.Partial
	m.Responses += v.Responses
	m.Timed += v.Timed
	m.generation.merge(v.generation)
	m.turn.merge(v.turn)
	m.request.merge(v.request)
	m.firstTotalMS += v.firstTotalMS
	m.FirstSamples += v.FirstSamples
	m.FromMessages = m.FromMessages || v.FromMessages
	m.BackgroundTokens += v.BackgroundTokens
	m.DurationMS += v.DurationMS
	m.Questions += v.Questions
	m.TimedQuestions += v.TimedQuestions
	m.Unassigned += v.Unassigned
}

func (b *ActivityBuilder) Build() *Activity {
	result := &Activity{ByTool: make(map[Tool]Metrics)}
	sessions := make(map[string]*Session)
	sessionFor := func(k answerKey) *Session {
		id := k.sessionID()
		s := sessions[id]
		if s == nil {
			s = &Session{ID: id, Tool: k.tool}
			sessions[id] = s
		}
		return s
	}
	// Resolve ownership on every snapshot. A background thread can arrive
	// before its parent or be corrected independently by an archive replay.
	extras := make(map[answerKey]Metrics)
	seen := make(map[answerKey]bool)
	for child, entry := range b.background {
		key := entry.owner
		thread := answerKey{key.tool, key.session, child.session}
		if entry.Responses > 0 && !seen[thread] {
			seen[thread] = true
			sessionFor(key).BackgroundThreads++
		}
		if key.turn == key.session || b.turns[key] == nil {
			key.turn = ""
		}
		part := extras[key]
		part.combine(entry.Metrics)
		extras[key] = part
	}
	firstProjects := make(map[string]projectHint, len(sessions))
	for k, entry := range b.turns {
		s := sessionFor(k)
		home := firstProjects[s.ID]
		home.add(entry.firstProject.project, entry.firstProject.at)
		firstProjects[s.ID] = home
		m := entry.Metrics
		if k.turn == "" || k.turn == k.session {
			m.Unassigned = m.Responses
		} else {
			m.Questions = 1
			if entry.firstMS > 0 {
				m.addFirst(entry.firstMS)
			}
			// One answer can include several replies and usage events.
			// Count it once, before attributing any background spend.
			if m.Timed > 0 {
				m.TimedQuestions = 1
			}
			if part, ok := extras[k]; ok {
				// Only spend is additive. A delayed review must not change
				// the primary model, completion order or either clock.
				m.Partial = m.Partial || part.Partial || m.Responses == 0 && part.Responses > 0
				m.Totals = m.Totals.Plus(part.Totals)
				m.System = part.System
				m.Responses += part.Responses
				m.BackgroundTokens = part.BackgroundTokens
			}
			if entry.start > 0 && entry.start <= m.First {
				m.First = entry.start
			}
			m.Last = max(m.Last, entry.finish)
			duration := entry.duration
			if duration == 0 && entry.start > 0 && entry.finish > entry.start {
				duration = entry.finish - entry.start
			}
			if duration >= 100 && m.Responses > 0 && !m.Partial {
				m.DurationMS = duration
			}
			models := slices.Clone(entry.models)
			slices.Sort(models)
			s.Answers = append(s.Answers, Answer{ID: k.turn, Models: models, Metrics: m})
		}
		s.combine(m)
	}
	for key, part := range extras {
		if key.turn != "" {
			continue
		}
		s := sessions[key.sessionID()]
		if s == nil {
			// An approval can be imported before its parent. Account for
			// it globally without inventing a user session or a question.
			result.Total.System.add(part.System.Counts, part.System.Partial)
			continue
		}
		part.Unassigned = part.Responses
		if s.Last > 0 {
			part.First, part.Last, part.Model, part.Project = 0, 0, "", Project{}
		}
		s.combine(part)
	}
	for _, s := range sessions {
		s.Home = firstProjects[s.ID].project
		if s.Home.ID == "" {
			s.Home = Project{ID: "unknown", Name: "未归属项目"}
		}
		slices.SortFunc(s.Answers, func(x, y Answer) int {
			if n := cmp.Compare(y.Last, x.Last); n != 0 {
				return n
			}
			return cmp.Compare(x.ID, y.ID)
		})
		result.Total.combine(s.Metrics)
		part := result.ByTool[s.Tool]
		part.combine(s.Metrics)
		result.ByTool[s.Tool] = part
		result.Sessions = append(result.Sessions, *s)
	}
	if codex, ok := result.ByTool[Codex]; ok {
		// Include approvals without a known parent in the tool subtotal too.
		codex.System = result.Total.System
		result.ByTool[Codex] = codex
	}
	slices.SortFunc(result.Sessions, func(x, y Session) int {
		if n := cmp.Compare(y.Last, x.Last); n != 0 {
			return n
		}
		return cmp.Compare(x.ID, y.ID)
	})
	return result
}
