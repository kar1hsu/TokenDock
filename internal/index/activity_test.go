package index

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

func TestQuestionsAcrossTimeAndConcurrentSessions(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	check(t, s.Enable(ctx, usage.Codex, ""))
	at := now.UTC().Add(-2 * time.Second)
	stamp := func(d time.Duration) string { return at.Add(d).Format(time.RFC3339Nano) }
	event := func(turn, id string, at string, n int) string {
		return fmt.Sprintf(`{"type":"token_usage_record","timestamp":%q,"payload":{"turn_id":%q,"response_id":%q,"usage":{"input_tokens":%d,"output_tokens":20}}}`+"\n", at, turn, id, n)
	}
	// The first task spans several minutes, multiple model responses,
	// a tool invocation, two separate writes and index scans.
	first := ctxLine + fmt.Sprintf(`{"type":"event_msg","timestamp":%q,"payload":{"type":"task_started","turn_id":"T"}}`+"\n", stamp(-2*time.Minute)) +
		timedMessage(at.Add(-110*time.Second), "reply-first") + event("T", "req-first", stamp(-109*time.Second), 100)
	path := save(t, home, ".codex/sessions/rollout-one.jsonl", first)
	scan(t, s, usage.Codex)
	read := func(when time.Time) *usage.Activity {
		data, err := s.Reports(ctx, when)
		check(t, err)
		return data.Activity
	}
	partial := read(now).Resolve(usage.Focus{})
	if _, ok := partial.Consumption(); ok || partial.Total() != 120 || partial.Answer == nil {
		t.Fatal("incomplete task", partial)
	}
	late := `{"type":"response_item","payload":{"type":"function_call"}}` + "\n" +
		timedMessage(at.Add(-time.Second), "reply-second") + event("T", "req-second", stamp(-time.Second), 200) +
		fmt.Sprintf(`{"type":"event_msg","timestamp":%q,"payload":{"type":"task_complete","turn_id":"T","duration_ms":120000}}`+"\n", stamp(0))
	appendText(t, path, late)
	scan(t, s, usage.Codex)
	past := read(now.AddDate(0, 0, 50))
	full := past.Resolve(usage.Focus{})
	if full.Total() != 340 || full.Responses != 2 || full.Timed != 2 || full.Questions != 1 || full.Number != 1 {
		t.Fatal("lost cross-window rows", full)
	}
	if v, ok := full.Generation(); !ok || v != 32 {
		t.Fatal("tool time affected generation", v)
	}
	if v, ok := full.Consumption(); !ok || v != 170 {
		t.Fatal("expected 340 tokens over 2 minutes", v)
	}
	// The next question is in the same second as a different session
	// reusing the turn ID. Archives must not duplicate either response.
	next := event("prompt-next", "req-next", stamp(500*time.Millisecond), 333)
	appendText(t, path, next)
	save(t, home, ".codex/archived_sessions/rollout-one.jsonl", first+late+next)
	save(t, home, ".codex/sessions/rollout-two.jsonl", strings.Replace(ctxLine, "session-raw-id", "session-2", 1)+event("prompt-next", "req-other", stamp(600*time.Millisecond), 400))
	scan(t, s, usage.Codex)
	a := read(now)
	current := a.Resolve(usage.Focus{})
	if len(a.Sessions) != 2 || current.Total() != 420 || current.Session.ID == full.Session.ID || current.Questions != 1 {
		t.Fatal("sessions collided", current)
	}
	conversation := a.Resolve(usage.Focus{Scope: usage.Conversation, Session: full.Session.ID})
	if conversation.Questions != 2 || conversation.Total() != 693 || conversation.Responses != 3 || conversation.Measured != 1 {
		t.Fatal(conversation)
	}
	chosen := a.Resolve(usage.Focus{Session: full.Session.ID, Turn: full.Answer.ID})
	if chosen.Total() != 340 || chosen.Number != 1 || a.Resolve(usage.Focus{Session: full.Session.ID}).Total() != 353 {
		t.Fatal(chosen)
	}
	if global := a.Resolve(usage.Focus{Scope: usage.Global}); global.Total() != 1113 || global.Questions != 3 || global.Total() != sum(t, s) {
		t.Fatal("global disagrees with history", global)
	}
	raw, err := json.Marshal(a)
	check(t, err)
	for _, secret := range []string{"session-raw-id", "session-2", "req-first", "prompt-next", "PRIVATE_REPLY", "reply-second"} {
		if strings.Contains(string(raw), secret) {
			t.Fatal("personal identifier leaked")
		}
	}
	check(t, s.Pause(ctx, usage.Codex))
	if len(read(now).Sessions) != 0 || sum(t, s) != 1113 {
		t.Fatal("pause")
	}
	check(t, s.Clear(ctx, usage.Codex))
	var n int
	check(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM turn_info").Scan(&n))
	if n != 0 {
		t.Fatal("turn metadata survived clear", n)
	}
}

func TestClaudeSubmissionsAndGravityInputs(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	for _, tool := range []usage.Tool{usage.Claude, usage.Gravity} {
		check(t, s.Enable(ctx, tool, ""))
	}
	reply := func(id, stop string, second int) string {
		return fmt.Sprintf(`{"type":"assistant","sessionId":"thread","timestamp":"2026-12-12T03:59:%02dZ","message":{"id":%q,"model":"claude","stop_reason":%q,"usage":{"input_tokens":9,"output_tokens":1}}}`+"\n", second, id, stop)
	}
	path := save(t, home, ".claude/projects/Example/work.jsonl", `{"type":"user","sessionId":"thread","promptId":"p1","uuid":"u1","timestamp":"2026-12-12T03:59:00Z","message":{"content":"PRIVATE_PROMPT"}}
{"type":"user","sessionId":"thread","promptId":"p1","uuid":"u2","timestamp":"2026-12-12T03:59:01Z"}
`+reply("call1", "tool_use", 2))
	scan(t, s, usage.Claude)
	appendText(t, path, `{"type":"user","sessionId":"thread","uuid":"tool","message":{"content":[{"type":"tool_result","content":"PRIVATE_RESULT"}]}}
{"type":"user","uuid":"skip","isMeta":true}
{"type":"user","uuid":"skip2","toolUseResult":{"private":"PRIVATE_RESULT"}}
`+reply("call2", "end_turn", 4)+`{"type":"user","sessionId":"thread","uuid":"u3","timestamp":"2026-12-12T03:59:05Z","message":{"content":[{"type":"text"}]}}
`+reply("call3", "end_turn", 12))
	scan(t, s, usage.Claude)
	// Two representations of the same step, one input with two model
	// outputs, and a second input. A created_at is not a completion clock.
	input := func(i int) string {
		return fmt.Sprintf(`{"type":"USER_INPUT","source":"USER","status":"DONE","step_index":%d,"created_at":"2026-12-12T03:59:15Z"}`+"\n", i)
	}
	output := func(i int) string {
		return fmt.Sprintf(`{"type":"PLANNER_RESPONSE","source":"MODEL","status":"DONE","step_index":%d,"created_at":"2026-12-12T03:59:%02dZ","input_tokens":75,"output_tokens":5}`+"\n", i, 20+i)
	}
	data := output(0) + input(1) + output(2) + output(3) + input(4) + output(5)
	for _, name := range []string{"transcript.jsonl", "transcript_full.jsonl"} {
		save(t, home, ".gemini/antigravity-cli/brain/thread/.system_generated/logs/"+name, data)
	}
	scan(t, s, usage.Gravity)
	report, err := s.Reports(ctx, now)
	check(t, err)
	a := report.Activity
	if len(a.Sessions) != 2 || a.Total.Total() != 350 || a.Total.Questions != 4 || a.Total.Unassigned != 1 {
		t.Fatal("scope totals", a)
	}
	gravity, claude := a.Sessions[0], a.Sessions[1]
	if gravity.Tool != usage.Gravity || gravity.Answers[0].Total() != 80 || gravity.Answers[1].Total() != 160 || gravity.Total() != 320 {
		t.Fatal(gravity)
	}
	if _, ok := gravity.Consumption(); ok {
		t.Fatal("invented duration")
	}
	if claude.Tool != usage.Claude || len(claude.Answers) != 2 || claude.Answers[1].Total() != 20 || claude.Answers[0].Total() != 10 {
		t.Fatal(claude)
	}
	if speed, ok := claude.Answers[1].Consumption(); !ok || speed != 300 {
		t.Fatal("repeated prompt, missing or shifted start time", claude)
	}
	if _, ok := a.Total.Generation(); ok {
		t.Fatal("a prompt-to-answer duration is not generation time")
	}
	inspect, err := s.db.QueryContext(ctx, "SELECT cursor FROM files")
	check(t, err)
	defer inspect.Close()
	for inspect.Next() {
		var cursor string
		check(t, inspect.Scan(&cursor))
		if strings.Contains(cursor, "PRIVATE") || strings.Contains(cursor, "thread") || strings.Contains(cursor, `"p1"`) {
			t.Fatal("raw prompt metadata in cursor")
		}
	}
	check(t, inspect.Err())
}
func TestDuplicateStepPrefersKnownQuestion(t *testing.T) {
	ctx := t.Context()
	store, home := setup(t)
	check(t, store.Enable(ctx, usage.Gravity, ""))
	dir := ".gemini/antigravity-cli/brain/same/.system_generated/logs/"
	short, full := dir+"transcript.jsonl", dir+"transcript_full.jsonl"
	// Force the copy without the user-input step to sort first by file key.
	key := func(path string) string { return usage.Digest(store.salt, filepath.Join(home, path)) }
	if key(short) > key(full) {
		short, full = full, short
	}
	input := `{"type":"USER_INPUT","step_index":0,"timestamp":"2026-12-12T03:59:10Z"}` + "\n"
	event := `{"type":"PLANNER_RESPONSE","status":"DONE","step_index":1,"created_at":"2026-12-12T03:59:20Z","input_tokens":45,"output_tokens":55}` + "\n"
	save(t, home, short, event)
	scan(t, store, usage.Gravity)
	start, err := store.Reports(ctx, now)
	check(t, err)
	if start.Activity.Total.Unassigned != 1 || start.Activity.Total.Total() != 100 {
		t.Fatal("should first be unassigned")
	}
	save(t, home, full, input+event)
	scan(t, store, usage.Gravity)
	next, err := store.Reports(ctx, now)
	check(t, err)
	if next.Activity.Total.Total() != 100 || next.Activity.Total.Questions != 1 || next.Activity.Total.Unassigned != 0 || next.Activity.Resolve(usage.Focus{}).Total() != 100 {
		t.Fatal("lost the known question or double-counted a copy", next.Activity.Total)
	}
}
