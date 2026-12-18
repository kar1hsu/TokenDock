// Package usage translates local usage records into comparable token counts.
// It deliberately has no dependency on the desktop framework.
package usage

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
	"unicode"
)

type Tool string

const (
	Codex   Tool = "codex"
	Claude  Tool = "claude"
	Gravity Tool = "antigravity"
)

var Tools = [...]Tool{Codex, Claude, Gravity}

func (t Tool) Name() string {
	switch t {
	case Codex:
		return "Codex"
	case Claude:
		return "Claude Code"
	case Gravity:
		return "Antigravity"
	}
	return "未知工具"
}

func (t Tool) Valid() bool { return t == Codex || t == Claude || t == Gravity }

const AutoReviewModel = "codex-auto-review"

// Only Codex's explicit approval model is excluded from pricing.
// A parent thread, an unknown price or a similar name is not sufficient.
func IsSystemReview(tool Tool, model string) bool {
	return tool == Codex && (strings.EqualFold(model, AutoReviewModel) || strings.EqualFold(model, "openai/"+AutoReviewModel))
}

// Missing distinguishes optional fields a client omitted from measured zeros.
type Missing uint8

const (
	NoRead Missing = 1 << iota
	NoWrite
	NoReason
)

// Counts includes cached input in Input and reasoning in Output.
type Counts struct {
	Input, Output, Read, Write, Reason int64
	Missing                            Missing
}

func (c Counts) Total() int64 { return c.Input + c.Output }
func (c Counts) Plus(v Counts) Counts {
	return Counts{c.Input + v.Input, c.Output + v.Output, c.Read + v.Read, c.Write + v.Write, c.Reason + v.Reason, c.Missing | v.Missing}
}
func (c Counts) minus(v Counts) Counts {
	d := Counts{c.Input - v.Input, c.Output - v.Output, c.Read - v.Read, c.Write - v.Write, c.Reason - v.Reason, c.Missing | v.Missing}
	// If either baseline has no breakdown, a difference is not measurable.
	if d.Missing&NoRead != 0 {
		d.Read = 0
	}
	if d.Missing&NoWrite != 0 {
		d.Write = 0
	}
	if d.Missing&NoReason != 0 {
		d.Reason = 0
	}
	return d
}

type Project struct {
	ID, Name string
}

type Record struct {
	At      int64 // Unix milliseconds in UTC
	Tool    Tool
	Model   string
	Project Project
	Counts
	Partial bool
	Fast    bool
	custom  *Prices
	synced  *SyncedPrice
}

// A set of records with the same ID represents one response. A modern Codex
// response and a legacy snapshot may also refer to the same turn.
type Event struct {
	Record
	ID, Turn string
	Rank     int
	Legacy   bool
}

type Cursor struct {
	Session, Turn, Model string
	Fast                 bool   `json:",omitempty"`
	RootSession          string `json:",omitempty"` // only for linked Codex background threads
	HasOrigin            bool   `json:",omitempty"`
	Project              Project
	Previous             *Counts
	Fork                 bool
	Start                bool
	Window               *TurnWindow  `json:",omitempty"`
	Claude               *ClaudeClock `json:",omitempty"`
	Item                 *ItemWindow  `json:",omitempty"`
}

type Parser struct {
	Tool   Tool
	Salt   string
	Cursor Cursor
	// Timing may accompany a completion record without an additional
	// accounting event. It is valid until the next call to Parse.
	Timing *Timing
	// Message is a speed observation, never an additional accounting event.
	Message *MessageTiming
	// Boundary carries a clock or an explicit link to a foreground answer.
	Boundary *Boundary
	// Origin is the directory used for navigation, separate from the
	// actual working directory of each accounting event.
	Origin *SessionOrigin
	// Step exists only while matching an explicit, finished model response.
	Step *PlannerStep
}

type PlannerStep struct {
	Index, Input int64
}

