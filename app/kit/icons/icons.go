// Package icons is the app's icon set and its logo, drawn in the theme's colours.
package icons

import (
	"image"
	"math"

	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// icons are the built-in icon set, drawn as strokes in a 16-unit square, so they don't depend on a font having
// the glyph. A rail or start entry names one in Icon; any other Icon is drawn as text.
var icons = map[string]func(p *iconPen){
	"home": func(p *iconPen) {
		p.poly(false, 1.8, 8, 8, 2.3, 14.2, 8)
		p.poly(false, 3.5, 6.6, 3.5, 13.5, 12.5, 13.5, 12.5, 6.6)
		p.poly(false, 6.6, 13.5, 6.6, 9.6, 9.4, 9.6, 9.4, 13.5)
	},
	"files": func(p *iconPen) {
		p.poly(true, 2, 3.5, 6.5, 3.5, 8, 5, 14, 5, 14, 13, 2, 13)
	},
	"search": func(p *iconPen) {
		p.circle(7, 7, 4.5)
		p.line(10.4, 10.4, 14, 14)
	},
	"git": func(p *iconPen) {
		p.circle(4.5, 3.5, 1.8)
		p.circle(4.5, 12.5, 1.8)
		p.circle(11.5, 5.5, 1.8)
		p.line(4.5, 5.3, 4.5, 10.7)
		p.curve(11.5, 7.3, 11.5, 10, 4.5, 9, 4.5, 10.7)
	},
	"requests": func(p *iconPen) {
		p.line(4.5, 2.5, 11.5, 2.5)
		p.curve(11.5, 2.5, 13, 2.5, 14, 3.5, 14, 5)
		p.line(14, 5, 14, 8.5)
		p.curve(14, 8.5, 14, 10, 13, 11, 11.5, 11)
		p.poly(false, 11.5, 11, 7.5, 11, 4.5, 14, 4.5, 11)
		p.curve(4.5, 11, 3, 11, 2, 10, 2, 8.5)
		p.line(2, 8.5, 2, 5)
		p.curve(2, 5, 2, 3.5, 3, 2.5, 4.5, 2.5)
		for _, x := range []float32{5.3, 8, 10.7} {
			p.circle(x, 6.75, .35)
		}
	},
	"debug": func(p *iconPen) {
		p.ellipse(8, 9.5, 3.5, 4.5)
		p.curve(5.6, 6, 5.6, 2.8, 10.4, 2.8, 10.4, 6)
		p.line(6.6, 3.6, 5, 1.8)
		p.line(9.4, 3.6, 11, 1.8)
		p.line(8, 6.5, 8, 14)
		for _, s := range []float32{-1, 1} {
			p.line(8+s*3.4, 8.2, 8+s*6, 6.8)
			p.line(8+s*3.5, 10.5, 8+s*6, 10.5)
			p.line(8+s*3.1, 12.5, 8+s*5.5, 14.3)
		}
	},
	"tests": func(p *iconPen) {
		p.poly(false, 2.5, 8.5, 6.5, 12.5, 13.5, 3.5)
	},
	"settings": func(p *iconPen) {
		p.circle(8, 8, 2.2)
		p.circle(8, 8, 4.6)
		for i := range 8 {
			a := float64(i) * math.Pi / 4
			p.line(8+4.6*cos(a), 8+4.6*sin(a), 8+6.6*cos(a), 8+6.6*sin(a))
		}
	},
	"comment": func(p *iconPen) {
		p.poly(true, 2, 2.5, 14, 2.5, 14, 11, 8, 11, 4.5, 14, 4.5, 11, 2, 11)
	},
	"chat": func(p *iconPen) {
		p.poly(true, 2, 6, 10.5, 6, 10.5, 11.5, 6.5, 11.5, 4, 14, 4, 11.5, 2, 11.5)
		p.poly(false, 5.5, 6, 5.5, 2.5, 14, 2.5, 14, 8.5, 12.5, 8.5, 12.5, 10.5, 10.5, 8.5)
	},
	"pullrequest": func(p *iconPen) {
		p.circle(4, 3.5, 1.8)
		p.circle(4, 12.5, 1.8)
		p.circle(12, 12.5, 1.8)
		p.line(4, 5.3, 4, 10.7)
		p.poly(false, 12, 10.7, 12, 5.5, 8, 5.5)
		p.poly(false, 9.8, 3.7, 8, 5.5, 9.8, 7.3)
	},
	"merged": func(p *iconPen) {
		p.circle(4, 3.5, 1.8)
		p.circle(4, 12.5, 1.8)
		p.circle(12, 8.5, 1.8)
		p.line(4, 5.3, 4, 10.7)
		p.curve(4, 5.3, 4, 8.5, 7, 8.5, 10.2, 8.5)
	},
	"prclosed": func(p *iconPen) {
		p.circle(4, 3.5, 1.8)
		p.circle(4, 12.5, 1.8)
		p.circle(12, 12.5, 1.8)
		p.line(4, 5.3, 4, 10.7)
		p.line(10, 3, 14, 7)
		p.line(14, 3, 10, 7)
	},
	"approved": func(p *iconPen) {
		p.circle(8, 8, 6)
		p.poly(false, 5, 8.2, 7.2, 10.4, 11, 6)
	},
	"changes": func(p *iconPen) {
		p.circle(8, 8, 6)
		p.line(8, 4.8, 8, 8.8)
		p.circle(8, 11.2, .5)
	},
	"ship": func(p *iconPen) {
		p.poly(true, 1.5, 10.5, 14.5, 10.5, 12.5, 14, 3.5, 14)
		p.line(8, 1.5, 8, 10.5)
		p.poly(true, 8, 2, 13, 8.5, 8, 8.5)
		p.poly(true, 6.5, 4, 6.5, 8.5, 3, 8.5)
	},
	"plus": func(p *iconPen) {
		p.line(8, 3, 8, 13)
		p.line(3, 8, 13, 8)
	},
	"resume": func(p *iconPen) {
		p.curve(12.5, 8, 12.5, 11, 10, 13, 8, 13)
		p.curve(8, 13, 5, 13, 3.5, 10.5, 3.5, 8)
		p.curve(3.5, 8, 3.5, 5, 6, 3, 8, 3)
		p.curve(8, 3, 10, 3, 11.5, 4, 12.3, 5.5)
		p.poly(false, 12.6, 2.5, 12.6, 5.8, 9.4, 5.8)
	},
	"agent": func(p *iconPen) {
		p.poly(true, 3, 5, 13, 5, 13, 14, 3, 14)
		p.line(8, 5, 8, 3)
		p.circle(8, 2.2, .8)
		p.circle(6, 8.8, .9)
		p.circle(10, 8.8, .9)
		p.line(6, 11.6, 10, 11.6)
		p.line(1.2, 8, 1.2, 11)
		p.line(14.8, 8, 14.8, 11)
	},
	"stats": func(p *iconPen) {
		p.line(3.5, 13.5, 3.5, 9)
		p.line(8, 13.5, 8, 3)
		p.line(12.5, 13.5, 12.5, 6.5)
	},
	"usage": func(p *iconPen) {
		p.curve(2.5, 12, 2.5, 6.5, 5.5, 4, 8, 4)
		p.curve(8, 4, 10.5, 4, 13.5, 6.5, 13.5, 12)
		p.line(8, 11.5, 11, 7)
	},
	"sessions": func(p *iconPen) {
		p.poly(true, 1.5, 2.5, 5, 2.5, 5, 13.5, 1.5, 13.5)
		p.poly(true, 6.25, 2.5, 9.75, 2.5, 9.75, 10, 6.25, 10)
		p.poly(true, 11, 2.5, 14.5, 2.5, 14.5, 7, 11, 7)
	},
	"workspace": func(p *iconPen) {
		p.poly(true, 8, 1.5, 14, 4.5, 14, 11.5, 8, 14.5, 2, 11.5, 2, 4.5)
		p.poly(false, 2, 4.5, 8, 7.5, 14, 4.5)
		p.line(8, 7.5, 8, 14.5)
	},
	"repos": func(p *iconPen) {
		p.poly(false, 3, 13, 3, 3.5)
		p.curve(3, 3.5, 3, 2.3, 3.8, 1.5, 5, 1.5)
		p.poly(false, 5, 1.5, 13, 1.5, 13, 11, 5, 11)
		p.curve(5, 11, 3.8, 11, 3, 11.8, 3, 12.8)
		p.curve(3, 12.8, 3, 13.8, 3.8, 14.5, 5, 14.5)
		p.line(5, 14.5, 13, 14.5)
		p.line(6.5, 4.5, 10.5, 4.5)
	},
	"jobs": func(p *iconPen) {
		p.poly(true, 1.5, 5, 14.5, 5, 14.5, 13.5, 1.5, 13.5)
		p.poly(false, 5.5, 5, 5.5, 2.5, 10.5, 2.5, 10.5, 5)
		p.line(1.5, 9, 6.8, 9)
		p.line(9.2, 9, 14.5, 9)
		p.poly(true, 6.8, 7.8, 9.2, 7.8, 9.2, 10.3, 6.8, 10.3)
	},
	"plugins": func(p *iconPen) {
		p.line(6, 1.5, 6, 4.5)
		p.line(10, 1.5, 10, 4.5)
		p.poly(false, 3.5, 7.5, 3.5, 4.5, 12.5, 4.5, 12.5, 7.5)
		p.curve(12.5, 7.5, 12.5, 10, 10.5, 11, 8, 11)
		p.curve(8, 11, 5.5, 11, 3.5, 10, 3.5, 7.5)
		p.line(8, 11, 8, 14.5)
	},
	"prompts": func(p *iconPen) {
		p.poly(true, 3, 1.5, 10, 1.5, 13, 4.5, 13, 14.5, 3, 14.5)
		p.line(5.5, 7, 10.5, 7)
		p.line(5.5, 9.5, 10.5, 9.5)
		p.line(5.5, 12, 8.5, 12)
	},
	"doc": func(p *iconPen) {
		p.poly(true, 3, 1.5, 9.5, 1.5, 13, 5, 13, 14.5, 3, 14.5)
		p.poly(false, 9.5, 1.5, 9.5, 5, 13, 5)
		p.poly(false, 5.5, 9.5, 7, 11, 10.5, 7.5)
	},
	"mic": func(p *iconPen) {
		p.poly(true, 6, 2, 10, 2, 10, 9, 6, 9)
		p.curve(3.5, 7.5, 3.5, 11, 6, 12, 8, 12)
		p.curve(8, 12, 10, 12, 12.5, 11, 12.5, 7.5)
		p.line(8, 12, 8, 14.5)
	},
	"folder": func(p *iconPen) {
		p.poly(true, 2, 3.5, 6.5, 3.5, 8, 5, 14, 5, 14, 13, 2, 13)
		p.line(2, 7, 14, 7)
	},
	"key": func(p *iconPen) {
		p.circle(5, 8, 3)
		p.line(8, 8, 14.5, 8)
		p.line(12, 8, 12, 10.5)
		p.line(14.5, 8, 14.5, 10.5)
	},
	"inbox": func(p *iconPen) {
		p.poly(true, 2, 2.5, 14, 2.5, 14, 13.5, 2, 13.5)
		p.poly(false, 2, 9, 5.5, 9, 6.5, 11, 9.5, 11, 10.5, 9, 14, 9)
	},
	"network": func(p *iconPen) {
		p.poly(false, 2, 5.5, 13, 5.5)
		p.poly(false, 10.5, 3, 13, 5.5, 10.5, 8)
		p.poly(false, 14, 10.5, 3, 10.5)
		p.poly(false, 5.5, 8, 3, 10.5, 5.5, 13)
	},
	"gateway": func(p *iconPen) {
		p.line(8, 14, 8, 2.5)
		p.poly(false, 4, 6.5, 8, 2.5, 12, 6.5)
	},
	"question": func(p *iconPen) {
		p.curve(5, 5.5, 5, 2, 11, 2, 11, 5.5)
		p.curve(11, 5.5, 11, 8, 8, 8, 8, 10.5)
		p.circle(8, 13.5, .6)
	},
	"permission": func(p *iconPen) {
		p.poly(true, 8, 1.5, 13.5, 3.5, 13.5, 8, 8, 14.5, 2.5, 8, 2.5, 3.5)
	},
	"mission": func(p *iconPen) {
		p.poly(true, 2, 2.5, 7, 2.5, 7, 7, 2, 7)
		p.poly(true, 9, 2.5, 14, 2.5, 14, 7, 9, 7)
		p.poly(true, 2, 9, 7, 9, 7, 13.5, 2, 13.5)
		p.poly(true, 9, 9, 14, 9, 14, 13.5, 9, 13.5)
	},
	"review": func(p *iconPen) {
		p.poly(false, 6, 2, 3, 2, 3, 14, 6, 14)
		p.poly(false, 10, 2, 13, 2, 13, 14, 10, 14)
		p.circle(8, 8, 1.6)
	},
}

func cos(a float64) float32 { return float32(math.Cos(a)) }
func sin(a float64) float32 { return float32(math.Sin(a)) }

// iconPen strokes an icon's 16-unit square into r.
type iconPen struct {
	f     render.Frame
	r     render.Rect
	style render.Style
}

func (p *iconPen) pt(x, y float32) render.Point {
	s := min(p.r.Dx(), p.r.Dy()) / 16
	return render.Point{X: p.r.Min.X + x*s, Y: p.r.Min.Y + y*s}
}

func (p *iconPen) line(x0, y0, x1, y1 float32) {
	var path render.Path
	path.MoveTo(p.pt(x0, y0)).LineTo(p.pt(x1, y1))
	p.f.Path(&path, p.style)
}

func (p *iconPen) curve(x0, y0, c1x, c1y, c2x, c2y, x1, y1 float32) {
	var path render.Path
	path.MoveTo(p.pt(x0, y0)).CubeTo(p.pt(c1x, c1y), p.pt(c2x, c2y), p.pt(x1, y1))
	p.f.Path(&path, p.style)
}

func (p *iconPen) poly(closed bool, xy ...float32) {
	var path render.Path
	path.MoveTo(p.pt(xy[0], xy[1]))
	for i := 2; i+1 < len(xy); i += 2 {
		path.LineTo(p.pt(xy[i], xy[i+1]))
	}
	if closed {
		path.Close()
	}
	p.f.Path(&path, p.style)
}

func (p *iconPen) circle(x, y, rad float32) { p.ellipse(x, y, rad, rad) }

func (p *iconPen) ellipse(x, y, rx, ry float32) {
	a, b := p.pt(x-rx, y-ry), p.pt(x+rx, y+ry)
	p.f.Path(render.Ellipse(render.Rect{Min: a, Max: b}), p.style)
}

// Icon draws a named icon from the set, else one a plugin contributes (the icons service), else name as a glyph, in a
// size-square box.
func Icon(c *ui.Ctx, r registry.Registry, key any, name string, size float32, col render.Color) {
	if draw, ok := icons[name]; ok {
		c.Paint(key, ui.Px(size), ui.Px(size), func(f render.Frame, r render.Rect) {
			draw(&iconPen{f: f, r: r, style: render.Style{Stroke: col, Width: max(1.25, size/11)}})
		})
		return
	}
	if img := contributedIcon(r, name, col); img != nil {
		widget.Image(c, key, img, size, widget.ImageOpts{Label: name})
		return
	}
	c.Box(key, ui.Style{W: ui.Px(size), H: ui.Px(size), Main: ui.Center, Cross: ui.Center}, func(c *ui.Ctx) {
		c.Text("glyph", name, ui.TextStyle{Font: typeset.FontSpec{Family: typeset.Mono, Size: size * .85, Weight: typeset.SemiBold}, Color: col})
	})
}

// HasIcon says the set has an icon named name.
func HasIcon(name string) bool { return icons[name] != nil }

// IconsService draws the icons plugins contribute.
const IconsService = "icons"

// IconImages are the icons plugins contribute, as images.
type IconImages interface {
	// IconImage is the icon named name as its shape in col; nil when there's none.
	IconImage(name string, col render.Color) image.Image
}

func contributedIcon(r registry.Registry, name string, col render.Color) image.Image {
	if r == nil {
		return nil
	}
	if s, ok := registry.ServiceOf[IconImages](r, IconsService); ok {
		return s.IconImage(name, col)
	}
	return nil
}

var TLogoRing = theme.Declare("logo.ring", "accent")

var TLogoCursor = theme.Declare("logo.cursor", "brand")

var TWordmark = theme.Declare("logo.wordmark", "fg")

// Logo is the o▌ mark: a ring in the accent and a tall cursor in the brand orange, each with a faint glow.
func Logo(f render.Frame, r render.Rect, th *theme.Resolved) { LogoLit(f, r, th, true, 1) }

// LogoLit is the logo with its cursor shown or not, as it blinks, and its glow scaled by glow.
func LogoLit(f render.Frame, r render.Rect, th *theme.Resolved, lit bool, glow float64) {
	s := r.Dx() / 100
	cx, cy := r.Min.X+38*s, r.Min.Y+r.Dy()/2+3*s
	ring, cursor := th.C(TLogoRing), th.C(TLogoCursor)
	if r.Dx() <= 64 {
		f.Effect(render.GlowDisc, render.XYWH(cx-25*s, cy-25*s, 50*s, 50*s), 4, theme.WithAlpha(cursor, min(.22*glow, 1))) // a big logo glows from its bar alone: this would fill the ring
	}
	bar := render.XYWH(r.Min.X+68*s, r.Min.Y+r.Dy()/2-22*s, 13*s, 50*s)
	if lit {
		f.Effect(render.Glow, bar, 4, theme.WithAlpha(cursor, min(.3*glow, 1)))
	}
	f.Path(render.Ellipse(render.XYWH(cx-21*s, cy-21*s, 42*s, 42*s)), render.Style{Stroke: ring, Width: 8 * s})
	if !lit {
		return
	}
	var p render.Path // a path, not a rect, so the bar isn't snapped to pixels and stays level with the ring
	p.MoveTo(bar.Min).LineTo(render.Point{X: bar.Max.X, Y: bar.Min.Y}).LineTo(bar.Max).LineTo(render.Point{X: bar.Min.X, Y: bar.Max.Y}).Close()
	f.Path(&p, render.Style{Fill: cursor})
}
