package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/monitor"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

func tap(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(label, err)
	}
}

func answerLabel(a usage.Answer) string {
	return "查看问答 " + time.UnixMilli(a.Last).Local().Format("01/02 15:04:05")
}

func TestOverviewAndTrayUseSharedQuestion(t *testing.T) {
	stamp := time.Date(2026, 12, 12, 17, 21, 45, 0, time.Local)
	d := demo(stamp)
	root := t.TempDir()
	app := desktop{v: newView(), prefFile: filepath.Join(root, "menubar")}
	app.initScope()
	v := app.v
	v.apply(d)
	main := ui.NewTester(v.main, 1040, 712)
	tray := ui.NewTester(v.panel, popW, popH)
	expect := func(scope usage.Scope, value int64) {
		t.Helper()
		main.Frame()
		tray.Frame()
		sel := v.live.Peek().Activity.Resolve(v.focus.Peek())
		if sel.Scope != scope || sel.Total() != value || !tray.HasText(number(value)) || !main.HasText(focusTitle(sel)) {
			t.Fatalf("scope=%d total=%d; tray %v", sel.Scope, sel.Total(), tray.Texts())
		}
	}
	sel := d.Activity.Resolve(usage.Focus{})
	sess := sel.Session
	expect(usage.Latest, sel.Total())
	if main.HasText("时间范围") || main.HasText("近 7 天") || tray.HasText("今日用量") {
		t.Fatal("time bucket in answer view")
	}
	tap(t, tray, "当前会话")
	expect(usage.Conversation, sess.Total())
	snapshot(t, "session", main.Image())
	snapshot(t, "tray-session", tray.Image())
	tap(t, main, "全局")
	expect(usage.Global, d.Activity.Total.Total())
	snapshot(t, "global", main.Image())
	snapshot(t, "tray-global", tray.Image())
	if readScope(filepath.Join(root, "scope")) != usage.Global {
		t.Fatal("scope not saved")
	}
	other := d.Activity.Sessions[1]
	tap(t, main, "会话 "+sessionTitle(&other)+" "+localStamp(other.Last))
	expect(usage.Conversation, other.Total())
	chosen := other.Answers[2]
	tap(t, main, answerLabel(chosen))
	expect(usage.Latest, chosen.Total())
	if v.focus.Peek().Session != other.ID || v.focus.Peek().Turn != chosen.ID {
		t.Fatal("wrong answer pinned")
	}
	// New answers in other sessions and period changes cannot steal focus.
	next := *d
	next.Time = d.Time.AddDate(0, 0, 45)
	next.Rows = nil
	next.Recent = nil
	next.Activity = &usage.Activity{Sessions: append([]usage.Session(nil), d.Activity.Sessions...), ByTool: d.Activity.ByTool, Total: d.Activity.Total}
	v.apply(&next)
	v.period.Set(2)
	expect(usage.Latest, chosen.Total())
	tap(t, tray, "全局")
	expect(usage.Global, d.Activity.Total.Total())
	tap(t, tray, "单次问答")
	expect(usage.Latest, chosen.Total())
	tap(t, tray, "回到最新")
	expect(usage.Latest, sel.Total())
	if v.focus.Peek() != (usage.Focus{}) {
		t.Fatal("follow mode did not reset pins")
	}
	tap(t, main, "当前会话")
	expect(usage.Conversation, sess.Total())
	// Keep session identifiers and the example UI out of the saved preference.
	v.sample()
	main.Frame()
	tap(t, main, "全局")
	if v.sampleFocus.Peek().Scope != usage.Global || v.focus.Peek().Scope != usage.Conversation {
		t.Fatal("preview changed live scope")
	}
	tray.Frame()
	if !tray.HasText(number(sess.Total())) {
		t.Fatal(tray.Texts())
	}
	raw, err := os.ReadFile(filepath.Join(root, "scope"))
	if err != nil || string(raw) != "session" {
		t.Fatal("unexpected scope data", err)
	}
	restarted := desktop{v: newView(), prefFile: app.prefFile}
	restarted.initScope()
	if restarted.v.focus.Peek() != (usage.Focus{Scope: usage.Conversation}) {
		t.Fatal("wrong persisted scope")
	}
}

