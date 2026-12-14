package index

import (
	"bytes"
	"database/sql"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

const gravityRoot = ".gemini/antigravity/"
const gravityTranscript = gravityRoot + "brain/example/.system_generated/logs/transcript_full.jsonl"
const gravityNative = gravityRoot + "conversations/example.db"
const gravityLines = `{"type":"USER_INPUT","step_index":1,"created_at":"2026-12-12T03:59:50Z"}
{"type":"PLANNER_RESPONSE","source":"MODEL","status":"DONE","step_index":2,"created_at":"2026-12-12T03:59:55Z","input_tokens":90,"cache_read_tokens":60,"output_tokens":101,"text":"PRIVATE_TEXT"}
`

func pbInt(field, value uint64) []byte {
	return binary.AppendUvarint(binary.AppendUvarint(nil, field<<3), value)
}

func pbMessage(field uint64, parts ...[]byte) []byte {
	payload := bytes.Join(parts, nil)
	header := binary.AppendUvarint(nil, field<<3|2)
	return append(binary.AppendUvarint(header, uint64(len(payload))), payload...)
}

func pbDuration(field uint64, ms int64) []byte {
	return pbMessage(field, pbInt(1, uint64(ms/1000)), pbInt(2, uint64(ms%1000)*1000000))
}

func plannerMetadata(at int64, ref ...[]byte) []byte {
	return bytes.Join([][]byte{pbDuration(1, at), pbMessage(9, pbInt(2, 90), pbInt(3, 101), pbInt(5, 60)), pbMessage(20, ref...), pbMessage(30, []byte("PRIVATE"))}, nil)
}

func plannerTiming(stream int64) []byte {
	return pbMessage(1, pbDuration(11, 500), pbDuration(12, stream), pbMessage(21, []byte("PRIVATE")))
}

func buildNative(t *testing.T, path string, stream int64) {
	t.Helper()
	check(t, os.MkdirAll(filepath.Dir(path), 0700))
	db, err := sql.Open("sqlite", path)
	check(t, err)
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS steps(idx INTEGER PRIMARY KEY,step_type INTEGER,metadata BLOB);
	CREATE TABLE IF NOT EXISTS gen_metadata(idx INTEGER PRIMARY KEY,data BLOB)`)
	check(t, err)
	_, err = db.Exec("INSERT OR REPLACE INTO steps VALUES(2,15,?)", plannerMetadata(now.UnixMilli()-4750))
	check(t, err)
	_, err = db.Exec("INSERT OR REPLACE INTO gen_metadata VALUES(0,?)", plannerTiming(stream))
	check(t, err)
	check(t, db.Close())
}

func TestGravityMatchedMetadataReadOnly(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	check(t, err)
	path := filepath.Join(dir, "private # test.db")
	buildNative(t, path, 2000)
	check(t, os.Chmod(path, 0400))
	info, err := nativeStat(path)
	check(t, err)
	before, err := os.ReadFile(path)
	check(t, err)
	steps := []plannerResponse{{id: "local", step: 2, at: now.UnixMilli() - 5000, input: 90, read: 60, output: 101, hasRead: true}}
	clocks, err := nativeClocks(t.Context(), path, info, steps)
	check(t, err)
	if len(clocks) != 1 || clocks[0] != (usage.Timing{EventID: "local", Clock: usage.StreamClock, Millis: 2000, FirstMS: 500}) {
		t.Fatal(clocks)
	}
	other := steps[0]
	other.id = "duplicate"
	clocks, err = nativeClocks(t.Context(), path, info, append(steps, other))
	check(t, err)
	if len(clocks) > 0 {
		t.Fatal("ambiguous generation reference", clocks)
	}
	after, err := os.ReadFile(path)
	check(t, err)
	files, err := os.ReadDir(filepath.Dir(path))
	check(t, err)
	if !bytes.Equal(before, after) || len(files) != 1 {
		t.Fatal("native file changed or a sidecar was created")
	}
	for _, suffix := range []string{"-wal", "-journal"} {
		check(t, os.WriteFile(path+suffix, []byte("pending"), 0600))
		if _, err := nativeStat(path); err == nil {
			t.Fatal("opened during write")
		}
		check(t, os.Remove(path+suffix))
	}
}

func TestGravityGrantBackfillAndRevocation(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	if err := s.SetNativeTiming(ctx, true); err == nil {
		t.Fatal("accepted without a source")
	}
	check(t, s.Enable(ctx, usage.Gravity, ""))
	check(t, s.SetNativeTiming(ctx, false))
	save(t, home, gravityTranscript, gravityLines)
	save(t, home, strings.Replace(gravityTranscript, "_full", "", 1), gravityLines)
	checkSpeed := func(want float64) {
		t.Helper()
		r, err := s.Reports(ctx, now)
		check(t, err)
		if r.Activity.Total.Total() != 251 || r.Activity.Total.Questions != 1 || r.Activity.Total.Responses != 1 || len(r.Recent) != 1 || sum(t, s) != 251 {
			t.Fatal("timing changed accounting", r.Activity.Total)
		}
		for _, rate := range []usage.Rate{r.Activity.Total.Rate, r.Activity.Resolve(usage.Focus{}).Rate, usage.Filter{}.Rates(r.Recent, now).Points[usage.RatePoints-2]} {
			v, ok := rate.Generation()
			if v != want || ok != (want > 0) || rate.Timed > 1 {
				t.Fatal("clock", rate, v, ok, want)
			}
			if ms, ok := rate.FirstTokenMS(); ok != (want > 0) || ok && ms != 500 {
				t.Fatal("wait", rate)
			}
		}
	}
	path := filepath.Join(home, gravityNative)
	buildNative(t, path, 2000)
	scan(t, s, usage.Gravity)
	checkSpeed(0)
	check(t, s.SetNativeTiming(ctx, true))
	scan(t, s, usage.Gravity)
	checkSpeed(50)
	st, err := s.Status(ctx, usage.Gravity)
	check(t, err)
	if !st.NativeTiming || st.TimedSteps != 1 || st.EligibleSteps != 1 {
		t.Fatal(st)
	}
	if p := scan(t, s, usage.Gravity); p.Changed != 0 {
		t.Fatal("warm scan replay", p)
	}
	check(t, s.Pause(ctx, usage.Gravity))
	if p := scan(t, s, usage.Gravity); p.Total != 0 {
		t.Fatal(p)
	}
	check(t, s.Enable(ctx, usage.Gravity, ""))
	check(t, s.SetNativeTiming(ctx, false))
	checkSpeed(0)
	for _, table := range []string{"native_sources", "gravity_steps", "gravity_sync", "generation_times"} {
		var n int
		check(t, s.db.QueryRow("SELECT COUNT(*) FROM "+table).Scan(&n))
		if n != 0 {
			t.Fatal("revocation left", table)
		}
	}
	check(t, s.SetNativeTiming(ctx, true))
	scan(t, s, usage.Gravity)
	checkSpeed(50)
	check(t, s.Clear(ctx, usage.Gravity))
	if sum(t, s) != 0 {
		t.Fatal("source retained usage after clearing")
	}
	check(t, s.Enable(ctx, usage.Gravity, ""))
	scan(t, s, usage.Gravity)
	checkSpeed(50)
	if _, err := os.Stat(path); err != nil {
		t.Fatal("client database affected")
	}
}

func TestNativeTimingArrivesAfterTranscript(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	save(t, home, gravityTranscript, gravityLines)
	check(t, s.Enable(ctx, usage.Gravity, ""))
	check(t, s.SetNativeTiming(ctx, true))
	scan(t, s, usage.Gravity)
	first, err := s.Reports(ctx, now)
	check(t, err)
	if first.Activity.Total.Timed != 0 {
		t.Fatal("inferred time from a creation date")
	}
	_, err = s.db.Exec(`CREATE TEMP TRIGGER protect_events BEFORE DELETE ON events BEGIN SELECT RAISE(ABORT,'unexpected replay'); END;`)
	check(t, err)
	path := filepath.Join(home, gravityNative)
	buildNative(t, path, 2500)
	check(t, os.WriteFile(path+"-wal", []byte("busy"), 0600))
	if p := scan(t, s, usage.Gravity); p.Changed != 0 {
		t.Fatal(p)
	}
	check(t, os.Remove(path+"-wal"))
	if p := scan(t, s, usage.Gravity); p.Changed != 1 {
		t.Fatal(p)
	}
	second, err := s.Reports(ctx, now)
	check(t, err)
	if n, ok := second.Activity.Total.Generation(); !ok || n != 40 || first.Activity.Total.Timed != 0 || second.Activity.Total.Totals != first.Activity.Total.Totals {
		t.Fatal("late update", n, ok)
	}
	buildNative(t, path, 5000)
	later := time.Now().Add(time.Second)
	check(t, os.Chtimes(path, later, later))
	scan(t, s, usage.Gravity)
	r, err := s.Reports(ctx, now)
	check(t, err)
	if n, ok := r.Activity.Total.Generation(); !ok || n != 20 {
		t.Fatal("changed clock", n, ok)
	}
}

func TestNativeCorrectedStepWhileBusy(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	path := save(t, home, gravityTranscript, gravityLines)
	native := filepath.Join(home, gravityNative)
	buildNative(t, native, 2000)
	check(t, s.Enable(ctx, usage.Gravity, ""))
	check(t, s.SetNativeTiming(ctx, true))
	scan(t, s, usage.Gravity)
	first, err := s.Reports(ctx, now)
	check(t, err)
	if first.Activity.Total.Timed != 1 {
		t.Fatal("missing initial sample")
	}
	check(t, os.WriteFile(native+"-wal", []byte("busy"), 0600))
	_, response, _ := strings.Cut(gravityLines, "\n")
	appendText(t, path, strings.Replace(response, "PLANNER_RESPONSE", "CHECKPOINT", 1))
	scan(t, s, usage.Gravity)
	st, err := s.Status(ctx, usage.Gravity)
	check(t, err)
	r, err := s.Reports(ctx, now)
	check(t, err)
	if st.EligibleSteps != 0 || r.Activity.Total.Timed != 0 || r.Activity.Total.Total() != 251 {
		t.Fatal("stale planner clock", st, r.Activity.Total)
	}
}

func TestNativeTimingRejectsCustomFoldersAndLinks(t *testing.T) {
	ctx := t.Context()
	s, home := setup(t)
	save(t, home, gravityTranscript, gravityLines)
	check(t, s.Enable(ctx, usage.Gravity, filepath.Join(home, gravityRoot, "brain")))
	if err := s.SetNativeTiming(ctx, true); err == nil {
		t.Fatal("custom folder escaped grant")
	}
	check(t, s.Clear(ctx, usage.Gravity))
	check(t, s.Enable(ctx, usage.Gravity, ""))
	check(t, s.SetNativeTiming(ctx, true))
	target := filepath.Join(home, "elsewhere.db")
	buildNative(t, target, 2000)
	path := filepath.Join(home, gravityNative)
	check(t, os.MkdirAll(filepath.Dir(path), 0700))
	if err := os.Symlink(target, path); err == nil {
		scan(t, s, usage.Gravity)
		if _, err = nativeStat(path); err == nil {
			t.Fatal("followed symlink")
		}
		check(t, os.Remove(path))
	}
	if err := os.Link(target, path); err == nil {
		scan(t, s, usage.Gravity)
		r, err := s.Reports(ctx, now)
		check(t, err)
		if r.Activity.Total.Timed != 0 || r.Activity.Total.Total() != 251 {
			t.Fatal("accepted hardlink or lost transcript")
		}
	}
}
