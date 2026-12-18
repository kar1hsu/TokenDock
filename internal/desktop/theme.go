package desktop

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func pair(day, night string) s.Color { return s.LightDark(s.Hex(day), s.Hex(night)) }

var (
	canvas     = pair("#F7F7F8", "#18181B")
	paper      = pair("#FFFFFF", "#1D1D20")
	field      = pair("#F5F5F6", "#28282C")
	subtle     = pair("#ECECEE", "#333338")
	ink        = pair("#1B1B20", "#F6F6F7")
	bodyText   = pair("#494950", "#D4D4DB")
	muted      = pair("#78787F", "#A7A7AF")
	axis       = pair("#888891", "#97979F")
	faint      = pair("#E9E9EB", "#343438")
	edge       = pair("#DFDFE2", "#414146")
	flame      = pair("#F96229", "#FF8651")
	accent     = pair("#BD460F", "#FF9B64")
	tint       = pair("#FFF1E8", "#432D23")
	turquoise  = pair("#148463", "#55CDA6")
	sage       = pair("#E9F6F1", "#1C3930")
	warning    = pair("#995713", "#F3B36B")
	amber      = pair("#E79A29", "#F5BA55")
	danger     = pair("#C34035", "#FF837D")
	white      = s.Hex("#FFFFFF")
	black      = s.Hex("#000000")
	line       = s.Of(s.Height(1), s.Background(faint), s.NoShrink(true))
	centered   = s.Of(s.Align(s.Center), s.Justify(s.Center))
	row        = s.Of(s.Align(s.Center), s.Gap(8))
	fill       = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	grow       = s.Of(s.Grow(1), s.MinWidth(0))
	equal      = s.Of(grow, s.Basis(0))
	section    = s.Of(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(ink), s.LetterSpacing(-.3))
	caption    = s.Of(s.FontSize(12), s.TextColor(muted))
	num        = s.Of(s.FontFeatures("tnum"), s.LetterSpacing(-.3))
	lift       = s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: black.Alpha(.07)}, s.BoxShadow{Blur: 1, Color: black.Alpha(.09)})
	popStyle   = s.Of(s.Background(paper), s.Radius(13), s.Padding(10), s.BorderWidth(1), s.BorderColor(faint), s.Shadow(s.BoxShadow{Y: 5, Blur: 22, Color: black.Alpha(.12)}, s.BoxShadow{Y: 1, Blur: 4, Color: black.Alpha(.07)}))
	actionBase = s.Of(s.Height(32), s.PaddingX(13), s.Gap(6), s.FontSize(13), s.FontWeight(s.Medium), s.Radius(8), s.NoShrink(true), s.TextColor(bodyText))
	strong     = s.Of(actionBase, s.Background(ink), s.TextColor(paper), s.Hover(s.Background(bodyText)), s.Pressed(s.Opacity(.78)))
	soft       = s.Of(actionBase, s.Background(paper), s.BorderWidth(1), s.BorderColor(edge), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: black.Alpha(.035)}), s.Hover(s.Background(field)), s.Pressed(s.Background(subtle)))
	quiet      = s.Of(actionBase, s.TextColor(muted), s.PaddingX(8), s.Hover(s.Background(ink.Alpha(.055)), s.TextColor(ink)), s.Pressed(s.Background(ink.Alpha(.10))))
)

// MyGo paints scrollbars over the viewport. Use the surrounding gap for
// the entire track and keep the content aligned with its fixed header.
// Virtual lists lay out full-width rows, so inset each row separately.
const scrollGutter = 14

var (
	scrollArea  = s.Of(s.Grow(1), s.MinHeight(0), s.MarginRight(-scrollGutter))
	scrollInset = s.PaddingRight(scrollGutter)
	scrollBar   = ui.ScrollbarStyle{
		TrackWidth: 12, ThumbWidth: 4, MinLength: 28,
		Thumb: ink.Alpha(.24), Hover: ink.Alpha(.38), Active: ink.Alpha(.52),
	}
)

