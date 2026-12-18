package index

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

const mainHeader = `{"type":"session_meta","payload":{"id":"root-private","session_id":"root-private","thread_source":"user","source":"vscode","cwd":"/private/workspace/Example"}}` + "\n"

func reviewHeader(id string) string {
	return fmt.Sprintf(`{"type":"session_meta","payload":{"id":%q,"session_id":"root-private","parent_thread_id":"root-private","thread_source":"guardian_review","cwd":"/private/workspace/Example"}}`+"\n", id)
}

func linkedTurn(id, root, model string, at time.Time, input int) string {
	stamp := func(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
	msg := strings.Replace(timedMessage(at, "reply-"+id), `"T"`, fmt.Sprintf("%q", id), 1)
	if model == "review" {
		msg = strings.Replace(msg, `"content_token_count":16`, `"content_token_count":250`, 1)
	}
	return fmt.Sprintf(`{"type":"event_msg","timestamp":%q,"payload":{"type":"task_started","turn_id":%q,"root_turn_id":%q}}`+"\n", stamp(at.Add(-time.Second)), id, root) +
		fmt.Sprintf(`{"type":"turn_context","payload":{"turn_id":%q,"root_turn_id":%q,"model":%q}}`+"\n", id, root, model) + msg +
		fmt.Sprintf(`{"type":"token_usage_record","timestamp":%q,"payload":{"turn_id":%q,"root_turn_id":%q,"session_id":"root-private","response_id":%q,"usage":{"input_tokens":%d,"output_tokens":20}}}`+"\n", stamp(at), id, root, "request-"+id, input) +
		fmt.Sprintf(`{"type":"event_msg","timestamp":%q,"payload":{"type":"task_complete","turn_id":%q,"root_turn_id":%q,"duration_ms":1000}}`+"\n", stamp(at), id, root)
}

func TestCodexReviewThreadsJoinOriginalAnswers(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	check(t, s.Enable(ctx, usage.Codex, ""))
	var main strings.Builder
	main.WriteString(mainHeader)
	for i := 0; i < 6; i++ {
		q := fmt.Sprintf("prompt-private-%d", i)
		main.WriteString(linkedTurn(q, q, "assistant", now.Add(time.Duration(i-12)*time.Minute), 100))
	}
	save(t, home, ".codex/sessions/rollout-main.jsonl", main.String())
	rounds := []int{8, 8, 6, 11, 5}
	for i, n := range rounds {
		var reviews strings.Builder
		reviews.WriteString(reviewHeader(fmt.Sprintf("review-private-%d", i)))
		for j := 0; j < n; j++ {
			// Reviews arrive well after the sixth question. They must
			// not affect ordering, generation timing or answer count.
			reviews.WriteString(linkedTurn(fmt.Sprintf("check-private-%d-%d", i, j), fmt.Sprintf("prompt-private-%d", i), "review", now.Add(time.Duration(-60+i*11+j)*time.Second), 10))
		}
		save(t, home, fmt.Sprintf(".codex/sessions/rollout-sub%d.jsonl", i), reviews.String())
		if i == 1 {
			save(t, home, ".codex/archived_sessions/rollout-copy.jsonl", reviews.String())
		}
	}
	scan(t, s, usage.Codex)
	report, err := s.Reports(ctx, now)
	check(t, err)
	a := report.Activity
	if len(a.Sessions) != 1 || a.Total.Questions != 6 {
		t.Fatalf("got %d sessions and %d questions, want 1 and 6", len(a.Sessions), a.Total.Questions)
	}
	if a.Sessions[0].BackgroundThreads != 5 || a.Total.BackgroundTokens != 1140 {
		t.Fatal("wrong background subtotal", a.Sessions[0].BackgroundThreads, a.Total.BackgroundTokens)
	}
	if x := a.Resolve(usage.Focus{}); x.Number != 6 || x.Total() != 120 || x.Model != "assistant" || x.Last != now.Add(-7*time.Minute).UnixMilli() {
		t.Fatal("late review replaced latest", x)
	}
	for i, n := range rounds {
		got := a.Sessions[0].Answers[5-i]
		want := int64(120 + n*30)
		if got.Total() != want || got.BackgroundTokens != want-120 || got.Timed != 1 || got.DurationMS != 1000 || got.Model != "assistant" {
			t.Fatalf("question %d: %+v", i+1, got)
		}
	}
	if g, ok := a.Total.Generation(); !ok || g != 32 || a.Total.DurationMS != 6000 || a.Total.Total() != 1860 || sum(t, s) != 1860 || a.Total.Unassigned != 0 {
		t.Fatal("wrong global usage or clock", a.Total)
	}
	var total int64
	var timed int
	for _, v := range report.Recent {
		total += v.Total()
		if v.GenerationMS > 0 {
			timed++
		}
	}
	if total != 1860 || timed != 6 {
		t.Fatal("trend includes review speed or loses spend", total, timed)
	}
	display, err := json.Marshal(a)
	check(t, err)
	var stored string
	check(t, s.db.QueryRowContext(ctx, `SELECT (SELECT group_concat(cursor) FROM files)||
       (SELECT group_concat(root_session||root_turn) FROM turn_links)`).Scan(&stored))
	for _, raw := range []string{"root-private", "review-private", "prompt-private", "check-private", "PRIVATE_REPLY", "/private/workspace"} {
		if strings.Contains(string(display), raw) || strings.Contains(stored, raw) {
			t.Fatal("raw relationship or content persisted")
		}
	}
}

func TestCodexAutoReviewReplay(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	check(t, s.Enable(ctx, usage.Codex, ""))
	review := reviewHeader("approver") + linkedTurn("a", "q", usage.AutoReviewModel, now, 1000)
	file := save(t, home, ".codex/sessions/rollout-approval.jsonl", review)
	save(t, home, ".codex/archived_sessions/rollout-copy.jsonl", review)
	read := func(user, system int64) *usage.Activity {
		t.Helper()
		scan(t, s, usage.Codex)
		d, err := s.Reports(ctx, now)
		check(t, err)
		r := usage.Filter{Days: usage.Today}.Report(d.Rows, now)
		live := usage.Filter{}.Rates(d.Recent, now).Current()
		if r.Total() != user+system || r.System.Total() != system || d.Activity.Total.System != r.System ||
			d.Activity.Total.Totals != r.Totals || live.Totals != r.Totals || r.Cost.Unpriced != 0 {
			t.Fatalf("user %d, system %d: %+v, activity %+v, live %+v", user, system, r, d.Activity.Total, live)
		}
		return d.Activity
	}
	if a := read(0, 1020); len(a.Sessions) != 0 {
		t.Fatal("approval-only import created a user session")
	}
	save(t, home, ".codex/sessions/rollout-parent.jsonl", mainHeader+linkedTurn("q", "q", "gpt-5.3-codex", now, 100))
	a := read(120, 1020)
	appendText(t, file, linkedTurn("b", "q", usage.AutoReviewModel, now, 2000))
	next := read(120, 3040)
	x := next.Resolve(usage.Focus{})
	if x.System.Total() != 3040 || x.Total() != 3160 || x.Timed != 1 || x.Session.BackgroundThreads != 0 ||
		x.BackgroundTokens != 0 || a.Resolve(usage.Focus{}).System.Total() != 1020 {
		t.Fatal("late approval changed the question, its clock or a published snapshot", x)
	}
	s.reports = nil
	if fresh := read(120, 3040); !reflect.DeepEqual(next, fresh) {
		t.Fatal("full and incremental grouping differ")
	}
	check(t, s.Pause(ctx, usage.Codex))
	d, err := s.Reports(ctx, now)
	check(t, err)
	if r := (usage.Filter{Days: usage.Today}).Report(d.Rows, now); r.Total() != 3160 || r.System.Total() != 3040 || len(d.Activity.Sessions) != 0 || d.Activity.Total.System.Total() != 0 {
		t.Fatal("pause should preserve historical totals only")
	}
	check(t, s.Clear(ctx, usage.Codex))
	d, err = s.Reports(ctx, now)
	check(t, err)
	if len(d.Rows) != 0 || d.Activity.Total.System.Total() != 0 {
		t.Fatal("clearing the source retained system usage")
	}
}

func TestCodexLinkReplayAndIsolation(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	check(t, s.Enable(ctx, usage.Codex, ""))
	child := save(t, home, ".codex/sessions/rollout-child.jsonl", reviewHeader("review-private")+
		linkedTurn("r1", "question", "review", now.Add(-time.Second), 10)+
		linkedTurn("r2", "", "review", now.Add(-2*time.Second), 20))
	read := func() *usage.Activity {
		t.Helper()
		scan(t, s, usage.Codex)
		before, err := s.Reports(ctx, now)
		check(t, err)
		s.reports = nil
		full, err := s.Reports(ctx, now)
		check(t, err)
		if !reflect.DeepEqual(before, full) {
			t.Fatal("incremental link lookup differed from full replay")
		}
		return before.Activity
	}
	first := read()
	if len(first.Sessions) != 1 || first.Total.Questions != 0 || first.Total.Unassigned != 2 || first.Total.Total() != 70 || first.Total.Timed != 0 {
		t.Fatal("created a user question from an orphan review", first.Total)
	}
	const userPath = ".codex/sessions/rollout-user.jsonl"
	save(t, home, userPath, mainHeader+linkedTurn("question", "question", "main", now.Add(-time.Minute), 100))
	next := read()
	x := next.Resolve(usage.Focus{})
	if next.Total.Unassigned != 1 || x.BackgroundTokens != 30 || x.Total() != 150 || x.Session.Total() != 190 || x.Session.Last != x.Last || x.Session.BackgroundThreads != 1 {
		t.Fatal("unexpected parent totals", next.Total)
	}
	// Link only in an appended context line. No new clock or accounting
	// record is necessary to move the second review to the right question.
	appendText(t, child, `{"type":"turn_context","payload":{"turn_id":"r2","root_turn_id":"question"}}`+"\n")
	linked := read()
	if linked.Total.Unassigned != 0 || linked.Total.Total() != 190 || linked.Total.BackgroundTokens != 70 || linked.Resolve(usage.Focus{}).Total() != 190 || next.Total.Unassigned != 1 || first.Total.Questions != 0 {
		t.Fatal("could not apply a late link without mutating a prior snapshot", linked.Total)
	}
	// Conflicting metadata must never silently attach to the latest turn.
	appendText(t, child, `{"type":"turn_context","payload":{"turn_id":"r2","root_turn_id":"conflicting"}}`+"\n")
	conflict := read()
	if conflict.Total.Unassigned != 1 || conflict.Sessions[0].Answers[0].Total() != 150 || conflict.Total.Total() != 190 {
		t.Fatal("contradictory metadata assigned", conflict.Total)
	}
	// Same project and timestamps. An independent user fork has no parent,
	// even when it cites this conversation as its history source.
	fork := strings.Replace(mainHeader, `"id":"root-private"`, `"id":"other-private","forked_from_id":"root-private"`, 1)
	save(t, home, ".codex/sessions/rollout-fork.jsonl", fork+linkedTurn("other-turn", "question", "main", now.Add(-time.Minute), 80))
	separate := read()
	if len(separate.Sessions) != 2 || separate.Total.Questions != 2 || separate.Total.Total() != 290 {
		t.Fatal("independent user threads collapsed", separate.Total)
	}
	// Replace the user file. No old response should remain available
	// for attributing the orphan cost or for generation.
	save(t, home, userPath, mainHeader)
	replaced := read()
	if replaced.Total.Unassigned != 2 || replaced.Total.Questions != 1 || replaced.Total.Total() != 170 || replaced.Resolve(usage.Focus{}).Total() != 100 {
		t.Fatal("stale owner after file replacement", replaced.Total)
	}
	check(t, s.Clear(ctx, usage.Codex))
	var n int
	check(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM turn_links").Scan(&n))
	if n != 0 {
		t.Fatal("links survived revocation")
	}
}

func TestUpgradeCodexRelationshipsOnce(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	check(t, s.Enable(ctx, usage.Codex, ""))
	check(t, s.Enable(ctx, usage.Claude, ""))
	save(t, home, ".claude/projects/test/thread.jsonl", cc+"\n")
	save(t, home, ".codex/sessions/rollout-main.jsonl", mainHeader+linkedTurn("q", "q", "main", now.Add(-time.Minute), 100))
	child := save(t, home, ".codex/sessions/rollout-child.jsonl", reviewHeader("review")+linkedTurn("r", "q", "review", now.Add(-time.Second), 10))
	scan(t, s, usage.Codex)
	scan(t, s, usage.Claude)
	before := sum(t, s)
	// Simulate a populated v3 installation without the new table or fields.
	_, err := s.db.ExecContext(ctx, `DROP TABLE turn_links;
	UPDATE files SET version=3,cursor=json_remove(cursor,'$.RootSession') WHERE tool='codex'`)
	check(t, err)
	check(t, s.Close())
	up, err := Open(filepath.Join(home, "local # data"), home)
	check(t, err)
	defer up.Close()
	// The v3 primary file must keep its accounting rows and cursor.
	_, err = up.db.ExecContext(ctx, `CREATE TEMP TRIGGER protect_primary BEFORE DELETE ON files
	WHEN OLD.tool='codex' AND json_extract(OLD.cursor,'$.Session')='`+usage.Digest(up.salt, "codex", "root-private")+`'
	BEGIN SELECT RAISE(ABORT,'unexpected full replay'); END;`)
	check(t, err)
	status, err := up.Status(ctx, usage.Codex)
	check(t, err)
	if !status.NeedsRegroup {
		t.Fatal("v3 cache used without migration")
	}
	if p := scan(t, up, usage.Codex); p.Changed != 2 {
		t.Fatal("wrong upgrade scope", p)
	}
	if scan(t, up, usage.Codex).Changed != 0 || scan(t, up, usage.Claude).Changed != 0 || sum(t, up) != before {
		t.Fatal("repeated migration or changed totals")
	}
	status, err = up.Status(ctx, usage.Codex)
	check(t, err)
	if status.NeedsRegroup {
		t.Fatal("upgrade never completes")
	}
	initial, err := up.Reports(ctx, now)
	check(t, err)
	if got := initial.Activity.ByTool[usage.Codex]; got.Questions != 1 || got.Total() != 150 || got.BackgroundTokens != 30 {
		t.Fatal("stale child after migration", got)
	}
	appendText(t, child, linkedTurn("r-next", "q", "review", now, 40))
	if scan(t, up, usage.Codex).Changed != 1 {
		t.Fatal("missing append")
	}
	next, err := up.Reports(ctx, now)
	check(t, err)
	if got := next.Activity.ByTool[usage.Codex]; got.Questions != 1 || got.Total() != 210 || got.BackgroundTokens != 90 {
		t.Fatal("lost child cursor", got)
	}
}

func TestArchivedLinkCoversAllCopiesOfThePhysicalTurn(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	check(t, s.Enable(ctx, usage.Codex, ""))
	save(t, home, ".codex/sessions/rollout-user.jsonl", mainHeader+linkedTurn("q", "q", "main", now.Add(-time.Minute), 100))
	// A newer copy has a correction, but a stripped header. Only the
	// older archive establishes that this physical thread is a review.
	updated := `{"type":"session_meta","payload":{"id":"same-review"}}` + "\n" + linkedTurn("r", "", "review", now.Add(-time.Second), 40)
	save(t, home, ".codex/sessions/rollout-review.jsonl", updated)
	scan(t, s, usage.Codex)
	if sum(t, s) != 180 {
		t.Fatal("wrong initial accounting")
	}
	save(t, home, ".codex/archived_sessions/rollout-review.jsonl", reviewHeader("same-review")+linkedTurn("r", "q", "review", now.Add(-2*time.Second), 10))
	scan(t, s, usage.Codex)
	r, err := s.Reports(ctx, now)
	check(t, err)
	if len(r.Activity.Sessions) != 1 || r.Activity.Total.Questions != 1 || r.Activity.Total.BackgroundTokens != 60 || r.Activity.Total.Total() != 180 || r.Activity.Total.Timed != 1 {
		t.Fatal("newer copy lost its attachment", r.Activity.Total)
	}
}
