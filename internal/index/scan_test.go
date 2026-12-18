package index

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kar1hsu/TokenDock/internal/usage"
	"github.com/klauspost/compress/zstd"
)

var now = time.Date(2026, 12, 12, 12, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func setup(t *testing.T) (*Store, string) {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	check(t, err)
	s, err := Open(filepath.Join(home, "local # data"), home)
	check(t, err)
	t.Cleanup(func() { s.Close() })
	return s, home
}
func save(t *testing.T, home, path, data string) string {
	t.Helper()
	abs := filepath.Join(home, filepath.FromSlash(path))
	check(t, os.MkdirAll(filepath.Dir(abs), 0700))
	check(t, os.WriteFile(abs, []byte(data), 0600))
	return abs
}
func appendText(t *testing.T, path, s string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0600)
	check(t, err)
	_, err = f.WriteString(s)
	check(t, err)
	check(t, f.Close())
}
func sum(t *testing.T, s *Store) int64 {
	t.Helper()
	data, err := s.Buckets(t.Context(), now)
	check(t, err)
	return usage.Filter{Days: usage.Month}.Report(data, now).Total()
}
func scan(t *testing.T, s *Store, tool usage.Tool) Progress {
	t.Helper()
	p, err := s.Scan(t.Context(), tool, nil)
	check(t, err)
	if p.Skipped > 0 || p.Missing {
		t.Fatalf("scan %s: %+v", tool, p)
	}
	return p
}

const (
	ctxLine = `{"timestamp":"2026-12-11T16:00:00Z","type":"session_meta","payload":{"id":"session-raw-id","cwd":"/secret/path/Example","base_instructions":"PROMPT_MUST_STAY_PRIVATE"}}` + "\n" +
		`{"type":"turn_context","payload":{"model":"gpt-5","turn_id":"T"}}` + "\n"
	record = `{"type":"token_usage_record","timestamp":"2026-12-11T16:00:00Z","payload":{"turn_id":"T","response_id":"response-raw-id","usage":{"input_tokens":100,"cached_input_tokens":70,"output_tokens":20,"reasoning_output_tokens":8}}}`
	legacy = `{"timestamp":"2026-12-11T16:00:00Z","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":100,"output_tokens":20}}}}`
	cc     = `{"type":"assistant","timestamp":"2026-12-12T10:00:00+08:00","cwd":"/secret/path/Example","message":{"model":"claude","id":"msg-raw-id","usage":{"input_tokens":10,"cache_read_input_tokens":40,"cache_creation_input_tokens":5,"output_tokens":12},"content":"PROMPT_MUST_STAY_PRIVATE"}}`
	ag     = `{"created_at":"2026-12-12T02:00:00Z","type":"PLANNER_RESPONSE","status":"DONE","step_index":42,"input_tokens":10,"cache_read_tokens":90,"output_tokens":8,"model":"claude","cwd":"/secret/path/Example","content":"PROMPT_MUST_STAY_PRIVATE"}`
)

func TestThreeToolsAndPrivacy(t *testing.T) {
	s, h := setup(t)
	codex := save(t, h, ".codex/sessions/2026/12/11/rollout-1.jsonl", ctxLine+record+"\n"+legacy+"\n")
	save(t, h, ".codex/sessions/history.jsonl", ctxLine+record+"\n")
	save(t, h, ".claude/projects/a/m.jsonl", strings.Replace(cc, "tokens\":12", "tokens\":2", 1)+"\n"+cc+"\n")
	save(t, h, ".claude/projects/a/subagents/agent-1.jsonl", cc+"\n")
	save(t, h, ".gemini/antigravity/brain/a/.system_generated/logs/transcript.jsonl", ag+"\n")
	save(t, h, ".gemini/antigravity/brain/a/.system_generated/logs/transcript_full.jsonl", ag+"\n")
	for _, tool := range usage.Tools {
		if p := scan(t, s, tool); p.Total != 0 {
			t.Fatal("scanned before opt-in")
		}
		check(t, s.Enable(t.Context(), tool, ""))
		p := scan(t, s, tool)
		if p.Total == 0 || tool == usage.Codex && p.Total != 1 {
			t.Fatal(p)
		}
		if p = scan(t, s, tool); p.Changed != 0 {
			t.Fatal("re-read untouched inputs")
		}
	}
	if n := sum(t, s); n != 295 {
		t.Fatal(n)
	}
	rows, err := s.Buckets(t.Context(), now)
	check(t, err)
	r := usage.Filter{Days: usage.Today}.Report(rows, now)
	if r.Total() != 295 || r.Read != 200 || len(r.ByProject) != 1 || r.ByModel["claude"].Total() != 175 || r.ByTool[usage.Claude].Total() != 67 {
		t.Fatalf("%+v", r)
	}
	before, err := os.ReadFile(codex)
	check(t, err)
	if string(before) != ctxLine+record+"\n"+legacy+"\n" {
		t.Fatal("changed source")
	}
	check(t, s.Clear(t.Context(), usage.Claude))
	if n := sum(t, s); n != 228 {
		t.Fatal(n)
	}
	if st, err := s.Status(t.Context(), usage.Claude); err != nil || st.Authorized {
		t.Fatal(st, err)
	}
	check(t, s.Close())
	files, err := os.ReadDir(filepath.Join(h, "local # data"))
	check(t, err)
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(h, "local # data", f.Name()))
		check(t, err)
		for _, sensitive := range []string{"PROMPT_MUST_STAY_PRIVATE", "raw-id", "/secret/path", "rollout-1.jsonl"} {
			if bytes.Contains(b, []byte(sensitive)) {
				t.Fatal("raw content found in " + f.Name())
			}
		}
	}
}

