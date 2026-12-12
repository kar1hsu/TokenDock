package desktop

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

// Each mark has a 32-point design grid. Use the same strokes in the
// toolbar-sized popover and source list instead of nested colored tiles.
func toolColor(t usage.Tool) s.Color {
	switch t {
	case usage.Codex:
		return pair("#3679EC", "#6CA7FF")
	case usage.Claude:
		return pair("#D97353", "#F1916E")
	default:
		return pair("#339C86", "#52CAAC")
	}
}

func toolIcon(t usage.Tool, size int) {
	ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		u := r.W / 32
		x := func(n float32) float32 { return r.X + n*u }
		y := func(n float32) float32 { return r.Y + n*u }
		switch t {
		case usage.Codex:
			var shell ui.Path
			shell.MoveTo(x(8), y(26)).CubeTo(x(-.5), y(25), x(-1), y(13), x(6), y(10)).
				CubeTo(x(8), y(2), x(21), y(1), x(25), y(10)).
				CubeTo(x(34), y(12), x(32), y(25), x(24), y(26)).Close()
			p.FillPathGradient(&shell, ui.LinearGradient{From: s.Hex("#78CCFF"), To: s.Hex("#1767EB"), Angle: 165})
			var prompt ui.Path
			prompt.MoveTo(x(9), y(13)).LineTo(x(13.8), y(17)).LineTo(x(9), y(21)).
				MoveTo(x(16), y(21)).LineTo(x(22), y(21))
			p.StrokePath(&prompt, u*2.35, white)
		case usage.Claude:
			var star ui.Path
			for i, length := range []float64{14.4, 14.2, 14.5, 12.6, 15, 13.7, 14, 13.1, 15, 14.1, 13.7, 14.7, 14.2, 13.5, 14.7, 14.4, 13, 14.9, 13.7, 13.8} {
				a := float64(i)*math.Pi/10 + .067*math.Sin(float64(i*13)) - .10
				star.MoveTo(x(16), y(16)).LineTo(x(16+float32(length*math.Cos(a))), y(16+float32(length*math.Sin(a))))
			}
			p.StrokePath(&star, 2.75*u, toolColor(t))
		case usage.Gravity:
			var bow ui.Path
			bow.MoveTo(x(2.8), y(23.4)).CubeTo(x(10.3), y(23.4), x(9.3), y(7), x(16), y(7)).
				CubeTo(x(22.7), y(7), x(21.7), y(23.4), x(29.2), y(23.4))
			p.StrokePathGradient(&bow, 4.2*u, ui.LinearGradient{Angle: 79, Stops: []ui.GradientStop{
				{Color: s.Hex("#2F73F9"), At: 0}, {Color: s.Hex("#7860E6"), At: .3},
				{Color: s.Hex("#E74F75"), At: .48}, {Color: s.Hex("#F2AC31"), At: .67},
				{Color: s.Hex("#29AF78"), At: .93},
			}})
		}
	})
}
