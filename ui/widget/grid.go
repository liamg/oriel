package widget

import (
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

// tGridLine is a backdrop grid's lines at the theme's grid effect's full strength.
var tGridLine = theme.Declare("grid.line", "alpha(fg, 4%)")

// gridStep is how far apart a backdrop grid's lines are.
const gridStep = 24

// GridBackdrop draws a faint grid behind what's built in the node it's in, at the theme's grid effect's strength: a
// page's backdrop, such as Home's.
func GridBackdrop(c *ui.Ctx, key any) {
	th := c.Theme()
	s := th.Effect("grid")
	col := th.C(tGridLine)
	col.A = uint8(min(float64(col.A)*s, 255))
	if s <= 0 || col.A == 0 {
		return
	}
	c.Box(key, ui.Style{Float: &ui.Float{Fill: true}, W: ui.Flex(1), H: ui.Flex(1), Z: ui.LayerUnder}, func(c *ui.Ctx) {
		c.Paint("lines", ui.Flex(1), ui.Flex(1), func(f render.Frame, r render.Rect) {
			for x := r.Min.X + gridStep; x < r.Max.X; x += gridStep {
				f.Rect(render.Rect{Min: render.Point{X: x, Y: r.Min.Y}, Max: render.Point{X: x + 1, Y: r.Max.Y}}, render.Style{Fill: col})
			}
			for y := r.Min.Y + gridStep; y < r.Max.Y; y += gridStep {
				f.Rect(render.Rect{Min: render.Point{X: r.Min.X, Y: y}, Max: render.Point{X: r.Max.X, Y: y + 1}}, render.Style{Fill: col})
			}
		})
	})
}
