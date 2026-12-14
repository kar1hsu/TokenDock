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
	v.navigate(overview)
	main := ui.NewTester(v.main, 1040, 712)
	tray := ui.NewTester(v.panel, popW, popH)
	expect := func(scope usage.Scope, value int64) {
		t.Helper()
		main.Frame()
		tray.Frame()
		sel := v.live.Peek().Activity.Resolve(v.focus.Peek())
		if sel.Scope != scope || sel.Total() != value || !tray.HasText(number(value)) || !main.HasText(focusTitle(sel, d.Activity)) {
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
	tap(t, main, "展开项目 "+sessionTitle(&other))
	tap(t, main, "会话 "+sessionTitle(&other)+" "+other.Tool.Name()+" "+localStamp(other.Last))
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
	v.tabs[trends].setPeriod(2)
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
	clicks(t, main, "用量总览", "全局")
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
	v.navigate(overview)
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
	// Switching tabs while still following must restore the reader's
	// position independently of the latest answer selected above.
	clicks(t, main, "项目统计", "用量总览")
	if rowY(t, main, sessionEnd) != sy || rowY(t, main, answerEnd) != ay || !main.HasText("回到最新") {
		t.Fatal("following lost reading position")
	}
	tap(t, main, "展开项目 "+sessionEnd)
	lastSession := d.Activity.Sessions[len(d.Activity.Sessions)-1]
	main.Frame()
	if r, ok := main.Find("会话 " + sessionEnd + " Codex " + localStamp(lastSession.Last)); !ok || r.Y+r.H > 713 {
		t.Fatalf("opening last project did not reveal its first session %+v", r)
	}
	tap(t, main, "收起项目 "+sessionEnd)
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
	v.navigate(overview)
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
	if s, tip := scopedTrayText(d, v.focus.Peek()); s.total != "610" || s.generated != "" || strings.Contains(tip, "tok/min") {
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
	if m, _ := scopedTrayText(&updated, v.focus.Peek()); m != (menuSpeed{total: "610"}) {
		t.Fatal(m)
	}
	if a, u, _ := (menuSpeed{total: "610"}).rows(); a != "610" || u != "tok" {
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
func TestCompareWholeAnswers(t *testing.T) {
	d := demo(time.Date(2026, 12, 12, 17, 21, 45, 0, time.Local))
	v := newView()
	v.apply(d)
	v.navigate(overview)
	main := ui.NewTester(v.main, 1040, 712)
	tap(t, main, "逐问生成速度")
	if !main.HasText("生成速度 · tok/s") || !main.HasText("对比第 100 问") || main.HasText("本分钟") {
		t.Fatal("wrong axis", main.Texts())
	}
	snapshot(t, "comparison", main.Image())
	main.SetScale(2)
	snapshot(t, "comparison@2x", main.Image())
	main.SetScale(1)
	tap(t, main, "上一组")
	tap(t, main, "对比第 89 问")
	if v.focus.Peek().Turn != d.Activity.Sessions[0].Answers[11].ID || !main.HasText("Orbit API · 第 89 问") {
		t.Fatal("bar failed to pin answer", main.Texts())
	}
	tap(t, main, "逐问预估费用")
	if !main.HasText("预估费用 · USD") || !main.HasText("对比第 89 问") {
		t.Fatal("lost selection")
	}
	tap(t, main, "逐问用量")
	tap(t, main, "下一组")
	if !main.HasText("Token 总量 · tok") || !main.HasText("对比第 100 问") {
		t.Fatal("wrong page")
	}
	tap(t, main, "逐问列表")
	if r, ok := main.Find(answerLabel(d.Activity.Sessions[0].Answers[11])); !ok || r.Y >= 712 {
		t.Fatal("pinned answer out of sight", r)
	}
	tap(t, main, "回到最新")
	tap(t, main, "逐问预估费用")
	snapshot(t, "compare-cost", main.Image())
	if len(main.Untracked()) > 0 {
		t.Fatalf("untracked %v", main.Untracked())
	}
}
func TestCostOnlyAnswerAndCompactWindow(t *testing.T) {
	d := demo(time.Date(2026, 12, 12, 17, 21, 45, 0, time.Local))
	v := newView()
	v.apply(d)
	v.navigate(overview)
	picked := d.Activity.Sessions[1]
	if picked.Tool != usage.Claude {
		t.Fatal("expected sample with a known turn clock")
	}
	v.focus.Set(usage.Focus{Session: picked.ID, Turn: picked.Answers[0].ID})
	main := ui.NewTesterWith(v.main, 880, 610, ui.TesterOptions{Dark: true})
	main.SetTitleBar(ui.TitleBar{Height: 56, Right: 138, Bottom: 56})
	main.Frame()
	menu, tip := scopedTrayText(d, v.focus.Peek())
	if menu.generated != "" || menu.total == "" || strings.Contains(tip, "tok/s") || !main.HasText("未计时") {
		t.Fatal("borrowed generation from a different session", menu, tip)
	}
	if title, ok := main.Find("更多选项"); !ok || title.X+title.W > 880-138 {
		t.Fatal("window controls overlap", title)
	}
	gen, hasGen := main.Find("生成速度")
	use, hasUse := main.Find("Token 总量")
	if !hasGen || !hasUse || gen.X >= use.X {
		t.Fatal("generation did not stay on the left", gen, use)
	}
	snapshot(t, "answer-untimed", main.Image())
	tap(t, main, "逐问生成速度")
	snapshot(t, "comparison-untimed", main.Image())
	tap(t, main, "对比第 98 问")
	if v.focus.Peek().Turn != picked.Answers[1].ID {
		t.Fatal("untimed answer not selectable")
	}
	tap(t, main, "全局")
	snapshot(t, "global-compact", main.Image())
}

func TestBackgroundSubtotalAndSameNameSelection(t *testing.T) {
	now := time.Date(2026, 12, 12, 19, 2, 41, 0, time.Local)
	d := demo(now)
	var b usage.ActivityBuilder
	main := usage.Sample{Record: usage.Record{Tool: usage.Codex, At: now.UnixMilli(), Model: "example-model", Project: usage.Project{ID: "p", Name: "TokenDock"},
		Counts: usage.Counts{Input: 1_234_567_890, Read: 1_101_190_070, Output: 127_006_145, Reason: 11_102_900}}}
	first := usage.Boundary{Turn: "one", End: main.At, Duration: 35000}
	b.Add("user-one", first, main)
	b.Add("user-one", first, usage.Sample{Record: usage.Record{At: main.At, Tool: usage.Codex}, GenerationMS: 500, MessageTokens: 30})
	main.At--
	b.Add("user-two", usage.Boundary{Turn: "two"}, main)
	for i := 0; i < 5; i++ {
		extra := usage.Sample{Record: usage.Record{At: now.UnixMilli(), Tool: usage.Codex, Model: "review", Counts: usage.Counts{Input: 90, Output: 10}}}
		b.Add(fmt.Sprintf("review-%d", i), usage.Boundary{Turn: "r", RootSession: "user-one", RootTurn: "one"}, extra)
	}
	d.Activity = b.Build()
	v := newView()
	v.apply(d)
	v.navigate(overview)
	panel := ui.NewTester(v.panel, popW, popH)
	screen := ui.NewTester(v.main, 880, 610)
	tags := sessionRows(d.Activity)
	if len(tags) != 2 || tags[0].tag == "" || tags[0].tag == tags[1].tag || !screen.HasText(tags[0].tag) || !screen.HasText(tags[1].tag) {
		t.Fatal("identical session names", screen.Texts())
	}
	if !screen.HasText("其中后台") || !screen.HasText("500") || !screen.HasText("·  5 个后台任务") || !panel.HasText("其中后台") || !panel.HasText("500") {
		t.Fatal("missing spend subset", screen.Texts(), panel.Texts())
	}
	if menu, tip := scopedTrayText(d, v.focus.Peek()); menu.generated != "60" || !strings.Contains(tip, "后台任务 500") {
		t.Fatal("tray totals", menu, tip)
	}
	snapshot(t, "background-small", screen.Image())
	snapshot(t, "background-tray", panel.Image())
	tap(t, screen, "会话 TokenDock "+tags[1].tag+" Codex "+localStamp(tags[1].Last))
	panel.Frame()
	if v.focus.Peek().Session != tags[1].ID || panel.HasText("其中后台") || screen.HasText("其中后台") {
		t.Fatal("mixed independent sessions")
	}
	tap(t, screen, "全局")
	panel.Frame()
	if !screen.HasText("500") || !panel.HasText("500") || !screen.HasText("2 个会话   ·   2 次问答   ·   已开启来源") {
		t.Fatal("global totals", screen.Texts())
	}
}

func TestGroupedSessionNavigationAndModels(t *testing.T) {
	now := time.Date(2026, 12, 12, 17, 21, 0, 0, time.Local)
	d := demo(now)
	var b usage.ActivityBuilder
	add := func(tool usage.Tool, thread, turn, project, model string, ago int) {
		at := now.Add(-time.Duration(ago) * time.Minute).UnixMilli()
		p := usage.Project{ID: project, Name: project}
		if project == "same-name" {
			p.Name = "Studio"
		}
		b.Add(thread, usage.Boundary{Turn: turn, End: at, Duration: 6000}, usage.Sample{
			Record: usage.Record{Tool: tool, At: at, Project: p, Model: model, Counts: usage.Counts{Input: 1200, Output: 55}}})
	}
	add(usage.Codex, "c1", "q1", "Studio", "primary", 3)
	add(usage.Codex, "c1", "q2", "Other", "later", 1)
	add(usage.Claude, "c2", "q1", "Studio", "claude", 2)
	add(usage.Codex, "c3", "q1", "same-name", "primary", 4)
	add(usage.Gravity, "g1", "q1", "", "alpha", 0)
	add(usage.Gravity, "g1", "q1", "", "beta", 0)
	d.Activity = b.Build()
	tree := groupSessions(d.Activity)
	if len(tree.groups) != 3 || len(tree.groups[0].rows) != 2 || tree.groups[0].rows[0].Tool != usage.Codex || tree.groups[0].rows[1].Tool != usage.Claude || tree.groups[1].title == tree.groups[0].title || tree.groups[2].title != "未归属项目" {
		t.Fatal("wrong group order, identity or grouping")
	}
	v := newView()
	v.apply(d)
	v.navigate(overview)
	tt := ui.NewTester(v.main, 1040, 712)
	if tt.HasText("多个模型") || tt.HasText("多个项目") || !tt.HasText("+1") || !tt.HasText("未归属项目 · 第 1 问") || !tt.HasText("alpha") || !strings.Contains(strings.Join(tt.Texts(), " "), "alpha / beta") {
		t.Fatal("missing per-question models", tt.Texts())
	}
	tap(t, tt, "收起项目 未归属项目")
	title := tree.groups[0].title
	tap(t, tt, "展开项目 "+title)
	tap(t, tt, "会话 "+title+" Codex 12/12 17:20")
	if !tt.HasText(title+" · 2 次问答") || !tt.HasText("primary") || !tt.HasText("later") {
		t.Fatal(tt.Texts())
	}
	tap(t, tt, answerLabel(tree.groups[0].rows[0].Answers[0]))
	if !strings.Contains(strings.Join(tt.Texts(), " "), "later   ·   Other") {
		t.Fatal("missing individual directory", tt.Texts())
	}
	pin := v.focus.Peek()
	tap(t, tt, "用量趋势")
	tap(t, tt, "用量总览")
	next := *d
	next.Activity = b.Build()
	v.apply(&next)
	tt.Frame()
	if v.focus.Peek() != pin {
		t.Fatal("refresh changed selection")
	}
	if _, ok := tt.Find("展开项目 未归属项目"); !ok {
		t.Fatal("manual collapse lost")
	}
	if _, ok := tt.Find("收起项目 " + title); !ok {
		t.Fatal("manual expansion lost")
	}
	tap(t, tt, "回到最新")
	if _, ok := tt.Find("收起项目 未归属项目"); !ok || !tt.HasText("+1") {
		t.Fatal("could not return to hidden session")
	}
}

func TestSourceNotesExplainSkippedBaselines(t *testing.T) {
	d := demo(time.Date(2026, 12, 12, 17, 21, 0, 0, time.Local))
	src := d.Sources[usage.Codex]
	src.ForkBases, src.Resets, src.NonUsage = 3, 2, 12
	d.Sources[usage.Codex] = src
	v := newView()
	v.apply(d)
	v.navigate(sources)
	screen := ui.NewTester(v.main, 1040, 712)
	notes, details := sourceNotes(src)
	if !screen.HasText(notes) || !strings.Contains(details, "差额无法确认") || screen.HasText("部分数据") {
		t.Fatal("baselines flagged as broken records", screen.Texts())
	}
	snapshot(t, "source-notes", screen.Image())
	src.Issues = 4
	if status, _ := statusOf(src); status != "4 条记录无法核算" {
		t.Fatal(status)
	}
	d.Sources[usage.Codex] = src
	if coverage(d, usage.Report{}, "") == "" {
		t.Fatal("real error was hidden")
	}
}

func TestReturnToLatestRevealsLastUnknownGroup(t *testing.T) {
	now := time.Date(2026, 12, 12, 17, 21, 0, 0, time.Local)
	d := demo(now)
	var b usage.ActivityBuilder
	for i := range 40 {
		id := fmt.Sprintf("Repo %02d", i)
		b.Add(id, usage.Boundary{Turn: "one"}, usage.Sample{Record: usage.Record{Tool: usage.Codex, At: now.Add(-time.Duration(i+1) * time.Minute).UnixMilli(), Project: usage.Project{ID: id, Name: id}, Counts: usage.Counts{Input: 30}}})
	}
	b.Add("newest", usage.Boundary{Turn: "one"}, usage.Sample{Record: usage.Record{Tool: usage.Gravity, At: now.UnixMilli(), Counts: usage.Counts{Input: 55}}})
	d.Activity = b.Build()
	v := newView()
	v.apply(d)
	v.navigate(overview)
	tt := ui.NewTester(v.main, 1040, 712)
	latest := "会话 未归属项目 Antigravity 12/12 17:21"
	visible := func() {
		t.Helper()
		tt.Frame()
		if r, ok := tt.Find(latest); !ok || r.Y < 116 || r.Y+r.H > 710 {
			t.Fatalf("latest row outside visible area %+v", r)
		}
	}
	visible()
	tap(t, tt, "收起项目 未归属项目")
	tt.Scroll(ui.Point{X: 124, Y: 452}, 0, -3000)
	tap(t, tt, "展开项目 Repo 00")
	tap(t, tt, "会话 Repo 00 Codex 12/12 17:20")
	tap(t, tt, "回到最新")
	visible()
}

func TestStableSpeedColumns(t *testing.T) {
	d := demo(time.Date(2026, 12, 12, 17, 21, 45, 0, time.Local))
	v := newView()
	v.apply(d)
	v.navigate(overview)
	main := ui.NewTester(v.main, 1040, 712)
	tray := ui.NewTester(v.panel, popW, popH)
	positions := func(tt *ui.Tester) [2]float32 {
		t.Helper()
		tt.Frame()
		a, ok := tt.Find("生成速度")
		b, ok2 := tt.Find("Token 总量")
		if !ok || !ok2 || a.X >= b.X {
			t.Fatal("missing or reordered metrics", a, b)
		}
		return [2]float32{a.X, b.X}
	}
	x, y := positions(main), positions(tray)
	for _, session := range d.Activity.Sessions[:3] {
		for _, scope := range []usage.Scope{usage.Conversation, usage.Latest, usage.Global} {
			v.focus.Set(usage.Focus{Session: session.ID, Scope: scope})
			if positions(main) != x || positions(tray) != y {
				t.Fatalf("moved headings for %s, scope %d", session.Tool, scope)
			}
			if scope == usage.Conversation && session.Tool == usage.Claude {
				if !main.HasText("未计时") || !tray.HasText("未计时") {
					t.Fatal("generation duration was guessed")
				}
				snapshot(t, "session-untimed", main.Image())
				snapshot(t, "panel-untimed", tray.Image())
			}
		}
	}
}
