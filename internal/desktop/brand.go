package desktop

import (
	"bytes"
	"image"
	"image/png"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The three sloping stems are the same shape in the Dock, the app and the
// menu bar. The template has its own optical size and never uses a backplate.
func stems(p *ui.Painter, box ui.Rect, template bool) {
	u := box.W / 100
	for i, v := range [][4]float32{
		{21, 75, 27, 55}, {42, 75, 53, 38}, {63, 75, 79, 21},
	} {
		x0, y0 := box.X+v[0]*u, box.Y+v[1]*u
		x1, y1 := box.X+v[2]*u, box.Y+v[3]*u
		var bar ui.Path
		bar.MoveTo(x0, y0).LineTo(x1, y1)
		if template {
			p.StrokePath(&bar, 15.1*u, s.Hex("#000000"))
			continue
		}
		var shadow ui.Path
		shadow.MoveTo(x0, y0+u*1.1).LineTo(x1, y1+u*1.1)
		p.StrokePath(&shadow, 16*u, s.Hex("#160B09").Alpha(.47))
		top := []string{"#FFE492", "#FFBD52", "#FF9658"}[i]
		bottom := []string{"#FFAA29", "#FF6E19", "#FF4624"}[i]
		p.StrokePathGradient(&bar, 15.5*u, ui.LinearGradient{From: s.Hex(top), To: s.Hex(bottom), Angle: 194})
		if box.W >= 32 {
			// A soft bevel keeps the strokes solid at smaller Dock sizes.
			p.StrokePathGradient(&bar, 15.5*u, ui.LinearGradient{Angle: 134, Stops: []ui.GradientStop{
				{At: 0, Color: white.Alpha(.32)}, {At: .55, Color: white.Alpha(0)}, {At: 1, Color: s.Hex("#BD280E").Alpha(.14)},
			}})
			var lit ui.Path
			lit.MoveTo(x0-.3*u, y0-.45*u).LineTo(x1-.3*u, y1-.45*u)
			p.StrokePathGradient(&lit, 14*u, ui.LinearGradient{From: white.Alpha(.17), To: white.Alpha(0), Angle: 145})
		}
	}
}

func drawBrand(p *ui.Painter, r ui.Rect) {
	rad := r.W * .232
	p.FillGradient(r, ui.LinearGradient{Angle: 160, Stops: []ui.GradientStop{
		{Color: s.Hex("#47474C"), At: 0}, {Color: s.Hex("#252528"), At: .42}, {Color: s.Hex("#131315"), At: 1},
	}}, rad)
	p.FillRadialGradient(r, ui.RadialGradient{Center: ui.Point{X: .63, Y: .63}, Radius: r.W * .49, Stops: []ui.GradientStop{
		{At: 0, Color: s.Hex("#C75F2D").Alpha(.22)}, {At: 1, Color: s.Hex("#C75F2D").Alpha(0)},
	}}, rad)
	p.InsetShadow(r, rad, 0, r.W*.012, r.W*.022, 0, white.Alpha(.24))
	p.InsetShadow(r, rad, 0, -r.W*.02, r.W*.025, 0, s.Hex("#000000").Alpha(.48))
	p.Border(r, white.Alpha(.085), max(r.W*.004, .5), rad)
	stems(p, r, false)
}

func brand(size int) {
	ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true)).Draw(drawBrand)
}

// Build the app icon on a 1024 px canvas. MyGo places all of this canvas
// in the ICNS, so the 824 px macOS icon grid must be applied here.
func dockImage() *image.RGBA {
	return ui.Render(func() {
		ui.Current().Root().Style(s.Background(s.Transparent))
		ui.Box().Style(fill).Draw(func(p *ui.Painter, _ ui.Rect) {
			body := ui.Rect{X: 25, Y: 25, W: 206, H: 206}
			p.Shadow(body, 48, 0, 3, 5, 0, s.Hex("#111318").Alpha(.25))
			p.Shadow(body, 48, 0, 1, 1, 0, s.Hex("#111318").Alpha(.15))
			drawBrand(p, body)
		})
	}, 256, 256, 4)
}

func trayImage(template bool) []byte {
	size := 24
	if template {
		size = 18
	}
	return statusPNG(size, size, func(p *ui.Painter, r ui.Rect) {
		if template {
			stems(p, r, true)
		} else {
			drawBrand(p, r)
		}
	})
}

// Render each macOS template at the final 18 pt height to avoid a
// second resampling of the glyph edges.
func statusPNG(width, height int, paint func(*ui.Painter, ui.Rect)) []byte {
	img := ui.Render(func() {
		ui.Current().Root().Style(s.Background(s.Transparent))
		ui.Box().Style(fill).Draw(paint)
	}, width, height, 2)
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}
