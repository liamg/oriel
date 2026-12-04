package widget

import (
	"image/color"
	"time"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

// tShimmer is a shimmer's band at its brightest; a theme turns shimmers off with a transparent one.
var tShimmer = theme.Declare("shimmer", "alpha(fg, 9%)")

// A shimmer's band crosses in the first shimmerSweep of each shimmerPeriod, then rests.
const (
	shimmerPeriod = 2 * time.Second
	shimmerSweep  = .45
	shimmerSteps  = 120
	shimmerBand   = .35 // the band's width, as a share of the node's
)

type ShimmerOpts struct {
	Tone   color.NRGBA // the band's colour at its brightest, its alpha scaled by shimmer's; shimmer when zero
	Radius float32     // the node's corners, which the band keeps inside
}

// Shimmer sweeps a soft band of light across the node it's built in, every couple of seconds, for as long as it's
// built: something at work. It holds still, drawing nothing, as Animate does.
func Shimmer(c *ui.Ctx, key any, o ShimmerOpts) {
	loop := c.Animate(shimmerPeriod, shimmerSteps)
	if !loop.Moving() {
		return
	}
	tone := col(c, tShimmer)
	if o.Tone != (color.NRGBA{}) {
		tone = alpha(o.Tone, float64(tone.A)/255)
	}
	if tone.A == 0 {
		return
	}
	clear := tone
	clear.A = 0
	k := c.Scale()
	c.Box(key, ui.Style{Float: &ui.Float{Fill: true}, W: ui.Flex(1), H: ui.Flex(1), Z: ui.LayerUnder}, func(c *ui.Ctx) {
		c.Paint("band", ui.Flex(1), ui.Flex(1), func(f render.Frame, r render.Rect) {
			t := float32(loop.Phase()) / shimmerSweep
			if t >= 1 {
				return
			}
			bw := r.Dx() * shimmerBand
			x := r.Min.X - bw + t*(r.Dx()+bw)
			f.PushClip(r, o.Radius*k)
			f.Rect(render.Rect{Min: render.Point{X: x, Y: r.Min.Y}, Max: render.Point{X: x + bw/2, Y: r.Max.Y}},
				render.Style{Gradient: &render.Gradient{From: clear, To: tone, Horizontal: true}})
			f.Rect(render.Rect{Min: render.Point{X: x + bw/2, Y: r.Min.Y}, Max: render.Point{X: x + bw, Y: r.Max.Y}},
				render.Style{Gradient: &render.Gradient{From: tone, To: clear, Horizontal: true}})
			f.Pop()
		})
	})
}
