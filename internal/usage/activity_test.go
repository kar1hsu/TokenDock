package usage

import "testing"

func TestAnswerKeysAndWeightedClocks(t *testing.T) {
	var b ActivityBuilder
	add := func(tool Tool, session, turn string, at, output, ms, tokens, duration int64) {
		b.Add(session, Boundary{Turn: turn, End: at, Duration: duration}, Sample{
			Record:       Record{Tool: tool, At: at, Counts: Counts{Output: output}},
			GenerationMS: ms, MessageTokens: tokens,
		})
	}
	// The two clocks on the first response must not be added together.
	add(Codex, "a", "q1", 2000, 101, 2000, 0, 2000)
	add(Codex, "a", "q1", 2000, 0, 1000, 80, 2000)
	add(Codex, "a", "q2", 5000, 61, 3000, 0, 3000)
	// No reliable question or elapsed time. It belongs only to its session.
	add(Claude, "a", "", 5100, 100, 0, 0, 0)
	a := b.Build()
	if len(a.Sessions) != 2 || a.Total.Questions != 2 || a.Total.Unassigned != 1 || a.Total.Total() != 262 {
		t.Fatal("scope collision", a)
	}
	q := a.Resolve(Focus{})
	if q.Session.Tool != Codex || q.Total() != 61 || q.Number != 2 {
		t.Fatal("latest identifiable question", q)
	}
	if x, ok := q.Generation(); !ok || x != 20 {
		t.Fatal(x)
	}
	if x, ok := a.Total.Generation(); !ok || x != 35 {
		t.Fatal("wrong weighted generation", x)
	}
	if a.Total.DurationMS != 5000 {
		t.Fatal("unknown duration affected measured answer time", a.Total.DurationMS)
	}
	if a.ByTool[Claude].Total() != 100 || a.ByTool[Codex].Total() != 162 {
		t.Fatal("tool attribution")
	}
	// An ungrouped response cannot stand in for a whole question.
	unassigned := a.Resolve(Focus{Session: a.Sessions[0].ID})
	if unassigned.Answer != nil || unassigned.Total() != 0 {
		t.Fatal("fabricated answer")
	}
	if s := a.Resolve(Focus{Scope: Conversation, Session: unassigned.Session.ID}); s.Total() != 100 || s.Questions != 0 {
		t.Fatal(s)
	}
}

func TestUnidentifiedTaskCannotExtendPreviousAnswer(t *testing.T) {
	p := Parser{Tool: Codex, Cursor: Cursor{Session: "session", Turn: "previous"}}
	p.Parse([]byte(`{"type":"event_msg","payload":{"type":"task_started"}}`))
	if p.group() != "session" {
		t.Fatal("used previous ID")
	}
}

func TestCodexOnlyUsesExplicitThreadRelationships(t *testing.T) {
	const root = "root-id"
	for name, tc := range map[string]struct {
		meta   string
		linked bool
	}{
		"ordinary chat":   {`"session_id":"thread","source":"cli"`, false},
		"same project":    {`"cwd":"/workspace/Example"`, false},
		"user fork":       {`"forked_from_id":"root-id","thread_source":"user","session_id":"root-id"`, false},
		"parent only":     {`"parent_thread_id":"root-id"`, true},
		"nested subagent": {`"parent_thread_id":"intermediate-id","session_id":"root-id"`, true},
		"review":          {`"thread_source":"guardian_review","session_id":"root-id"`, true},
		"older metadata":  {`"source":{"subagent":{"thread_spawn":{"parent_thread_id":"root-id"}}}`, true},
		"self":            {`"parent_thread_id":"thread","session_id":"thread"`, false},
	} {
		t.Run(name, func(t *testing.T) {
			p := Parser{Tool: Codex, Salt: "local"}
			if _, err := p.Parse([]byte(`{"type":"session_meta","payload":{"id":"thread",` + tc.meta + `}}`)); err != nil {
				t.Fatal(err)
			}
			want := ""
			if tc.linked {
				want = Digest(p.Salt, "codex", root)
			}
			if p.Cursor.RootSession != want || p.Cursor.Session != Digest(p.Salt, "codex", "thread") {
				t.Fatal("incorrect session link")
			}
			p.Parse([]byte(`{"type":"turn_context","payload":{"turn_id":"a","root_turn_id":"q"}}`))
			if tc.linked && (p.Boundary == nil || p.Boundary.RootTurn != Digest(p.Salt, want, "q")) {
				t.Fatal("lost root turn")
			}
			if !tc.linked && p.Boundary != nil {
				t.Fatal("ordinary chat treated as a child")
			}
			p.Parse([]byte(`{"type":"event_msg","timestamp":"2026-12-12T03:59:00Z","payload":{"type":"task_started","turn_id":"b"}}`))
			if p.Boundary == nil || p.Boundary.RootTurn != "" {
				t.Fatal("carried a root link into the next question")
			}
			p.Parse([]byte(`{"type":"session_meta","payload":{"id":"another-user","source":"cli"}}`))
			if p.Cursor.RootSession != "" || p.Cursor.Turn != "" {
				t.Fatal("stale thread after new header")
			}
		})
	}
}

func TestTimingCoverageCountsQuestionsIndependentlyOfUsage(t *testing.T) {
	var b ActivityBuilder
	add := func(session, turn string, messages int) {
		clock := Boundary{Turn: turn}
		r := Record{Tool: Codex, Model: "gpt-5.3-codex", Counts: Counts{Input: 100, Output: 40}}
		b.Add(session, clock, Sample{Record: r})
		for i := 0; i < messages; i++ {
			b.Add(session, clock, Sample{Record: Record{Tool: Codex}, MessageTokens: 20, GenerationMS: 1000})
		}
	}
	add("s", "timed", 3)
	add("s", "missing", 0)
	add("s", "", 0)
	add("other", "q", 1)
	b.Add("bg", Boundary{Turn: "c", RootSession: "s", RootTurn: "missing"}, Sample{
		Record: Record{Tool: Codex, Counts: Counts{Output: 10}}, GenerationMS: 100,
	})
	a := b.Build()
	if m := a.Resolve(Focus{Scope: Conversation, Session: "codex/s"}); m.TimedQuestions != 1 || m.Questions != 2 || m.Timed != 3 || m.Unassigned != 1 || m.Cost.Priced != 3 || m.Cost.Unpriced != 1 {
		t.Fatalf("wrong session coverage %+v", m.Metrics)
	}
	for _, m := range []Metrics{a.Total, a.ByTool[Codex]} {
		if m.TimedQuestions != 2 || m.Questions != 3 || m.Timed != 4 || m.Cost.Priced != 4 || m.Cost.Unpriced != 1 {
			t.Fatalf("wrong aggregate coverage %+v", m)
		}
	}
}
