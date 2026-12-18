package desktop

import (
	"fmt"
	"maps"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

// Display labels never replace the stable ID used for grouping or selection.
type sessionRow struct {
	*usage.Session
	tag string
}

func localTag(id string) string {
	return "#" + strings.ToUpper(usage.Digest("local-session-label", id)[:5])
}

func sessionRows(a *usage.Activity) []sessionRow {
	if a == nil {
		return nil
	}
	type label struct {
		tool           usage.Tool
		project, title string
		minute         int64
	}
	count := make(map[label]int)
	for i := range a.Sessions {
		s := &a.Sessions[i]
		count[label{s.Tool, s.Home.ID, s.Title, s.Last / 60000}]++
	}
	rows := make([]sessionRow, len(a.Sessions))
	for i := range a.Sessions {
		s := &a.Sessions[i]
		rows[i].Session = s
		if count[label{s.Tool, s.Home.ID, s.Title, s.Last / 60000}] > 1 {
			rows[i].tag = localTag(s.ID)
		}
	}
	return rows
}

type sessionGroup struct {
	project usage.Project
	title   string
	rows    []sessionRow
}

type sessionTree struct {
	groups []sessionGroup
}

// Sessions are already in activity order. First occurrence orders the
// groups by recency across tools, with unassigned sessions always last.
func groupSessions(a *usage.Activity) *sessionTree {
	tree := &sessionTree{}
	byID := make(map[string]int)
	names := make(map[string]int)
	for _, item := range sessionRows(a) {
		home := item.Home
		i, ok := byID[home.ID]
		if !ok {
			i = len(tree.groups)
			byID[home.ID] = i
			tree.groups = append(tree.groups, sessionGroup{project: home, title: sessionTitle(item.Session)})
			names[home.Name]++
		}
		g := &tree.groups[i]
		g.rows = append(g.rows, item)
	}
	if i, ok := byID["unknown"]; ok {
		unknown := tree.groups[i]
		copy(tree.groups[i:], tree.groups[i+1:])
		tree.groups[len(tree.groups)-1] = unknown
	}
	for i := range tree.groups {
		g := &tree.groups[i]
		if names[g.title] > 1 && g.project.ID != "unknown" {
			g.title += " " + localTag(g.project.ID)
		}
	}
	return tree
}

type navigationRow struct {
	key      string
	title    string
	count    int
	open     bool
	sameName bool
	sessionRow
}

func (tree *sessionTree) visible(active string, prefs map[string]bool) []navigationRow {
	out := make([]navigationRow, 0, len(tree.groups))
	for _, g := range tree.groups {
		id := g.project.ID
		open, set := prefs[id]
		if !set {
			open = id == active
		}
		out = append(out, navigationRow{key: "project/" + id, title: g.title, count: len(g.rows), open: open,
			sameName: g.title != g.project.Name && id != "unknown"})
		if open {
			for _, item := range g.rows {
				out = append(out, navigationRow{key: item.ID, title: g.title, sessionRow: item})
			}
		}
	}
	return out
}

func (c *scopeView) sessionList() {
	tree := ui.NewMemo(func() *sessionTree { return groupSessions(c.book.Get()) })
	active := ui.NewMemo(func() string {
		sel := c.selection.Get()
		if sel.Scope == usage.Global {
			f := c.focus.Get()
			f.Scope = usage.Latest
			sel = c.book.Get().Resolve(f)
		}
		if sel.Session != nil {
			return sel.Session.Home.ID
		}
		return ""
	})
	b := c.browsing()
	prefs := b.openProjects
	initial := b.sidebar == nil
	if initial {
		b.sidebar = ui.NewScrollState()
	}
	setOpen := func(id string, open bool) {
		next := maps.Clone(prefs.Peek())
		if cur := active.Peek(); cur != "" {
			if _, set := next[cur]; !set {
				next[cur] = true
			}
		}
		next[id] = open
		prefs.Set(next)
	}
	ui.Row().Style(row, s.Height(60), s.NoShrink(true), s.PaddingX(4)).Children(func() {
		word("项目", 17, s.Semibold, ink)
		ui.Text(func() string { return number(int64(len(tree.Get().groups))) }).Style(caption, num)
		ui.Spacer()
		c.follow()
	})
	visible := func() []navigationRow { return tree.Get().visible(active.Get(), prefs.Get()) }
	var list *ui.ListElement[navigationRow, string]
	list = ui.List(visible, func(item navigationRow) string { return item.key }, func(item navigationRow, r ui.ListRow) {
		if item.Session == nil {
			item.projectHeader(func() {
				i := r.Index()
				setOpen(strings.TrimPrefix(item.key, "project/"), !item.open)
				if !item.open {
					list.ScrollTo(i+1, 0)
				}
			})
			return
		}
		c.sessionButton(item)
	}).RowHeight(48).RowStyle(scrollInset).Header(func(item navigationRow) bool { return item.Session == nil }).
		KeepOffset(func() bool { return b.sidebar.Y() == 0 }).Style(scrollArea, s.Basis(0))
	list.Label("会话列表").ScrollbarStyle(scrollBar).TrackScroll(b.sidebar)
	reveal := func(session *usage.Session) {
		if session == nil {
			return
		}
		for i, item := range tree.Peek().visible(session.Home.ID, prefs.Peek()) {
			if item.key == session.ID {
				list.ScrollTo(max(0, i-1), s.Start)
				return
			}
		}
	}
	if initial && !b.revealLatest.Peek() {
		reveal(c.selection.Peek().Session)
	}
	ui.Watch(b.revealLatest.Get, func(show, _ bool) {
		if !show {
			return
		}
		b.revealLatest.Set(false)
		x := c.book.Peek().Resolve(usage.Focus{})
		if x.Session != nil {
			setOpen(x.Session.Home.ID, true)
			reveal(x.Session)
		}
	})
}

func (item navigationRow) projectHeader(toggle func()) {
	disclosure, label := chevron, "展开项目 "
	if item.open {
		disclosure, label = expandedIcon, "收起项目 "
	}
	hint := fmt.Sprintf("%s · %d 个会话", item.title, item.count)
	if item.sameName {
		hint += "\n同名目录用短码区分。可在「项目 → 项目别名」设置相同别名合并统计。"
	}
	ui.Box().Style(s.Width(s.Fill), s.Height(48), s.Background(paper), s.Justify(s.Center)).Children(func() {
		b := ui.ButtonBase().Label(label+item.title).Tooltip(hint).
			Style(row, s.Height(36), s.Width(s.Fill), s.PaddingX(5), s.Gap(7), s.Radius(8), s.TextColor(muted), s.Hover(s.Background(field))).OnClick(toggle)
		b.Children(func() {
			icon(disclosure, 12)
			icon(folderIcon, 16)
			word(item.title, 13, s.Semibold, ink).Style(equal)
			word(number(int64(item.count)), 11, s.Medium, muted).Style(num, s.NoShrink(true), s.PaddingX(4))
		})
	})
}

func (c *scopeView) sessionButton(item navigationRow) {
	on := func() bool { sel := c.selection.Get().Session; return sel != nil && sel.ID == item.ID }
	full := item.title
	if item.tag != "" {
		full += " " + item.tag
	}
	name := item.Tool.Name()
	if item.Title != "" {
		name = item.Title
		full = name + " · " + full
	}
	stamp := localStamp(item.Last)
	n := fmt.Sprintf("%d 问", item.Questions)
	if item.Questions == 0 {
		n = "仅合计"
	}
	b := ui.ButtonBase().Label("会话 "+full+" "+item.Tool.Name()+" "+stamp).Style(row, s.Height(46), s.Width(s.Fill), s.Padding(0, 10, 0, 28), s.Gap(8), s.Radius(8),
		s.Hover(s.Background(field)), s.When(on, s.Background(tint), s.Hover(s.Background(tint)))).
		Tooltip(item.Tool.Name() + " · " + full + "\n开始于 " + time.UnixMilli(item.First).Local().Format("2006/01/02 15:04:05") + "\n" + n + " · " + totalText(item.Metrics, number) + " tokens" + backgroundHint(item.Metrics)).
		OnClick(func() {
			turn := c.browsing().answerView(item.ID).turn
			c.choose(usage.Focus{Scope: usage.Conversation, Session: item.ID, Turn: turn})
		})
	b.Children(func() {
		toolIcon(item.Tool, 24)
		ui.Column().Style(equal, s.Gap(3)).Children(func() {
			ui.Row().Style(row, s.Gap(5)).Children(func() {
				word(name, 12, s.Medium, ink).Style(equal, s.When(on, s.TextColor(accent)))
				word(n, 11, s.Regular, muted).Style(num, s.NoShrink(true))
			})
			ui.Row().Style(row, s.Gap(4)).Children(func() {
				word(stamp, 11, s.Regular, muted).Style(num)
				ui.Spacer()
				if item.tag != "" && item.Title == "" {
					word(item.tag, 10, s.Medium, muted).Style(num).Tooltip("同一时间的独立会话，本机区分码")
				} else {
					word(totalText(item.Metrics, short), 11, s.Regular, muted).Style(num)
				}
			})
		})
	})
}
