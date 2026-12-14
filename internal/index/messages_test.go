package index

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kar1hsu/TokenDock/internal/usage"
	"github.com/klauspost/compress/zstd"
)

func timedMessage(at time.Time, id string) string {
	return fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"turn_id":"T","type":"item_completed","item":{"type":"AgentMessage","id":%q,"content":[{"text":"PRIVATE_REPLY"}]},"started_at_ms":%d,"completed_at_ms":%d,"content_token_count":16}}`+"\n", at.UTC().Format(time.RFC3339Nano), id, at.UnixMilli()-500, at.UnixMilli())
}

func TestIndependentMessageIndex(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	check(t, s.Enable(ctx, usage.Codex, ""))
	now := time.Now().UTC().Truncate(time.Minute).Add(-30 * time.Second)
	total := func() int64 {
		buckets, err := s.Buckets(ctx, now)
		check(t, err)
		return usage.Filter{Days: usage.Month}.Report(buckets, now).Total()
	}
	msg := timedMessage(now.Add(-5*time.Second), "msg-private")
	data := ctxLine + `{"type":"response_item","payload":{"type":"function_call"}}` + "\n" + msg
	path := save(t, home, ".codex/sessions/rollout-msg.jsonl", data)
	find := func(at time.Time) []usage.Sample {
		rows, err := s.Recent(ctx, at)
		check(t, err)
		return rows
	}
	scan(t, s, usage.Codex)
	got := find(now)
	if len(got) != 1 || got[0].Tool != usage.Codex || got[0].Model != "gpt-5" || got[0].Project.Name != "Example" || got[0].Total() != 0 || got[0].MessageTokens != 16 || got[0].GenerationMS != 500 || total() != 0 {
		t.Fatal("expected only timing", got)
	}
	if len(find(now.Add(-6*time.Second))) != 0 || len(find(now.Add(usage.RateHistory-5*time.Second))) != 0 {
		t.Fatal("message outside window")
	}
	entry := strings.Replace(record, "2026-12-11T16:00:00Z", now.Add(-2*time.Second).Format(time.RFC3339Nano), 1) + "\n"
	appendText(t, path, msg+entry)
	enc, err := zstd.NewWriter(nil)
	check(t, err)
	archive := enc.EncodeAll([]byte(data+entry), nil)
	enc.Close()
	save(t, home, ".codex/archived_sessions/rollout-msg.jsonl.zst", string(archive))
	scan(t, s, usage.Codex)
	check(t, s.SetAlias(ctx, got[0].Project.ID, "Work"))
	got = find(now)
	cur := (usage.Filter{Project: "alias/Work", Model: "gpt-5"}).Rates(got, now).Current()
	if speed, ok := cur.Generation(); !ok || speed != 32 || len(got) != 2 || cur.Timed != 1 || cur.Responses != 1 || cur.Total() != 120 || total() != 120 {
		t.Fatal("duplicate or incorrect attribution", cur, got)
	}
	var bad int
	check(t, s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM message_times WHERE instr(message_id,'msg-private')>0 OR instr(message_id,'PRIVATE_REPLY')>0`).Scan(&bad))
	if bad != 0 {
		t.Fatal("raw message data retained")
	}
	// Leaving the trend must not erase a past answer's generation clock.
	_, err = s.db.ExecContext(ctx, "UPDATE message_times SET at=?", now.Add(-usage.RateHistory).UnixMilli())
	check(t, err)
	if p := scan(t, s, usage.Codex); p.Changed != 0 {
		t.Fatal("unexpected reread", p)
	}
	check(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM message_times").Scan(&bad))
	if bad != 2 || total() != 120 || len(find(now)) != 1 {
		t.Fatal("historical timing leaked into the live trend or was lost", bad)
	}
	fresh := timedMessage(now.Add(-time.Second), "msg-new")
	appendText(t, path, fresh)
	scan(t, s, usage.Codex)
	if len(find(now)) != 2 {
		t.Fatal("missing fresh timing")
	}
	check(t, s.Pause(ctx, usage.Codex))
	if len(find(now)) != 0 || total() != 120 {
		t.Fatal("paused timing should be hidden")
	}
	check(t, s.Clear(ctx, usage.Codex))
	check(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM message_times").Scan(&bad))
	if bad != 0 || total() != 0 {
		t.Fatal("incomplete removal")
	}
	original, err := os.ReadFile(path)
	check(t, err)
	if string(original) != data+msg+entry+fresh {
		t.Fatal("original modified")
	}
}

func TestRebuildAllQuestionBoundariesOnce(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	check(t, s.Enable(ctx, usage.Codex, ""))
	stamp := time.Now().UTC().Truncate(time.Minute).Add(-30 * time.Second)
	msg := timedMessage(stamp, "latest")
	expired := timedMessage(stamp.Add(-usage.RateHistory), "expired")
	entry := strings.Replace(record, "2026-12-11T16:00:00Z", stamp.Format(time.RFC3339Nano), 1) + "\n"
	path := save(t, home, ".codex/sessions/rollout-active.jsonl", ctxLine+expired+msg+entry)
	cold := save(t, home, ".codex/sessions/rollout-cold.jsonl", ctxLine+expired)
	past := stamp.Add(-2 * time.Hour)
	check(t, os.Chtimes(cold, past, past))
	scan(t, s, usage.Codex)
	aliases, err := s.Aliases(ctx)
	check(t, err)
	check(t, s.SetAlias(ctx, aliases[0].Project.ID, "Existing"))
	// Simulate 0.1.1 keeping its accounting table and incremental cursors.
	_, err = s.db.ExecContext(ctx, `DROP TABLE turn_info; DROP TABLE message_times;
    UPDATE files SET version=1;
    INSERT INTO generation_times(tool,file_id,event_id,elapsed_ms) SELECT tool,file_id,event_id,1000 FROM events`)
	check(t, err)
	check(t, s.Close())
	next, err := Open(filepath.Join(home, "local # data"), home)
	check(t, err)
	defer next.Close()
	if p := scan(t, next, usage.Codex); p.Total != 2 || p.Changed != 2 {
		t.Fatal("wrong upgrade scope", p)
	}
	if p := scan(t, next, usage.Codex); p.Changed != 0 {
		t.Fatal("repeated backfill", p)
	}
	var count int
	check(t, next.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM message_times").Scan(&count))
	if count != 3 {
		t.Fatal("missing historical messages", count)
	}
	recent, err := next.Recent(ctx, stamp)
	check(t, err)
	for _, row := range recent {
		if row.MessageTokens == 0 && row.GenerationMS != 0 {
			t.Fatal("an old turn estimate survived recovery of its message clock", row)
		}
	}
	cur := (usage.Filter{Project: "alias/Existing"}).Rates(recent, stamp).Current()
	if n, ok := cur.Generation(); !ok || n != 32 || cur.Timed != 1 || cur.Total() != 120 || cur.Responses != 1 {
		t.Fatal("backfill changed totals or alias", recent)
	}
	appendText(t, path, timedMessage(stamp.Add(time.Second), "next"))
	if p := scan(t, next, usage.Codex); p.Changed != 1 {
		t.Fatal("append skipped", p)
	}
	recent, err = next.Recent(ctx, stamp.Add(time.Second))
	check(t, err)
	cur = (usage.Filter{}).Rates(recent, stamp.Add(time.Second)).Current()
	if cur.Timed != 2 || cur.Total() != 120 {
		t.Fatal("incorrect cursor after upgrade", recent)
	}
}

func TestUpgradeIncludesOldMessagesAndResumesPartialWrite(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	check(t, s.Enable(ctx, usage.Codex, ""))
	stamp := time.Now().UTC().Truncate(time.Minute).Add(-30 * time.Second)
	path := save(t, home, ".codex/sessions/rollout-tail.jsonl", ctxLine+timedMessage(stamp, "outside-tail"))
	// A sparse synthetic line places the first reply beyond the old 16 MiB tail.
	f, err := os.OpenFile(path, os.O_WRONLY, 0600)
	check(t, err)
	_, err = f.Seek(17<<20, 0)
	check(t, err)
	pending := timedMessage(stamp.Add(2*time.Second), "pending")
	_, err = f.WriteString("\n" + timedMessage(stamp.Add(time.Second), "in-tail") + pending[:48])
	check(t, err)
	check(t, f.Close())
	scan(t, s, usage.Codex)
	_, err = s.db.ExecContext(ctx, "DELETE FROM message_times; UPDATE files SET version=1")
	check(t, err)
	appendText(t, path, pending[48:])
	scan(t, s, usage.Codex)
	rows, err := s.Recent(ctx, stamp.Add(2*time.Second))
	check(t, err)
	if len(rows) != 3 || rows[0].At != stamp.UnixMilli() || rows[1].At != stamp.Add(time.Second).UnixMilli() || rows[2].At != stamp.Add(2*time.Second).UnixMilli() ||
		rows[0].Model != "gpt-5" || rows[1].Project.Name != "Example" {
		t.Fatal("lost context or old message", rows)
	}
	if p := scan(t, s, usage.Codex); p.Changed != 0 {
		t.Fatal("partial write not consumed", p)
	}
}
