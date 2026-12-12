package desktop

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/monitor"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

func clicks(t *testing.T, tt *ui.Tester, labels ...string) {
	t.Helper()
	for _, label := range labels {
		tap(t, tt, label)
	}
}

func TestDisclosureAndReturnFromSources(t *testing.T) {
	for _, page := range []int{models, projects} {
		t.Run(sections[page], func(t *testing.T) {
			d := longReport()
			v := newView()
			v.apply(d)
			tt := ui.NewTesterWith(v.main, 880, 610, ui.TesterOptions{Dark: page == projects})
			tab := v.tabs[page]
			name := sections[page]
			clicks(t, tt, name, "近 30 天")
			first := rowY(t, tt, "展开 Item 01")
			clicks(t, tt, "展开 Item 01")
			if v.page.Peek() != page || !tt.HasText("明细输出") || v.tabs[trends].filter.Peek() != (usage.Filter{}) {
				t.Fatal("opening a row changed a report")
			}
			if y := rowY(t, tt, "收起 Item 01"); y != first {
				t.Fatalf("unnecessary scroll on first open %.1f", y)
			}
			clicks(t, tt, "收起 Item 01")
			tt.Scroll(ui.Point{X: 400, Y: 399}, 0, 3000)
			clicks(t, tt, "展开 Item 14")
			tt.Frame()
			card, ok := tt.Find("Item 14 趋势明细")
			if !ok || card.Y+card.H > 611 || card.Y < first+53 {
				t.Fatalf("last disclosure or its header is clipped %+v", card)
			}
			clicks(t, tt, "明细输出", name, "近 30 天", "筛选", "应用筛选")
			snapshot(t, "expanded-"+name, tt.Image())
			stable := func() {
				t.Helper()
				if v.page.Peek() != page || tab.period.Peek() != 2 || !tt.HasText("输出 Token趋势") || rowY(t, tt, "Item 14 趋势明细") != card.Y {
					t.Fatal("lost expanded row, metric or scroll offset", tt.Texts())
				}
			}
			stable()
			clicks(t, tt, "用量趋势", "近 7 天", "查看 Codex", name)
			stable()
			clicks(t, tt, "数据来源", "返回"+name)
			stable()
			if page == projects {
				clicks(t, tt, "项目别名")
				snapshot(t, "alias-modal", tt.Image())
				tt.Key(0, ui.KeyEscape)
				stable()
			}
			// A new leader should not reorder the table during inspection.
			next := *d
			next.Rows = append([]usage.Bucket(nil), d.Rows...)
			next.Rows[13].Output = 1234567
			v.apply(&next)
			tt.Frame()
			stable()
			if !tt.HasText("1,235,567") {
				t.Fatal("stale expanded totals")
			}
			clicks(t, tt, "收起 Item 14")
			if _, ok := tt.Find("Item 14 趋势明细"); ok {
				t.Fatal("row did not collapse")
			}
			if u := tt.Untracked(); len(u) != 0 {
				t.Fatal(u)
			}
		})
	}
}

func TestFilterDraftAndPageIsolation(t *testing.T) {
	d := demo(time.Date(2026, 12, 12, 17, 21, 45, 0, time.Local))
	v := newView()
	v.apply(d)
	tt := ui.NewTester(v.main, 1040, 712)
	tray := ui.NewTester(v.panel, popW, popH)
	tab := v.tabs[trends]
	clicks(t, tt, "用量趋势", "查看今日总量", "筛选", "筛选工具", "Claude Code")
	if tab.filter.Peek() != (usage.Filter{}) || !tt.HasText("应用筛选") {
		t.Fatal("draft was applied prematurely")
	}
	tt.Key(0, ui.KeyEscape)
	if tt.HasText("应用筛选") || tab.filter.Peek() != (usage.Filter{}) {
		t.Fatal("escape did not cancel")
	}
	clicks(t, tt, "筛选", "筛选模型", "gpt-5.3-codex", "取消")
	if tab.filter.Peek() != (usage.Filter{}) {
		t.Fatal("draft was not discarded")
	}
	clicks(t, tt, "筛选", "筛选工具", "Codex", "筛选项目", "Orbit API", "应用筛选")
	want := usage.Filter{Tool: usage.Codex, Project: "Orbit API"}
	if f := tab.filter.Peek(); f != want {
		t.Fatal("bad applied filter", f)
	}
	clicks(t, tt, "筛选", "全部重置")
	tt.ClickAt(ui.Point{X: 360, Y: 314})
	if tt.HasText("应用筛选") || tab.filter.Peek() != want {
		t.Fatal("outside click committed a reset")
	}
	clicks(t, tt, "查看今日总量", "近 7 天", "查看输出 Token趋势", "近 30 天", "近 30 天")
	if tab.history.Peek() != outputView || !tt.HasText("返回总量") {
		t.Fatal("period changed chart choice")
	}
	clicks(t, tt, "模型分析", "今日", "筛选", "筛选工具", "Antigravity", "应用筛选")
	if v.tabs[models].filter.Peek().Tool != usage.Gravity || !tt.HasText("gemini-3-pro") || tt.HasText("gpt-5.3-codex") {
		t.Fatal("model tab filtering failed")
	}
	clicks(t, tt, "用量趋势")
	clicks(t, tray, "打开面板")
	tt.Frame()
	if v.page.Peek() != trends || tab.filter.Peek() != want || tab.period.Peek() != 2 || !tt.HasText("输出 Token趋势") {
		t.Fatal("lost report when window resumed")
	}
	clicks(t, tt, "实时")
	if !tt.HasText("今日累计用量") {
		t.Fatal("live chart changed on return")
	}
	clicks(t, tt, "重置", "筛选", "筛选工具", "Codex", "筛选模型", "gemini-3-pro", "应用筛选")
	if !tt.HasText("清除筛选") || tt.HasText("管理来源") {
		t.Fatal("wrong empty state")
	}
	clicks(t, tt, "清除筛选")
	if v.tabs[models].filter.Peek().Tool != usage.Gravity || tab.filter.Peek() != (usage.Filter{}) {
		t.Fatal("reset spread across pages")
	}
	if u := tt.Untracked(); len(u) != 0 {
		t.Fatal(u)
	}
}

