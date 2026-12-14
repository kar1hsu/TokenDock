package desktop

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/index"
	"github.com/kar1hsu/TokenDock/internal/monitor"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

func TestGravitySourceSwitches(t *testing.T) {
	now := time.Date(2026, 12, 14, 16, 40, 30, 0, time.Local)
	v := newView()
	var cmds []monitor.Command
	v.send = func(cmd monitor.Command) bool { cmds = append(cmds, cmd); return true }
	d := demo(now)
	delete(d.Sources, usage.Gravity)
	v.apply(d)
	v.page.Set(sources)
	screen := ui.NewTester(v.main, 884, 700)
	if !screen.HasText("默认关联项目并开启原生计时，只读本机数据，可分别关闭。") {
		t.Fatal("source scope missing before enable", screen.Texts())
	}
	snapshot(t, "native-consent", screen.Image())
	tap(t, screen, "开启 Antigravity")
	const projects, timing = "Antigravity 关联项目", "Antigravity 原生计时"
	update := func(links, clocks bool) {
		t.Helper()
		next := demo(now)
		src := next.Sources[usage.Gravity]
		src.ProjectLinks, src.NativeTiming = links, clocks
		next.Sources[usage.Gravity] = src
		v.apply(next)
		screen.Frame()
		if screen.Checked(projects) != links || screen.Checked(timing) != clocks ||
			screen.HasText("6 个会话 · 5 个子任务") != links || screen.HasText("117 / 120 条回复") != clocks {
			t.Fatal(screen.Texts())
		}
	}
	update(true, true)
	snapshot(t, "native-enabled", screen.Image())
	anchor, ok := screen.Find(timing)
	if !ok {
		t.Fatal("missing timing switch")
	}
	tap(t, screen, projects)
	update(false, true)
	if r, ok := screen.Find(timing); !ok || r != anchor {
		t.Fatal("timing switch jumped", r, anchor)
	}
	tap(t, screen, timing)
	update(false, false)
	tap(t, screen, projects)
	update(true, false)
	tap(t, screen, timing)
	update(true, true)
	want := []monitor.Action{monitor.Enable, monitor.DisableProjectLinks, monitor.DisableNativeTiming, monitor.EnableProjectLinks, monitor.EnableNativeTiming}
	if len(cmds) != len(want) {
		t.Fatal(cmds)
	}
	for i, a := range want {
		if cmds[i].Action != a || cmds[i].Tool != usage.Gravity {
			t.Fatal(cmds)
		}
	}
	v.send = func(monitor.Command) bool { return false }
	tap(t, screen, timing)
	if !screen.Checked(timing) {
		t.Fatal("rejected edit left an incorrect switch state")
	}
	next := demo(now)
	src := next.Sources[usage.Gravity]
	src.Folder = "/custom/brain"
	next.Sources[usage.Gravity] = src
	v.apply(next)
	screen.Frame()
	if screen.HasText("关联项目") || screen.HasText("原生计时") || len(screen.Untracked()) > 0 {
		t.Fatal(screen.Texts(), screen.Untracked())
	}
}

func TestWorkspaceGroupAndAliasTags(t *testing.T) {
	now := time.Date(2026, 12, 14, 16, 40, 30, 0, time.Local)
	d := demo(now)
	d.Rows, d.Recent, d.Aliases = nil, nil, nil
	var b usage.ActivityBuilder
	projects := []usage.Project{{ID: "first", Name: "Studio"}, {ID: "second", Name: "Studio"}}
	for i, p := range projects {
		d.Aliases = append(d.Aliases, index.Alias{Project: p})
		for j := 0; j < 5; j++ {
			tool, model := usage.Codex, "gpt-5.4"
			if j == 0 || j == 3 {
				tool, model = usage.Gravity, "gemini-3-pro"
			}
			q := fmt.Sprintf("q%d", j)
			id := fmt.Sprintf("session-%d-%d", i, j)
			at := now.Add(-time.Duration(i*10+j) * time.Hour).UnixMilli()
			sample := usage.Sample{Record: usage.Record{Tool: tool, At: at, Model: model, Project: p,
				Counts: usage.Counts{Input: int64(10700 + i*1799 + j*4250), Read: 2500, Output: 241}}, Clock: usage.StreamClock, FirstMS: 530, GenerationMS: 4000}
			b.Add(id, usage.Boundary{Turn: q}, sample)
			d.Rows = append(d.Rows, sample.Bucket(now))
			if i == 0 && j == 3 {
				for n := 0; n < 5; n++ {
					b.Add(fmt.Sprintf("worker-%d", n), usage.Boundary{RootSession: id}, sample)
					d.Rows = append(d.Rows, sample.Bucket(now))
				}
			}
		}
	}
	d.Activity = b.Build()
	tree := groupSessions(d.Activity)
	if len(tree.groups) != 2 || len(tree.groups[0].rows) != 5 || len(tree.groups[1].rows) != 5 {
		t.Fatal("distinct roots merged")
	}
	v := newView()
	v.apply(d)
	v.navigate(overview)
	screen := ui.NewTester(v.main, 1040, 712)
	group := tree.groups[0]
	for _, i := range []int{0, 1, 3} {
		s := group.rows[i]
		tap(t, screen, "会话 "+group.title+" "+s.Tool.Name()+" "+localStamp(s.Last))
		if v.focus.Peek().Session != s.ID {
			t.Fatal("incorrect selection", s.Tool)
		}
	}
	tray := ui.NewTester(v.panel, popW, popH)
	if title := group.title + " · 1 次问答"; !screen.HasText(title) || !tray.HasText(title) {
		t.Fatal("missing matching short code in selected title", title)
	}
	if !screen.HasText("5 个后台任务") {
		t.Fatal("missing background usage explanation", screen.Texts())
	}
	snapshot(t, "workspace-overview", screen.Image())
	for i, g := range tree.groups {
		if g.title != options(d).nameByID[projects[i].ID] {
			t.Fatal("report tag mismatch")
		}
	}
	tap(t, screen, "项目统计")
	tap(t, screen, "项目别名")
	for _, g := range tree.groups {
		if !screen.HasText(g.title) {
			t.Fatal("missing alias tag", g.title)
		}
		if _, ok := screen.Find("编辑 " + g.title); !ok {
			t.Fatal("ambiguous alias button")
		}
	}
	tap(t, screen, "编辑 "+group.title)
	tap(t, screen, "取消")
	if len(screen.Untracked()) > 0 {
		t.Fatal(screen.Untracked())
	}
}
