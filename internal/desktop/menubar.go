package desktop

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Fixed widths keep the other menu extras still as digits change.
// When the answer clock is missing, show the measured count with its unit.
type menuSpeed struct {
	generated, consumed string
	tokens              bool
}

func (m menuSpeed) rows() (top, bottom string, width int) {
	unit := "tok/min"
	if m.tokens {
		unit = "tok"
	}
	switch {
	case m.generated != "" && m.consumed != "":
		return m.generated + " tok/s", m.consumed + " " + unit, 52
	case m.generated != "":
		return m.generated, "tok/s", 32
	case m.consumed != "":
		return m.consumed, unit, 32
	default:
		return "", "", 0
	}
}

// MyGo displays menu bar images at a height of 18 points. One transparent
// 2x template lets AppKit tint both lines together, including on selection.
// Render only when the displayed values change and outside window painting.
func (m menuSpeed) template() []byte {
	top, bottom, width := m.rows()
	if width == 0 {
		return trayImage(true)
	}
	pair := m.generated != "" && m.consumed != ""
	return statusPNG(width, 18, func(p *ui.Painter, b ui.Rect) {
		for i, line := range []string{top, bottom} {
			size := float32(9)
			style := func() s.Attr {
				return s.Of(s.FontSize(size), s.FontWeight(s.Medium), s.FontFeatures("tnum"), s.LetterSpacing(-.1))
			}
			layout := ui.ShapeText(line, style(), 0)
			for layout.Width > b.W-1.5 && size > 6 {
				size -= .25
				layout = ui.ShapeText(line, style(), 0)
			}
			x := (b.W - layout.Width) / 2
			if pair {
				x = b.W - layout.Width - .5
			}
			x = float32(math.Round(float64(2*x))) / 2
			baseline := 7.5 + 8.5*float32(i)
			p.Text(layout, x, baseline-layout.Lines[0].Baseline, black)
		}
	})
}