func TestActivityScrollAndSelectionAcrossNewAnswer(t *testing.T) {
	now := time.Date(2026, 12, 12, 17, 21, 0, 0, time.Local)
	d := demo(now)
	var b usage.ActivityBuilder
	add := func(session, n int) {
		at := now.Add(time.Duration(n-101-session*1000) * time.Second).UnixMilli()
		sample := usage.Sample{Record: usage.Record{Tool: usage.Codex, At: at, Project: usage.Project{ID: fmt.Sprint(session), Name: fmt.Sprintf("Project %02d", session)}, Counts: usage.Counts{Input: int64(500 + n), Output: 50}}}
		b.Add(fmt.Sprintf("session-%d", session), usage.Boundary{Turn: fmt.Sprintf("q%d", n), Duration: 1000, End: at}, sample)
	}
	for id := 0; id < 30; id++ {
		add(id, 1)
	}
	for n := 2; n <= 99; n++ {
		add(0, n)
	}
	d.Activity = b.Build()
	v := newView()
	v.apply(d)
	main := ui.NewTester(v.main, 1040, 712)
	// Both independently virtualized lists must stay where the user left them.
	main.Scroll(ui.Point{X: 122, Y: 500}, 0, 3600)
	main.Scroll(ui.Point{X: 514, Y: 526}, 0, 5900)
	sessionEnd := "Project 29"
	answerEnd := answerLabel(d.Activity.Sessions[0].Answers[98])
	sy, ay := rowY(t, main, sessionEnd), rowY(t, main, answerEnd)
	if sy < 615 || ay < 615 {
		t.Fatal("did not reach bottom", sy, ay)
	}
	tap(t, main, answerEnd)
	pin := v.focus.Peek()
	if pin.Turn != "q1" || !main.HasText("Project 00 · 第 1 问") {
		t.Fatal("did not pin", pin)
	}
	newer := *d
	newer.RateTime = now.Add(time.Minute)
	v.apply(&newer)
	main.Frame()
	if rowY(t, main, answerEnd) != ay || rowY(t, main, sessionEnd) != sy {
		t.Fatal("list jumped on refresh")
	}
	add(0, 100)
	newest := newer
	newest.Activity = b.Build()
	v.apply(&newest)
	main.Frame()
	if rowY(t, main, answerEnd) != ay || rowY(t, main, sessionEnd) != sy || v.focus.Peek() != pin || !main.HasText("Project 00 · 第 1 问") {
		t.Fatal("new answer moved pinned row")
	}
	tap(t, main, "回到最新")
	if rowY(t, main, answerLabel(newest.Activity.Sessions[0].Answers[0])) > 480 || rowY(t, main, "Project 00") > 200 || !main.HasText("Project 00 · 第 100 问") {
		t.Fatal("could not return to latest")
	}
}

func TestUntimedQuestionDoesNotBorrowRates(t *testing.T) {
	d := demo(time.Now())
	var b usage.ActivityBuilder
	sample := usage.Sample{Record: usage.Record{Tool: usage.Gravity, At: d.Time.UnixMilli(), Counts: usage.Counts{Input: 600, Output: 10, Missing: usage.NoRead | usage.NoReason}}}
	b.Add("s", usage.Boundary{}, sample)
	d.Activity = b.Build()
	v := newView()
	v.apply(d)
	main := ui.NewTester(v.main, 880, 610)
	tray := ui.NewTester(v.panel, popW, popH)
	if !main.HasText("缺少问答标识") || !tray.HasText("查看会话合计") {
		t.Fatal("unassigned event displayed as a question", main.Texts())
	}
	tap(t, tray, "查看会话合计")
	main.Frame()
	if !main.HasText("610") || !tray.HasText("610") {
		t.Fatal(tray.Texts())
	}
	if s, tip := scopedTrayText(d, v.focus.Peek()); !s.tokens || s.consumed != "610" || s.generated != "" || strings.Contains(tip, "tok/min") {
		t.Fatal(s, tip)
	}
	sample.At++
	b.Add("s", usage.Boundary{Turn: "q"}, sample)
	updated := *d
	updated.Activity = b.Build()
	v.apply(&updated)
	main.Frame()
	tap(t, main, "单次问答")
	tray.Frame()
	if !main.HasText("610") || !main.HasText("未计时") || !tray.HasText("610") || main.HasText("1,220") {
		t.Fatal(main.Texts())
	}
	if m, _ := scopedTrayText(&updated, v.focus.Peek()); m != (menuSpeed{consumed: "610", tokens: true}) {
		t.Fatal(m)
	}
	if a, u, _ := (menuSpeed{consumed: "610", tokens: true}).rows(); a != "610" || u != "tok" {
		t.Fatal(a, u)
	}
	tap(t, main, answerLabel(updated.Activity.Sessions[0].Answers[0]))
	v.apply(&monitor.Snapshot{})
	main.Frame()
	tray.Frame()
	if v.focus.Peek().Turn != "" || tray.HasText("610") || main.HasText("610") {
		t.Fatal("selection survived revocation")
	}
}