func glyph(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" height="24" width="24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linejoin="round" stroke-linecap="round"><path d="` + paths + `"/></svg>`))
}

var (
	chatIcon     = glyph("M5 3.5H19Q21 3.5 21 5.5V15Q21 17 19 17H10L4 21V17Q3 17 3 15V5.5Q3 3.5 5 3.5Z M8 8.5H16 M8 12.5H13")
	homeIcon     = glyph("M3 14L8.2 8.8 12.4 13 20.5 4.9 M14.5 5H21V11 M3 20H21")
	cubeIcon     = glyph("M12 2L21 7V17L12 22L3 17V7Z M3 7L12 12L21 7 M12 12V22 M7.5 4.5L16.5 9.5")
	folderIcon   = glyph("M2.5 6Q2.5 4 4.5 4H9L12 7H19.5Q21.5 7 21.5 9V18Q21.5 20 19.5 20H4.5Q2.5 20 2.5 18Z M3 10H21")
	sourceIcon   = glyph("M8 3V8 M16 3V8 M5 8H19V11A7 7 0 0 1 5 11Z M12 18V21")
	settingsIcon = glyph("M3 7H7 M11 7H21 M3 17H13 M17 17H21 M7 7A2 2 0 1 0 11 7A2 2 0 1 0 7 7 M13 17A2 2 0 1 0 17 17A2 2 0 1 0 13 17")
	refreshIcon  = glyph("M20.5 10A8.5 8.5 0 0 0 6.2 6L3.6 8.7 M3.5 3.9V9H8.6 M3.5 14A8.5 8.5 0 0 0 17.8 18L20.4 15.3 M20.5 20.1V15H15.4")
	backIcon     = glyph("M20 12H4M11 5L4 12L11 19")
	arrowIcon    = glyph("M4 12H20M13 5L20 12L13 19")
	outIcon      = glyph("M6 18L18 6M6 6H18V18")
	costIcon     = glyph("M12 2V22 M18 6.5Q16 4.5 12 4.5C5 4.5 4.5 11 12 12C19.5 13 19 19.5 12 19.5Q8 19.5 6 17.5")
	inIcon       = glyph("M18 6L6 18M6 6V18H18")
	cacheIcon    = glyph("M19 7L12 3L5 7V17L12 21L19 17Z M5 7L12 11L19 7M12 11V21")
	chevron      = glyph("M9 5L16 12L9 19")
	expandedIcon = glyph("M5 9L12 16L19 9")
	eyeIcon      = glyph("M2 12Q12 -3 22 12Q12 27 2 12Z M9 12A3 3 0 1 0 15 12A3 3 0 1 0 9 12")
	exitIcon     = glyph("M12 2V12 M6 5.5A9 9 0 1 0 18 5.5")
	lockIcon     = glyph("M5 10H19V21H5Z M8 10V7A4 4 0 0 1 16 7V10 M12 14V17")
	closeIcon    = glyph("M6 6L18 18M18 6L6 18")
	checkIcon    = glyph("M4 12L9 17L20 6")
	editIcon     = glyph("M4 16L17 3L21 7L8 20L3 21Z M14 6L18 10")
	chartIcon    = glyph("M5 19V13 M12 19V8 M19 19V3")
	moreIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" height="24" width="24" fill="currentColor"><circle cx="4" cy="12" r="1.85"/><circle cx="12" cy="12" r="1.85"/><circle cx="20" cy="12" r="1.85"/></svg>`))
	calendarIcon = glyph("M6 5H18Q21 5 21 8V18Q21 21 18 21H6Q3 21 3 18V8Q3 5 6 5Z M3 10H21 M8 3V7 M16 3V7")
	infoIcon     = glyph("M12 2.5A9.5 9.5 0 1 0 12 21.5A9.5 9.5 0 1 0 12 2.5 M12 7.3V7.6 M11 11H12V16H13")
	clockIcon    = glyph("M12 2.5A9.5 9.5 0 1 0 12 21.5A9.5 9.5 0 1 0 12 2.5 M12 6.5V12L15.5 14.5")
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
