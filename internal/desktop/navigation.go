package desktop

import (
	"maps"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/monitor"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

// A plain window activation has no destination. In particular it must not
// clear the report that was open when the user closed the window.
const resumePage = -1

// UI state lives only as long as this window. The preview gets a separate
// set of tabs and scroll positions; it cannot change the live selection.
type browsing struct {
	tabs                  [sources]*reportTab
	sidebar, sourceScroll *ui.ScrollState
	openProjects          *ui.Signal[map[string]bool]
	revealLatest          *ui.Signal[bool]
	answers               map[string]*answerView
}

type answerView struct {
	mode       *ui.Signal[answerMode]
	end        *ui.Signal[int]
	scroll     *ui.ScrollState
	turn       string
	revealTurn bool
}

func newBrowsing() *browsing {
	b := &browsing{
		sourceScroll: ui.NewScrollState(),
		revealLatest: ui.NewSignal(false),
		openProjects: ui.NewSignalFunc(map[string]bool{}, maps.Equal[map[string]bool, map[string]bool]),
		answers:      make(map[string]*answerView),
	}
	for _, page := range []int{trends, models, projects} {
		b.tabs[page] = newReportTab()
	}
	return b
}

func (b *browsing) answerView(id string) *answerView {
	if b.answers[id] == nil {
		b.answers[id] = &answerView{mode: ui.NewSignal(showList), end: ui.NewSignal(0), scroll: ui.NewScrollState()}
	}
	return b.answers[id]
}

func (v *view) liveBrowsing() *browsing {
	if v.saved != nil {
		return v.saved
	}
	return v.browsing
}

func (c *scopeView) browsing() *browsing {
	if c.tray {
		return c.v.liveBrowsing()
	}
	return c.v.browsing
}

// The only navigation action that deliberately moves both lists. Keep
// this request pending if the tray is open on top of another page.
func (c *scopeView) latest() {
	b := c.browsing()
	x := c.book.Peek().Resolve(usage.Focus{})
	if x.Session != nil {
		a := b.answerView(x.Session.ID)
		a.turn, a.revealTurn = "", false
		a.end.Set(0)
		a.scroll.ScrollTo(0, 0)
		b.revealLatest.Set(true)
	}
	c.choose(usage.Focus{})
}

func (v *view) navigate(page int) {
	if page == resumePage {
		return
	}
	previous := v.page.Peek()
	if page == previous && !(page == sources && v.preview.Peek() != nil) {
		return
	}
	if page == sources {
		if v.preview.Peek() != nil {
			v.exitSample()
			previous = v.page.Peek()
		}
		if previous != sources {
			v.sourceBack = previous
		}
	}
	v.page.Set(page)
}

func (v *view) sample() {
	if v.preview.Peek() != nil {
		return
	}
	v.sampleBack = v.page.Peek()
	v.saved, v.browsing = v.browsing, newBrowsing()
	v.sampleFocus.Set(usage.Focus{})
	v.preview.Set(demo(time.Now()))
	v.navigate(overview)
}

func (v *view) exitSample() {
	if v.preview.Peek() == nil {
		return
	}
	if v.saved != nil {
		v.browsing = v.saved
	}
	v.saved = nil
	v.preview.Set(nil)
	v.page.Set(v.sampleBack)
}

// Forget removed sessions even if their tab is hidden. A rate-only
// refresh shares the same activity pointer and never walks the sessions.
func (b *browsing) reconcile(old, now *monitor.Snapshot) {
	if old.Activity != now.Activity && (len(b.answers) > 0 || len(b.openProjects.Peek()) > 0) {
		keep := make(map[string]*answerView)
		open := make(map[string]bool)
		if now.Activity != nil {
			for i := range now.Activity.Sessions {
				session := &now.Activity.Sessions[i]
				if state := b.answers[session.ID]; state != nil {
					if state.turn != "" && !slices.ContainsFunc(session.Answers, func(a usage.Answer) bool { return a.ID == state.turn }) {
						state.turn, state.revealTurn = "", false
					}
					keep[session.ID] = state
				}
				if value, ok := b.openProjects.Peek()[session.Home.ID]; ok {
					open[session.Home.ID] = value
				}
			}
		}
		b.answers = keep
		b.openProjects.Set(open)
	}
	removed := false
	for _, t := range usage.Tools {
		if old.Sources[t].Authorized && !now.Sources[t].Authorized {
			removed = true
		}
	}
	if !removed && slices.Equal(old.Aliases, now.Aliases) {
		return
	}

	// A rename may replace a directory key with a group key. Follow that
	// directory if the old group no longer exists, including on hidden tabs.
	o := options(now)
	ids := make(map[string]string, len(now.Aliases))
	for _, a := range now.Aliases {
		ids[a.Project.ID] = a.GroupID()
	}
	moved := make(map[string]string)
	for _, a := range old.Aliases {
		id := a.GroupID()
		if next := ids[a.Project.ID]; next != "" && next != id && o.nameByID[id] == "" {
			moved[id] = next
		}
	}
	for _, page := range []int{trends, models, projects} {
		tab := b.tabs[page]
		f := tab.filter.Peek()
		if f.Tool != "" && !now.Sources[f.Tool].Authorized {
			f.Tool = ""
		}
		if f.Model != "" && !slices.Contains(o.models, f.Model) {
			f.Model = ""
		}
		if f.Project != "" && o.nameByID[f.Project] == "" {
			f.Project = moved[f.Project]
		}
		if page == projects {
			for oldID, newID := range moved {
				if detail, ok := tab.details[oldID]; ok && tab.details[newID] == nil {
					tab.details[newID] = detail
					tab.order[newID] = tab.order[oldID]
				}
			}
		}
		if removed {
			tab.setFilter(f)
		} else {
			tab.filter.Set(f)
		}
		for id := range tab.order {
			if page == projects && o.nameByID[id] == "" || page == models && !slices.Contains(o.models, id) {
				delete(tab.order, id)
				delete(tab.details, id)
			}
		}
	}
}
