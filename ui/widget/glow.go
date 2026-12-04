package widget

import (
	"image/color"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui"
)

// GlowRing glows round the disc of the node id, as it was laid out last frame, in tone: its alpha is how strongly.
// It draws under that node, for a mark calling for attention as it pulses.
func GlowRing(c *ui.Ctx, key any, id ui.ID, tone color.NRGBA) {
	r, ok := c.Rect(id)
	if !ok || tone.A == 0 {
		return
	}
	c.Box(key, ui.Style{W: ui.Px(r.Dx()), H: ui.Px(r.Dy()), Z: ui.LayerUnder, Float: &ui.Float{To: id}}, func(c *ui.Ctx) {
		c.Paint("glow", ui.Flex(1), ui.Flex(1), func(f render.Frame, r render.Rect) {
			f.Effect(render.GlowDisc, r, max(r.Dx(), r.Dy())*.5, tone)
		})
	})
}
