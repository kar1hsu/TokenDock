package desktop

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

func TestOverviewSessionTitles(t *testing.T) {
	d := demo(time.Date(2026, 12, 12, 17, 21, 45, 0, time.Local))
	project := d.Activity.Sessions[0].Home
	labels := map[usage.Tool]string{usage.Codex: "项目负责人", usage.Gravity: "交互设计交接", usage.Claude: "登录逻辑检查"}
	for i := range d.Activity.Sessions {
		item := &d.Activity.Sessions[i]
		if item.Home == project {
			item.Title = labels[item.Tool]
		}
	}
	v := newView()
	v.apply(d)
	v.navigate(overview)
	tt := ui.NewTester(v.main, 1040, 712)
	for _, title := range labels {
		if !tt.HasText(title) {
			t.Fatalf("missing session title %s", title)
		}
	}
	snapshot(t, "session-titles", tt.Image())
	a := d.Activity.Sessions[0]
	tap(t, tt, "会话 "+a.Title+" · "+project.Name+" "+a.Tool.Name()+" "+localStamp(a.Last))
	pinned := v.focus.Peek()
	if pinned.Session != a.ID || pinned.Scope != usage.Conversation {
		t.Fatal("title replaced identity")
	}
	next := *d
	book := *d.Activity
	book.Sessions = append([]usage.Session(nil), d.Activity.Sessions...)
	next.Activity = &book
	book.Sessions[0].Title = strings.Repeat("检查会话列表中的长标题", 6)
	v.apply(&next)
	tt.Frame()
	if !tt.HasText(book.Sessions[0].Title) || tt.HasText(a.Title) || v.focus.Peek() != pinned {
		t.Fatal("rename stale or changed selection")
	}
	small := ui.NewTesterWith(v.main, 880, 610, ui.TesterOptions{Dark: true})
	snapshot(t, "session-titles-small", small.Image())
	tray := ui.NewTester(v.panel, popW, popH)
	if strings.Contains(strings.Join(tray.Texts(), "\n"), "检查会话") {
		t.Fatal("session title shown outside the overview")
	}
	v.apply(d)
	tt.Frame()
	if !tt.HasText(a.Title) {
		t.Fatal("restored snapshot did not restore its own titles")
	}
}

func TestSameMinuteSessionLabels(t *testing.T) {
	s := usage.Session{ID: "one", Tool: usage.Codex, Title: "项目开发"}
	a := &usage.Activity{Sessions: []usage.Session{s, s, s}}
	a.Sessions[1].ID, a.Sessions[2].ID = "two", "three"
	a.Sessions[2].Title = "项目测试"
	rows := sessionRows(a)
	if rows[0].tag == "" || rows[0].tag == rows[1].tag || rows[2].tag != "" {
		t.Fatal("unnecessary or missing local disambiguation")
	}
}
