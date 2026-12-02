package widget

import (
	"image"
	"math"
	"sync"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

var (
	tSideStripBg   = theme.Declare("strip.side.bg", "bg.surface")
	tSideStripText = theme.Declare("strip.side.text", "fg.faint")
	tSideStripMark = theme.Declare("strip.side.mark", "fg.muted")
)

// SideStripWidth is a side strip's width.
const SideStripWidth = 28

// SideStripItem is a panel shrunk into a side strip: its title, read down the strip, with a mark above it (an icon)
// and a count under it.
type SideStripItem struct {
	Title string
	Mark  func(c *ui.Ctx) // nil for none
	Count int
	Tone  render.Color // the count's fill; badge.bg if zero
}

// SideStripOpts are a side strip's panels, and which way it opens.
type SideStripOpts struct {
	Items []SideStripItem
	Right bool   // it's on the right of what it opens beside, so it opens leftward (‹); else rightward (›)
	Label string // what a click does, read out: "Show Changes"
	Help  string
}

// SideStrip is panels shrunk to a strip along a side: a mark saying which way it opens, then each panel's title turned
// to read down the strip, cut with "…" when it's too long. A click anywhere on it reports.
func SideStrip(c *ui.Ctx, key any, o SideStripOpts) bool {
	th := c.Theme()
	mark := "›"
	if o.Right {
		mark = "‹"
	}
	length := float32(0)
	if r, ok := c.Rect(c.Next(key)); ok && len(o.Items) > 0 {
		length = (r.Dy() - 40) / float32(len(o.Items))
	}
	return Clickable(c, key, ui.Style{Dir: ui.Column, W: ui.Px(SideStripWidth), H: ui.Flex(1), Pad: ui.PadXY(0, 8), Gap: 12, Cross: ui.Center,
		Fill: th.C(tSideStripBg), Clip: true, Label: o.Label, Tooltip: o.Label, Help: o.Help}, func(c *ui.Ctx) {
		c.Text("mark", mark, MonoFont(13, th.C(tSideStripMark)))
		for i, it := range o.Items {
			c.Column(i, ui.Style{Gap: 6, Cross: ui.Center}, func(c *ui.Ctx) {
				if it.Mark != nil {
					it.Mark(c)
				}
				VerticalText(c, "t", it.Title, MonoFont(10.5, th.C(tSideStripText)), max(length-24, 24))
				if it.Count > 0 {
					Badge(c, "n", it.Count, BadgeOpts{Fill: it.Tone, Size: 8})
				}
			})
		}
	}).Clicked
}

// VerticalText is a line of text turned a quarter clockwise, to read down the page: a shrunk panel's title along its
// strip. Longer than limit (when limit > 0), it's cut with "…". The renderer draws text level only, so it's drawn once at
// the screen's pixels, turned, and drawn as a picture.
func VerticalText(c *ui.Ctx, key any, s string, ts ui.TextStyle, limit float32) ui.ID {
	k := c.Scale()
	font := ts.Font
	font.Size *= k
	sh := c.Shaper()
	if limit > 0 {
		s = ui.Elide(sh, s, font, limit*k)
	}
	run := sh.Shape(s, font)
	tc := turnedCacheOf(c)
	return c.Paint(key, ui.Px((run.Ascent+run.Descent)/k), ui.Px(run.Advance/k), func(f render.Frame, r render.Rect) {
		f.Image(tc.turned(run, ts.Color, f.Scale()), r.Min)
	})
}

type turnedKey struct {
	text, family string
	weight       typeset.Weight
	italic       bool
	size, track  float32
	color        render.Color
	scale        float32
}

// turnedCache is a UI's turned texts, drawn: the same text, font, colour and scale is the same picture, frame after
// frame.
type turnedCache struct {
	sync.Mutex
	m map[turnedKey]*image.RGBA
}

func turnedCacheOf(c *ui.Ctx) *turnedCache {
	return ui.Keep(c, func() *turnedCache { return &turnedCache{m: map[turnedKey]*image.RGBA{}} })
}

// turned is run drawn in col at scale device pixels per logical one, turned a quarter clockwise: premultiplied.
func (tc *turnedCache) turned(run *typeset.Run, col render.Color, scale float32) *image.RGBA {
	f := run.Font
	k := turnedKey{run.Text, f.Family, f.Weight, f.Italic, f.Size, f.Tracking, col, scale}
	tc.Lock()
	defer tc.Unlock()
	if img, ok := tc.m[k]; ok {
		return img
	}
	if len(tc.m) >= 64 {
		clear(tc.m)
	}
	img := turn(level(run, scale), col)
	tc.m[k] = img
	return img
}

// level is run's coverage at scale, level as it reads.
func level(run *typeset.Run, scale float32) *image.Alpha {
	ppem := run.Font.Size * scale
	asc := int(math.Ceil(float64(run.Ascent * scale)))
	h := asc + int(math.Ceil(float64(run.Descent*scale)))
	w := int(math.Ceil(float64(run.Advance*scale))) + 1
	flat := image.NewAlpha(image.Rect(0, 0, max(w, 1), max(h, 1)))
	for _, g := range run.Glyphs {
		if g.Face == nil || typeset.IsColour(g.Face, g.ID) {
			continue
		}
		ix, sub := typeset.SubStep(g.X * scale)
		cov := typeset.Rasterise(g.Face, g.ID, ppem, sub)
		if cov.Mask == nil {
			continue
		}
		ox, oy := ix+cov.Off.X, asc+int(math.Round(float64(g.Y*scale)))+cov.Off.Y
		b := cov.Mask.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				p := image.Pt(ox+x-b.Min.X, oy+y-b.Min.Y)
				if a := cov.Mask.AlphaAt(x, y).A; a > 0 && p.In(flat.Rect) {
					i := flat.PixOffset(p.X, p.Y)
					flat.Pix[i] = max(flat.Pix[i], a)
				}
			}
		}
	}
	return flat
}

// turn is coverage turned a quarter clockwise, its top to the right, and coloured col: premultiplied.
func turn(flat *image.Alpha, col render.Color) *image.RGBA {
	w, h := flat.Rect.Dx(), flat.Rect.Dy()
	out := image.NewRGBA(image.Rect(0, 0, h, w))
	for y := range h {
		for x := range w {
			a := uint32(flat.Pix[flat.PixOffset(x, y)]) * uint32(col.A) / 255
			if a == 0 {
				continue
			}
			i := out.PixOffset(h-1-y, x)
			out.Pix[i] = uint8(uint32(col.R) * a / 255)
			out.Pix[i+1] = uint8(uint32(col.G) * a / 255)
			out.Pix[i+2] = uint8(uint32(col.B) * a / 255)
			out.Pix[i+3] = uint8(a)
		}
	}
	return out
}
