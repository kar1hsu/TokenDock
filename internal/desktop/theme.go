package desktop

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

func pair(day, night string) s.Color { return s.LightDark(s.Hex(day), s.Hex(night)) }

var (
	canvas     = pair("#F5F7FC", "#12141D")
	paper      = pair("#FFFFFF", "#1C1F2C")
	ink        = pair("#151D32", "#F1F3FC")
	muted      = pair("#68738A", "#AFB9CF")
	faint      = pair("#E4E8F1", "#323748")
	subtle     = pair("#F0F3F9", "#282C3B")
	accent     = pair("#4758DC", "#9EA8FF")
	primary    = s.Hex("#4656D7")
	turquoise  = pair("#149C88", "#45D5BB")
	coral      = pair("#EE9055", "#F8A773")
	warning    = pair("#A76018", "#F8B366")
	danger     = pair("#B63B53", "#FF91A5")
	tint       = pair("#E9EDFF", "#2A3258")
	greenTint  = pair("#DEF6EE", "#16463C")
	white      = s.Hex("#ffffff")
	slate      = s.Hex("#182135")
	sideText   = s.Hex("#B6C1D9")
	sideMuted  = s.Hex("#92A0BD")
	sideSoft   = s.Hex("#27324A")
	line       = s.Of(s.Height(1), s.Background(faint), s.NoShrink(true))
	centered   = s.Of(s.Align(s.Center), s.Justify(s.Center))
	row        = s.Of(s.Align(s.Center), s.Gap(8))
	fill       = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	grow       = s.Of(s.Grow(1), s.MinWidth(0))
	equal      = s.Of(grow, s.Basis(0))
	surface    = s.Of(s.Radius(15), s.Background(paper), s.BorderColor(faint), s.BorderWidth(1), s.NoShrink(true))
	section    = s.Of(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(ink))
	caption    = s.Of(s.FontSize(12), s.TextColor(muted))
	small      = s.Of(s.FontSize(11), s.TextColor(muted))
	actionBase = s.Of(s.Height(34), s.Padding(0, 13), s.Gap(6), s.FontSize(13), s.FontWeight(s.Medium), s.Radius(8), s.NoShrink(true))
	strong     = s.Of(actionBase, s.Background(primary), s.TextColor(white), s.Hover(s.Background(s.Hex("#3746C2"))), s.Pressed(s.Background(s.Hex("#303EAE"))))
	soft       = s.Of(actionBase, s.Background(subtle), s.TextColor(ink), s.Hover(s.Background(faint)), s.Pressed(s.Background(tint)))
	quiet      = s.Of(actionBase, s.TextColor(muted), s.PaddingX(9), s.Hover(s.Background(subtle), s.TextColor(ink)), s.Pressed(s.Background(faint)))
)

func glyph(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" height="24" width="24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" stroke-linecap="round"><path d="` + paths + `"/></svg>`))
}

var (
	stackIcon    = glyph("M2 7L12 2L22 7L12 12Z M2 12L12 17L22 12 M2 17L12 22L22 17")
	homeIcon     = glyph("M3 3H10V10H3Z M14 3H21V10H14Z M3 14H10V21H3Z M14 14H21V21H14Z")
	cubeIcon     = glyph("M12 2L21 7V17L12 22L3 17V7Z M3 7L12 12L21 7 M12 12V22 M7.5 4.5L16.5 9.5")
	folderIcon   = glyph("M2.5 6Q2.5 4 4.5 4H9L12 7H19.5Q21.5 7 21.5 9V18Q21.5 20 19.5 20H4.5Q2.5 20 2.5 18Z M3 10H21")
	settingsIcon = glyph("M3 6H8 M12 6H21 M3 18H13 M17 18H21 M8 6A2 2 0 1 0 12 6A2 2 0 1 0 8 6 M13 18A2 2 0 1 0 17 18A2 2 0 1 0 13 18")
	refreshIcon  = glyph("M20 10A8 8 0 0 0 6 6L3.5 9 M3.5 4V9H8.5 M4 14A8 8 0 0 0 18 18L20.5 15 M20.5 20V15H15.5")
	shieldIcon   = glyph("M12 2L20 5.5V11Q20 18 12 22Q4 18 4 11V5.5Z M8.5 11.8L11 14.3L16 9.3")
	lockIcon     = glyph("M5 10H19V21H5Z M8 10V7A4 4 0 0 1 16 7V10 M12 14V17")
	arrowIcon    = glyph("M4 12H20 M13 5L20 12L13 19")
	exitIcon     = glyph("M12 2V12 M6 5.5A9 9 0 1 0 18 5.5")
	eyeIcon      = glyph("M2 12Q12 -3 22 12Q12 27 2 12Z M9 12A3 3 0 1 0 15 12A3 3 0 1 0 9 12")
	closeIcon    = glyph("M6 6L18 18M18 6L6 18")
	checkIcon    = glyph("M4 13L9 18L20 6")
	plusIcon     = glyph("M5 12H19M12 5V19")
	editIcon     = glyph("M4 16L17 3L21 7L8 20L3 21Z M14 6L18 10")
	chartIcon    = glyph("M4 20V12H7V20Z M11 20V4H14V20Z M18 20V9H21V20Z")
	codexIcon    = glyph("M2 9Q2 7 4 6L10 2.5Q12 1.5 14 2.5L20 6Q22 7 22 9V15Q22 17 20 18L14 21.5Q12 22.5 10 21.5L4 18Q2 17 2 15Z M7 9L10 12L7 15 M12.5 15H17")
	claudeIcon   = glyph("M12 2V22 M2 12H22 M5 5L19 19 M5 19L19 5 M8.1 2.7L15.9 21.3 M2.7 8.1L21.3 15.9 M2.7 15.9L21.3 8.1 M8.1 21.3L15.9 2.7")
	gravityIcon  = glyph("M2 18Q6 18 8 10Q12 -3 16 10Q18 18 22 18 M9 16Q12 9 15 16")
)

