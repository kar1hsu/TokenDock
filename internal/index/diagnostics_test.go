package index

import (
	"strings"
	"testing"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

func TestOnlyExplicitNonUsageEnvelopesAreExempt(t *testing.T) {
	for _, tc := range []struct {
		prefix string
		known  bool
	}{
		{`{"timestamp":"2026-12-01T12:00:00Z","type":"compacted","payload":{`, true},
		{` { "type" : "response_item", "payload":{"type":"message"`, true},
		{`{"type":"event_msg","payload":{"type":"response_item"`, false},
		{`{"type":"token_usage_record","payload":{`, false},
		{`{"payload":{"type":"compacted"},"type":"event_msg"`, false},
		{`{"message":"{\"type\":\"response_item\"}"`, false},
		{`{"type":"response_item`, false},
		{`{"x":"` + strings.Repeat("a", 2048) + `","type":"response_item"`, false},
		{`[{"type":"compacted"`, false},
	} {
		if got := knownNonUsage(usage.Codex, []byte(tc.prefix)); got != tc.known {
			t.Errorf("header class = %t, want %t", got, tc.known)
		}
		if knownNonUsage(usage.Claude, []byte(tc.prefix)) {
			t.Error("other source treated as Codex")
		}
	}
}

func TestCounterNotesAreTransactionalAndDoNotInflateUsage(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	check(t, s.Enable(ctx, usage.Codex, ""))
	const path = ".codex/sessions/rollout-test.jsonl"
	fork := strings.Replace(ctxLine, `"cwd"`, `"forked_from_id":"previous","cwd"`, 1)
	log := save(t, home, path, fork+legacy+"\n")
	state := func(want Notes, issues int, total int64) {
		t.Helper()
		scan(t, s, usage.Codex)
		st, err := s.Status(ctx, usage.Codex)
		check(t, err)
		if got := sum(t, s); st.Notes != want || st.Issues != issues || got != total {
			t.Fatalf("notes=%+v issues=%d total=%d", st.Notes, st.Issues, got)
		}
	}
	state(Notes{ForkBases: 1}, 0, 0)
	reset := strings.Replace(legacy, `"input_tokens":100`, `"input_tokens":4`, 1)
	appendText(t, log, reset+"\n"+legacy+"\n")
	state(Notes{ForkBases: 1, Resets: 1}, 0, 96)
	long := strings.Repeat("x", maxLine)
	appendText(t, log, `{"type":"compacted","payload":{"message":"`+long+`"}}`+"\n"+
		`{"type":"event_msg","payload":{"type":"token_count","data":"`+long+`"}}`+"\n")
	want := Notes{ForkBases: 1, Resets: 1, NonUsage: 1}
	state(want, 1, 96)
	// Old diagnostics must be reclassified once even for an unchanged file.
	_, err := s.db.ExecContext(ctx, `DELETE FROM file_notes; UPDATE files SET version=4,issues=4`)
	check(t, err)
	state(want, 1, 96)
	if p := scan(t, s, usage.Codex); p.Changed != 0 {
		t.Fatal("replayed twice")
	}
	appendText(t, log, `{"type":"token_usage_record","payload":{}}`+"\n")
	state(want, 2, 96)
	save(t, home, path, ctxLine+record+"\n")
	state(Notes{}, 0, 120)
	appendText(t, log, legacy+"\n"+reset+"\n")
	state(Notes{Resets: 1}, 0, 120)
	check(t, s.Clear(ctx, usage.Codex))
	var n int
	check(t, s.db.QueryRowContext(ctx, "SELECT count(*) FROM file_notes").Scan(&n))
	if n != 0 {
		t.Fatal("diagnostics survived revocation")
	}
}