func TestStableLiveMetricAndToolClicks(t *testing.T) {
	d := demo(time.Date(2026, 12, 12, 17, 21, 45, 0, time.Local))
	v := newView()
	v.apply(d)
	v.navigate(trends)
	tt := ui.NewTester(v.main, 880, 610)
	tab := v.tabs[trends]
	for _, m := range []measure{inputView, outputView, readView} {
		label := "查看" + m.title() + "趋势"
		clicks(t, tt, label, label, "实时")
		if tab.period.Peek() != livePeriod || tab.liveMode.Peek() != m || !tt.HasText(m.title()+" · 今日累计") {
			t.Fatal("live chart changed range", m)
		}
	}
	snapshot(t, "cumulative-detail", tt.Image())
	clicks(t, tt, "查看今日总量", "查看输出 Token趋势", "返回总量")
	if !tt.HasText("今日累计用量") {
		t.Fatal("did not restore the cumulative chart")
	}
	timeBox, _ := tt.Find("时间范围")
	y := rowY(t, tt, "查看 Claude Code")
	for _, tool := range usage.Tools {
		clicks(t, tt, "查看 "+tool.Name())
		if now, _ := tt.Find("时间范围"); now != timeBox {
			t.Fatalf("date controls moved %+v -> %+v", timeBox, now)
		}
		if rowY(t, tt, "查看 Claude Code") != y || tab.filter.Peek().Tool != tool || v.page.Peek() != trends {
			t.Fatal("tool rows moved or changed tab")
		}
		if tool == usage.Claude {
			snapshot(t, "tool-filter", tt.Image())
		}
	}
	clicks(t, tt, "查看 Antigravity")
	if tab.filter.Peek().Tool != "" {
		t.Fatal("second tap should deselect")
	}
	clicks(t, tt, "查看 Codex", "显示全部工具")
	if tab.filter.Peek().Tool != "" {
		t.Fatal("did not clear tool")
	}
}

func TestScopedSourceDialog(t *testing.T) {
	v := newView()
	d := longReport()
	v.apply(d)
	tt := ui.NewTester(v.main, 880, 610)
	var sent []monitor.Command
	v.send = func(c monitor.Command) bool { sent = append(sent, c); return true }
	clicks(t, tt, "用量趋势", "查看 Codex", "数据来源", "清除 Claude Code")
	snapshot(t, "clear-modal", tt.Image())
	tt.Key(0, ui.KeyEscape)
	if tt.HasText("确认清除") || len(sent) != 0 {
		t.Fatal("dialog escaped incorrectly")
	}
	clicks(t, tt, "清除 Claude Code", "确认清除", "返回用量趋势")
	if v.tabs[trends].filter.Peek().Tool != usage.Codex || len(sent) != 1 || sent[0].Tool != usage.Claude || sent[0].Action != monitor.Clear {
		t.Fatal("unrelated source changed", sent)
	}
	// An unavailable tool in the table is a status, never a shortcut.
	empty, _ := tt.Find("Claude Code")
	tt.ClickAt(ui.Point{X: empty.X + 2, Y: empty.Y + 4})
	if v.page.Peek() != trends || v.tabs[trends].filter.Peek().Tool != usage.Codex {
		t.Fatal("clicked inactive row")
	}
}