func icon(svg *ui.SVG, size int) { ui.Icon(svg).Style(s.Width(size), s.Height(size), s.NoShrink(true)) }
func dot(c s.Color, size int) {
	ui.Box().Style(s.Width(size), s.Height(size), s.Radius(float32(size)), s.Background(c), s.NoShrink(true))
}
func word(label string, size int, weight s.Weight, color s.Color) ui.Element {
	return ui.Text(label).Style(s.FontSize(size), s.TextColor(color), s.FontWeight(weight), s.SingleLine(true))
}
func action(label string, img *ui.SVG, style s.Attr, fn func()) ui.Element {
	b := ui.ButtonBase().Style(style).Label(label).OnClick(fn)
	b.Children(func() {
		if img != nil {
			icon(img, 15)
		}
		ui.Text(label).Style(s.NoWrap(true))
	})
	return b
}
func iconAction(label string, img *ui.SVG, fn func()) ui.Element {
	b := ui.ButtonBase().Label(label).Tooltip(label).Style(quiet, s.Width(32), s.Height(32), s.Padding(0)).OnClick(fn)
	b.Children(func() { icon(img, 17) })
	return b
}

func brand(size int) {
	ui.Box().Style(centered, s.Width(size), s.Height(size), s.Radius(float32(size)*0.26), s.TextColor(white),
		ui.GradientFill(ui.LinearGradient{From: s.Hex("#808EFF"), To: s.Hex("#414ECE"), Angle: 145})).Children(func() { icon(stackIcon, size*2/3) })
}

func identity(t usage.Tool) (*ui.SVG, s.Color, s.Color) {
	switch t {
	case usage.Codex:
		return codexIcon, pair("#235ADD", "#83ACFF"), pair("#EAF1FF", "#213456")
	case usage.Claude:
		return claudeIcon, pair("#CF6043", "#FD9876"), pair("#FCEDE6", "#483029")
	default:
		return gravityIcon, pair("#147E76", "#6BDDC2"), pair("#E0F6F1", "#193E39")
	}
}
func toolIcon(t usage.Tool, size int) {
	g, fg, bg := identity(t)
	ui.Box().Style(centered, s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(float32(size)*.28), s.Background(bg), s.TextColor(fg)).Children(func() { icon(g, size*3/5) })
}

func number(n int64) string {
	v := strconv.FormatInt(n, 10)
	for i := len(v) - 3; i > 0; i -= 3 {
		v = v[:i] + "," + v[i:]
	}
	return v
}
func short(n int64) string {
	x := float64(n)
	units := []string{"", "K", "M", "B", "T", "P", "E"}
	i := 0
	for x >= 999.995 && i < len(units)-1 {
		x /= 1000
		i++
	}
	if i == 0 {
		return strconv.FormatInt(n, 10)
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", x), "0"), ".") + units[i]
}
func percent(part, total int64) string {
	if total == 0 {
		return "—"
	}
	pct := 100 * float64(part) / float64(total)
	if pct > 0 && pct < .1 {
		return "<0.1%"
	}
	if math.Round(pct*10) == math.Round(pct)*10 {
		return fmt.Sprintf("%.0f%%", pct)
	}
	return fmt.Sprintf("%.1f%%", pct)
}