func TestResumingAndRotation(t *testing.T) {
	s, h := setup(t)
	check(t, s.Enable(t.Context(), usage.Codex, ""))
	path := save(t, h, ".codex/sessions/rollout-1.jsonl", ctxLine+record[:25])
	scan(t, s, usage.Codex)
	if n := sum(t, s); n != 0 {
		t.Fatal(n)
	}
	appendText(t, path, record[25:]+"\n")
	scan(t, s, usage.Codex)
	if n := sum(t, s); n != 120 {
		t.Fatal(n)
	}
	check(t, s.Pause(t.Context(), usage.Codex))
	next := strings.Replace(record, "raw-id", "other-id", 1)
	appendText(t, path, next+"\n")
	scan(t, s, usage.Codex)
	if n := sum(t, s); n != 120 {
		t.Fatal(n)
	}
	check(t, s.Enable(t.Context(), usage.Codex, ""))
	scan(t, s, usage.Codex)
	if n := sum(t, s); n != 240 {
		t.Fatal(n)
	}
	enc, err := zstd.NewWriter(nil)
	check(t, err)
	b := enc.EncodeAll([]byte(ctxLine+next+"\n"+record), nil)
	enc.Close()
	zpath := save(t, h, ".codex/archived_sessions/rollout-1.jsonl.zst", string(b))
	scan(t, s, usage.Codex)
	if n := sum(t, s); n != 240 {
		t.Fatal(n)
	}
	check(t, os.Remove(path))
	scan(t, s, usage.Codex)
	if n := sum(t, s); n != 240 {
		t.Fatal(n)
	}
	check(t, os.WriteFile(zpath, b[:len(b)/2], 0600))
	p, err := s.Scan(t.Context(), usage.Codex, nil)
	check(t, err)
	if p.Skipped != 1 || sum(t, s) != 240 {
		t.Fatal("lost prior rows on truncated archive")
	}
}

func TestRewriteAndReopen(t *testing.T) {
	s, h := setup(t)
	check(t, s.Enable(t.Context(), usage.Claude, ""))
	path := save(t, h, ".claude/projects/alpha/1.jsonl", cc+"\n")
	scan(t, s, usage.Claude)
	check(t, s.Close())
	s, err := Open(filepath.Join(h, "local # data"), h)
	check(t, err)
	defer s.Close()
	if p := scan(t, s, usage.Claude); p.Changed != 0 || sum(t, s) != 67 {
		t.Fatal(p)
	}
	replacement := strings.Replace(cc, "msg-raw-id", "newer-message-id", 1)
	check(t, os.WriteFile(path, []byte(replacement+"\n"), 0600))
	scan(t, s, usage.Claude)
	if n := sum(t, s); n != 67 {
		t.Fatal(n)
	}
	other := strings.ReplaceAll(strings.Replace(cc, "Example", "Other", 1), "raw-id", "third")
	appendText(t, path, other+"\n")
	scan(t, s, usage.Claude)
	aliases, err := s.Aliases(t.Context())
	check(t, err)
	if len(aliases) != 2 {
		t.Fatal(aliases)
	}
	for _, a := range aliases {
		check(t, s.SetAlias(t.Context(), a.Project.ID, "workspace"))
	}
	rows, err := s.Buckets(t.Context(), now)
	check(t, err)
	if len(rows) != 1 || rows[0].Total() != 134 || rows[0].Project.Name != "workspace" {
		t.Fatal(rows)
	}
}

func TestRestrictAccess(t *testing.T) {
	s, h := setup(t)
	if s.Enable(t.Context(), usage.Gravity, h) == nil {
		t.Fatal("accepted unrelated directory")
	}
	if runtime.GOOS == "windows" {
		return
	}
	outside := save(t, h, "elsewhere/hidden.jsonl", cc+"\n")
	folder := filepath.Join(h, ".claude", "projects", "p")
	check(t, os.MkdirAll(folder, 0700))
	check(t, os.Symlink(outside, filepath.Join(folder, "linked.jsonl")))
	check(t, os.Symlink(filepath.Dir(outside), filepath.Join(folder, "children")))
	check(t, s.Enable(t.Context(), usage.Claude, ""))
	if p := scan(t, s, usage.Claude); p.Total != 0 {
		t.Fatal("followed symlink")
	}
}

func TestLargeLineAndCancel(t *testing.T) {
	src := strings.Repeat("x", maxLine+400) + "\nvalid\npartial"
	var got []string
	offset, err := readLines(t.Context(), strings.NewReader(src), false, func(_ int64, b []byte, oversized bool) error {
		if oversized {
			if len(b) != 2048 {
				t.Fatal("expected a bounded prefix", len(b))
			}
			got = append(got, "oversized")
		} else {
			got = append(got, string(b))
		}
		return nil
	})
	if err != nil || int(offset) != len(src)-7 || len(got) != 2 || got[0] != "oversized" || got[1] != "valid\n" {
		t.Fatal(offset, got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := readLines(ctx, strings.NewReader(src), false, func(int64, []byte, bool) error { return nil }); err != context.Canceled {
		t.Fatal(err)
	}
}