func Digest(salt string, fields ...string) string {
	h := sha256.New()
	h.Write([]byte(salt))
	for _, f := range fields {
		h.Write([]byte{0})
		h.Write([]byte(f))
	}
	return hex.EncodeToString(h.Sum(nil)[:16])
}

func safeLabel(s string, limit int) string {
	if len(s) > limit*4 {
		return ""
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return ""
		}
	}
	if len([]rune(s)) > limit {
		return ""
	}
	return strings.TrimSpace(s)
}

func modelName(s string) string {
	s = safeLabel(s, 96)
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(" .-_:/()@", r) {
			return ""
		}
	}
	return s
}

func (p *Parser) event(at int64, id string, counts Counts) *Event {
	return &Event{Record: Record{At: at, Tool: p.Tool, Model: p.Cursor.Model, Project: p.Cursor.Project, Counts: counts, Fast: p.Cursor.Fast}, ID: id, Turn: p.group()}
}

// Bucket groups historical usage by local hour. It never includes request
// IDs, absolute paths, or unstructured content.
type Bucket struct {
	Tool    Tool
	Model   string
	Project Project
	Day     string
	Hour    int
	Totals
	Partial bool
}

// Bucket prices a single record before it can be combined with its neighbours.
func (r Record) Bucket(at time.Time) Bucket {
	return Bucket{Tool: r.Tool, Model: r.Model, Project: r.Project, Day: at.Format(time.DateOnly), Hour: at.Hour(), Totals: r.Totals(), Partial: r.Partial}
}

type Interval int

const (
	Today Interval = 1
	Week  Interval = 7
	Month Interval = 30
)

type Filter struct {
	Days           Interval
	Tool           Tool
	Project, Model string
}

type Report struct {
	Totals
	System    SystemUsage
	Slots     []Totals
	Recorded  []bool
	ByTool    map[Tool]Totals
	ByModel   map[string]Totals
	ByProject map[Project]Totals
	Partial   bool
}

// SystemUsage tracks the subset included in totals but excluded from cost and generation clocks.
type SystemUsage struct {
	Counts
	Partial bool
}

func (s *SystemUsage) add(c Counts, partial bool) {
	s.Counts = s.Counts.Plus(c)
	s.Partial = s.Partial || partial
}

func (f Filter) Report(data []Bucket, now time.Time) Report {
	if f.Days != Today && f.Days != Week && f.Days != Month {
		f.Days = Week
	}
	slots := int(f.Days)
	if f.Days == Today {
		slots = 24
	}
	r := Report{Slots: make([]Totals, slots), Recorded: make([]bool, slots), ByTool: make(map[Tool]Totals), ByModel: make(map[string]Totals), ByProject: make(map[Project]Totals)}
	days := map[string]int{}
	for i := 0; i < int(f.Days); i++ {
		days[now.AddDate(0, 0, -i).Format(time.DateOnly)] = int(f.Days) - 1 - i
	}
	for _, b := range data {
		ix, ok := days[b.Day]
		if !ok || f.Tool != "" && b.Tool != f.Tool || f.Project != "" && b.Project.ID != f.Project || f.Model != "" && b.Model != f.Model {
			continue
		}
		if f.Days == Today {
			if b.Hour < 0 || b.Hour >= 24 {
				continue
			}
			ix = b.Hour
		}
		if IsSystemReview(b.Tool, b.Model) {
			r.System.add(b.Counts, b.Partial)
		}
		r.Recorded[ix] = true
		r.Slots[ix] = r.Slots[ix].Plus(b.Totals)
		r.Totals = r.Totals.Plus(b.Totals)
		r.ByTool[b.Tool] = r.ByTool[b.Tool].Plus(b.Totals)
		r.ByModel[b.Model] = r.ByModel[b.Model].Plus(b.Totals)
		r.ByProject[b.Project] = r.ByProject[b.Project].Plus(b.Totals)
		r.Partial = r.Partial || b.Partial
	}
	return r
}
