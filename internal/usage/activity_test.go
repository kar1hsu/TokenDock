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
	if x, ok := a.Total.Consumption(); !ok || x != 1944 {
		t.Fatal("unknown duration affected measured consumption", x)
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