func TestPerSessionSelectionAndComparison(t *testing.T) {
	d := demo(time.Date(2026, 12, 12, 17, 21, 45, 0, time.Local))
	v := newView()
	v.apply(d)
	tt := ui.NewTester(v.main, 1040, 712)
	tray := ui.NewTester(v.panel, popW, popH)
	s1 := d.Activity.Sessions[0]
	name1 := "会话 " + sessionTitle(&s1) + " " + s1.Tool.Name() + " " + localStamp(s1.Last)
	name2 := "会话 " + sessionTitle(&s1) + " Claude Code 12/12 17:15"
	clicks(t, tt, "用量总览", "逐问生成速度", "上一组", "对比第 89 问")
	pin := v.focus.Peek()
	if pin.Turn != s1.Answers[11].ID {
		t.Fatal("wrong pin")
	}
	prev, _ := tt.Find("上一组")
	clicks(t, tt, "下一组")
	clicks(t, tt, "逐问列表", "逐问生成速度")
	if !tt.HasText("对比第 100 问") {
		t.Fatal("switching modes reset comparison page")
	}
	if current, _ := tt.Find("上一组"); current != prev {
		t.Fatal("paging controls moved")
	}
	clicks(t, tt, "上一组", "用量趋势", "用量总览", "全局", "单次问答")
	if !tt.HasText("对比第 89 问") || v.focus.Peek() != pin {
		t.Fatal("lost comparison on return")
	}
	clicks(t, tt, name2, "逐问用量", "上一组", name1, name1, "单次问答")
	if !tt.HasText("生成速度 · tok/s") || !tt.HasText("对比第 89 问") || v.focus.Peek() != pin {
		t.Fatal("session switch lost answer or mode")
	}
	clicks(t, tt, "逐问列表")
	if r, ok := tt.Find(answerLabel(s1.Answers[11])); !ok || r.Y >= 712 {
		t.Fatal("bar selection outside list")
	}
	tt.Scroll(ui.Point{X: 512, Y: 508}, 0, 6500)
	last := answerLabel(s1.Answers[len(s1.Answers)-1])
	y := rowY(t, tt, last)
	clicks(t, tt, "项目统计", "用量总览", "用量总览", "全局", "单次问答", name2, name1, "单次问答")
	if rowY(t, tt, last) != y || v.focus.Peek() != pin {
		t.Fatal("scroll offset was forced back to the pin")
	}
	clicks(t, tt, "模型分析")
	tray.Frame()
	clicks(t, tray, "回到最新", "打开面板")
	tt.Frame()
	if v.page.Peek() != models {
		t.Fatal("tray navigation changed the page")
	}
	clicks(t, tt, "用量总览")
	if v.focus.Peek() != (usage.Focus{}) || rowY(t, tt, answerLabel(s1.Answers[0])) > 475 {
		t.Fatal("explicit return to latest was not applied")
	}
	if u := tt.Untracked(); len(u) != 0 {
		t.Fatal(u)
	}
}

func TestPreviewPreservesLiveBrowsing(t *testing.T) {
	v := newView()
	v.apply(longReport())
	tt := ui.NewTester(v.main, 1040, 712)
	clicks(t, tt, "项目统计", "近 30 天", "展开 Item 01", "明细缓存读取")
	live := v.browsing
	v.sample()
	tt.Frame()
	clicks(t, tt, "项目统计", "今日", "用量总览", "全局", "退出示例")
	if v.browsing != live || v.focus.Peek() != (usage.Focus{}) || v.page.Peek() != projects {
		t.Fatal("example changed live controls")
	}
	if !tt.HasText("缓存读取趋势") || v.tabs[projects].period.Peek() != 2 {
		t.Fatal("lost live disclosure")
	}
}

