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

func TestGravitySourceInfo(t *testing.T) {
	now := time.Date(2026, 12, 14, 16, 40, 30, 0, time.Local)
	v := newView()
	var cmds []monitor.Command
	v.send = func(cmd monitor.Command) bool { cmds = append(cmds, cmd); return true }
	d := demo(now)
	delete(d.Sources, usage.Gravity)
	v.apply(d)
	v.page.Set(sources)
	screen := ui.NewTester(v.main, 884, 700)
	if !screen.HasText("使用默认目录时自动关联项目并匹配原生计时") {
		t.Fatal("source scope missing before enable", screen.Texts())
	}
	snapshot(t, "native-consent", screen.Image())
	tap(t, screen, "开启 Antigravity")
	update := func(src monitor.Source, note string) {
		t.Helper()
		next := demo(now)
		next.Sources[usage.Gravity] = src
		v.apply(next)
		screen.Frame()
		if !screen.HasExactText(note) || len(screen.Untracked()) > 0 {
			t.Fatal(screen.Texts(), screen.Untracked())
		}
		for _, label := range []string{"Antigravity 关联项目", "Antigravity 原生计时"} {
			if _, ok := screen.Find(label); ok {
				t.Fatal("unexpected switch", label)
			}
		}
	}
	src := demo(now).Sources[usage.Gravity]
	update(src, "已关联 6 个会话   ·   5 个子任务   ·   原生计时 117 / 120 条回复")
	snapshot(t, "native-enabled", screen.Image())
	src.LinkedTasks, src.TimedSteps, src.EligibleSteps = 0, 0, 0
	update(src, "已关联 6 个会话   ·   暂无可计时回复")
	src.Enabled = false
	update(src, "已关联 6 个会话   ·   暂无可计时回复")
	src.Enabled, src.Folder = true, "/custom/brain"
	update(src, "自选目录仅使用日志内的信息")
	if len(cmds) != 1 || cmds[0].Action != monitor.Enable || cmds[0].Tool != usage.Gravity {
		t.Fatal(cmds)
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
