package index

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

func TestOneSessionAcrossDirectoriesAndModels(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	check(t, s.Enable(ctx, usage.Codex, ""))
	var body strings.Builder
	body.WriteString(ctxLine)
	for i := 0; i < 46; i++ {
		dir := "Example"
		if i >= 36 {
			dir = "Tools"
		}
		fmt.Fprintf(&body, `{"type":"turn_context","payload":{"turn_id":"q%d","cwd":"/secret/path/%s","model":"model-%d"}}
{"type":"token_usage_record","timestamp":%q,"payload":{"turn_id":"q%d","response_id":"r%d","usage":{"input_tokens":30,"output_tokens":5}}}
`, i, dir, i%5, now.Add(time.Duration(i-100)*time.Second).Format(time.RFC3339), i, i)
	}
	path := save(t, home, ".codex/sessions/rollout-moved.jsonl", body.String())
	scan(t, s, usage.Codex)
	read := func() Reports {
		t.Helper()
		r, err := s.Reports(ctx, now)
		check(t, err)
		if len(r.Activity.Sessions) != 1 || r.Activity.Total.Questions != 46 {
			t.Fatal("one physical conversation was split")
		}
		return r
	}
	original := read()
	sel := original.Activity.Resolve(usage.Focus{})
	if sel.Session.Home.Name != "Example" || sel.Number != 46 || sel.Project.Name != "Tools" || sel.Session.Total() != 46*35 {
		t.Fatal("session origin or latest question attribution was lost", sel)
	}
	byProject := (usage.Filter{Days: usage.Today}).Report(original.Rows, now).ByProject
	if len(byProject) != 2 || byProject[sel.Session.Home].Total() != 36*35 || byProject[sel.Project].Total() != 10*35 {
		t.Fatal("navigation changed per-directory accounting", byProject)
	}
	// The next model contributes to the same question. A second header
	// for this same session must not displace the original directory.
	appendText(t, path, `{"type":"session_meta","payload":{"id":"session-raw-id","cwd":"/secret/path/Tools"}}
{"type":"token_usage_record","timestamp":"2026-12-12T03:59:58Z","payload":{"turn_id":"q45","response_id":"r46","model":"model-2","usage":{"input_tokens":12,"output_tokens":3}}}
`)
	scan(t, s, usage.Codex)
	current := read().Activity.Resolve(usage.Focus{Session: sel.Session.ID, Turn: sel.Answer.ID})
	if current.Session.Home != sel.Session.Home || current.Total() != 50 || !slices.Equal(current.Answer.Models, []string{"model-0", "model-2"}) || len(sel.Answer.Models) != 1 {
		t.Fatal("model change split an answer or mutated a snapshot", current.Answer)
	}
	check(t, s.SetAlias(ctx, sel.Session.Home.ID, "Team"))
	if a := read().Activity.Sessions[0]; a.Home.Name != "Team" || a.Total() != 46*35+15 {
		t.Fatal("alias changed totals or missed the navigation group")
	}
	check(t, s.SetAlias(ctx, sel.Session.Home.ID, ""))
	if a := read().Activity.Sessions[0]; a.Home != sel.Session.Home {
		t.Fatal("unname did not restore project")
	}
}

func TestSessionOriginAndExplicitRelocation(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	for _, tool := range usage.Tools {
		check(t, s.Enable(ctx, tool, ""))
	}
	save(t, home, ".codex/sessions/rollout-main.jsonl", ctxLine+record+"\n")
	claude := save(t, home, ".claude/projects/code/thread.jsonl", `{"type":"user","sessionId":"session-private","promptId":"p","cwd":"/secret/path/Example/","message":{"content":"prompt-private"}}
`+strings.Replace(cc, `"cwd":"/secret/path/Example"`, `"sessionId":"session-private","cwd":"/secret/path/other"`, 1)+"\n")
	save(t, home, ".gemini/antigravity/brain/code/.system_generated/logs/transcript.jsonl", `{"type":"USER_INPUT","step_index":1,"cwd":"/secret/path/Example"}
`+strings.Replace(ag, `,"cwd":"/secret/path/Example"`, "", 1)+"\n")
	for _, tool := range usage.Tools {
		scan(t, s, tool)
	}
	read := func() map[usage.Tool]usage.Session {
		t.Helper()
		r, err := s.Reports(ctx, now)
		check(t, err)
		if len(r.Activity.Sessions) != 3 || r.Activity.Total.Total() != 295 {
			t.Fatal("grouping merged sessions or changed totals")
		}
		byTool := map[usage.Tool]usage.Session{}
		for _, sess := range r.Activity.Sessions {
			byTool[sess.Tool] = sess
		}
		return byTool
	}
	before := read()
	for _, tool := range usage.Tools {
		if before[tool].Home.Name != "Example" || before[tool].Home.ID != before[usage.Codex].Home.ID {
			t.Fatal("missing shared directory", tool)
		}
	}
	if before[usage.Claude].Project.Name != "other" || before[usage.Gravity].Project.ID != "" {
		t.Fatal("origin overwritten onto usage rows")
	}
	// A relocation can arrive without any new usage. It invalidates only
	// navigation, not already published answers or other sources.
	cache := s.reports
	appendText(t, claude, `{"type":"relocated","sessionId":"session-private","relocatedCwd":"/secret/path/move1"}
{"type":"relocated","sessionId":"session-private","relocatedCwd":"/secret/path/move2"}
{"type":"user","sessionId":"session-private","promptId":"next","cwd":"/secret/path/drift"}
`)
	scan(t, s, usage.Claude)
	after := read()
	moved := after[usage.Claude]
	if s.reports != cache || moved.Home.Name != "move2" || moved.ID != before[usage.Claude].ID || moved.Project.Name != "other" || before[usage.Claude].Home.Name != "Example" {
		t.Fatal("relocation failed to update only the group")
	}
	check(t, s.SetAlias(ctx, moved.Home.ID, "Workspace"))
	if read()[usage.Claude].Home.Name != "Workspace" {
		t.Fatal("missing alias for navigation-only project")
	}
	raw, err := json.Marshal(after)
	check(t, err)
	for _, v := range []string{"session-private", "prompt-private", "/secret/"} {
		if strings.Contains(string(raw), v) {
			t.Fatal("raw metadata escaped")
		}
	}
	check(t, s.Clear(ctx, usage.Claude))
	var n int
	check(t, s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM session_projects WHERE tool='claude'`).Scan(&n))
	if n != 0 {
		t.Fatal("session project escaped revocation")
	}
}

func TestCleanV4HeaderUpgradePreservesAccounting(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	check(t, s.Enable(ctx, usage.Codex, ""))
	save(t, home, ".codex/sessions/rollout-v4.jsonl", ctxLine+`{"type":"turn_context","payload":{"turn_id":"T","cwd":"/secret/path/other"}}
`+record+"\n")
	scan(t, s, usage.Codex)
	_, err := s.db.ExecContext(ctx, `DELETE FROM session_projects;UPDATE files SET version=4;
CREATE TEMP TRIGGER no_event_replay BEFORE DELETE ON events BEGIN SELECT RAISE(ABORT,'replay'); END;`)
	check(t, err)
	if p := scan(t, s, usage.Codex); p.Changed != 1 {
		t.Fatal("v4 index not upgraded")
	}
	r, err := s.Reports(ctx, now)
	check(t, err)
	if len(r.Activity.Sessions) != 1 || r.Activity.Sessions[0].Home.Name != "Example" || r.Activity.Total.Total() != 120 || r.Activity.Total.Project.Name != "other" {
		t.Fatal("v4 lost header")
	}
}