func TestMultipleDisclosuresStayLocal(t *testing.T) {
	v := newView()
	d := demo(time.Date(2026, 12, 12, 17, 21, 45, 0, time.Local))
	v.apply(d)
	tt := ui.NewTester(v.main, 1040, 712)
	clicks(t, tt, "模型分析", "展开 gpt-5.3-codex")
	snapshot(t, "model-detail", tt.Image())
	tt.SetScale(2)
	snapshot(t, "model-detail@2x", tt.Image())
	tt.SetScale(1)
	clicks(t, tt, "明细今日总量", "展开 claude-sonnet-4-6")
	tt.Frame()
	if len(v.tabs[models].details) != 2 || v.tabs[models].details["gpt-5.3-codex"].pref.Peek() != cumulative {
		t.Fatal("other disclosure closed or changed")
	}
	clicks(t, tt, "用量趋势", "近 7 天", "模型分析")
	if !tt.HasText("收起 gpt-5.3-codex") || !tt.HasText("收起 claude-sonnet-4-6") {
		t.Fatal("return closed details")
	}
	clicks(t, tt, "项目统计", "近 7 天", "展开 Orbit API", "明细输出")
	snapshot(t, "project-detail", tt.Image())
	tt.SetScale(2)
	snapshot(t, "project-detail@2x", tt.Image())
	tt.SetScale(1)
	clicks(t, tt, "近 30 天")
	if !tt.HasText("收起 Orbit API") || !tt.HasText("输出 Token趋势") || len(v.tabs[models].details) != 2 {
		t.Fatal("date change lost detail")
	}
	clicks(t, tt, "实时", "近 7 天")
	if !tt.HasText("收起 Orbit API") || !tt.HasText("输出 Token趋势") {
		t.Fatal("metric lost during live inspection")
	}
	clicks(t, tt, "筛选", "筛选工具", "Codex", "应用筛选")
	if !tt.HasText("收起 Orbit API") || !tt.HasText("输出 Token趋势") {
		t.Fatal("compatible filter closed active project")
	}
}

func TestStatusPeekSurvivesRefresh(t *testing.T) {
	v := newView()
	d := longReport()
	v.apply(d)
	calls := 0
	v.send = func(c monitor.Command) bool {
		if c.Action == monitor.Refresh {
			calls++
		}
		return true
	}
	tt := ui.NewTester(v.main, 1040, 712)
	clicks(t, tt, "模型分析", "近 7 天", "展开 Item 01", "查看来源状态")
	if v.page.Peek() != models || !tt.HasText("来源状态") {
		t.Fatal("status navigated")
	}
	next := *d
	next.Time = d.Time.Add(time.Minute)
	v.apply(&next)
	tt.Frame()
	if !tt.HasText("17:22:00 更新") || !tt.HasText("管理来源") {
		t.Fatal("snapshot closed popover")
	}
	snapshot(t, "status-popover", tt.Image())
	tt.Key(0, ui.KeyEscape)
	clicks(t, tt, "刷新", "查看来源状态", "管理来源", "返回模型分析")
	if calls != 1 || v.page.Peek() != models || !tt.HasText("收起 Item 01") || v.tabs[models].period.Peek() != 1 {
		t.Fatal("lost context")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatal(u)
	}
}

func TestRenameAndRevokeWithInactiveTabs(t *testing.T) {
	v := newView()
	d := longReport()
	v.apply(d)
	before := d.Aliases[0].GroupID()
	filter := usage.Filter{Tool: usage.Codex, Model: "Item 01", Project: before}
	v.tabs[trends].setFilter(filter)
	tt := ui.NewTester(v.main, 1040, 712)
	clicks(t, tt, "项目统计", "近 7 天", "展开 Item 01", "明细输出", "模型分析")
	after := longReport()
	after.Aliases[0].Title = "Joined"
	group := after.Aliases[0].GroupID()
	after.Rows[0].Project = usage.Project{ID: group, Name: "Joined"}
	v.apply(after)
	tt.Frame()
	filter.Project = group
	if v.tabs[trends].filter.Peek() != filter {
		t.Fatal("alias lost existing dimensions")
	}
	clicks(t, tt, "项目统计")
	if !tt.HasText("收起 Joined") || !tt.HasText("输出 Token趋势") {
		t.Fatal("alias closed disclosure")
	}
	clicks(t, tt, "用量总览", "逐问用量", "上一组", "对比第 89 问", "数据来源")
	v.apply(&monitor.Snapshot{Time: d.Time})
	tt.Frame()
	if v.focus.Peek().Session != "" || len(v.answers) > 0 || len(v.tabs[projects].details) > 0 || v.tabs[trends].filter.Peek() != (usage.Filter{}) {
		t.Fatal("revoked data retained navigation state")
	}
}

func TestTrendDefaultOnLaunch(t *testing.T) {
	d := demo(time.Date(2026, 12, 12, 17, 21, 45, 0, time.Local))
	v := newView()
	tt := ui.NewTester(v.main, 1040, 712)
	if v.page.Peek() != trends {
		t.Fatal("window must open on trends before the first snapshot")
	}
	v.apply(d)
	tt.Frame()
	if v.page.Peek() != trends || v.tabs[trends].period.Peek() != livePeriod || !tt.HasText("生成速度 · tok/s") {
		t.Fatal("expected the realtime trend on launch")
	}
	clicks(t, tt, "用量总览")
	next := *d
	next.RateTime = d.Time.Add(time.Minute)
	v.apply(&next)
	tt.Frame()
	tray := ui.NewTester(v.panel, popW, popH)
	clicks(t, tray, "打开面板")
	if v.page.Peek() != overview {
		t.Fatal("resuming a running window must keep the chosen tab")
	}
}
