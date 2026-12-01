package widget

import (
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui"
)

// PopOutMark is a pop-out button's mark, two squares overlapping: what a docked panel floats out with.
func PopOutMark(c *ui.Ctx, fg render.Color) {
	c.Paint("popout", ui.Px(14), ui.Px(14), func(f render.Frame, r render.Rect) {
		x, y := r.Min.X+2, r.Min.Y+2
		s := render.Style{Stroke: fg, Width: 1.2, Radius: 1.5}
		f.Rect(render.XYWH(x+3, y, 7, 7), s)
		var p render.Path
		p.MoveTo(render.Point{X: x + 2, Y: y + 3}).LineTo(render.Point{X: x, Y: y + 3}).LineTo(render.Point{X: x, Y: y + 10}).
			LineTo(render.Point{X: x + 7, Y: y + 10}).LineTo(render.Point{X: x + 7, Y: y + 8})
		f.Path(&p, render.Style{Stroke: fg, Width: 1.2})
	})
}

// DockMark is a dock-back button's mark, an arrow down onto a bar: what a popped-out panel goes back with.
func DockMark(c *ui.Ctx, fg render.Color) {
	c.Paint("dock", ui.Px(14), ui.Px(14), func(f render.Frame, r render.Rect) {
		cx, y := r.Min.X+r.Dx()/2, r.Min.Y+2
		var p render.Path
		p.MoveTo(render.Point{X: cx, Y: y}).LineTo(render.Point{X: cx, Y: y + 7})
		p.MoveTo(render.Point{X: cx - 3, Y: y + 4}).LineTo(render.Point{X: cx, Y: y + 7}).LineTo(render.Point{X: cx + 3, Y: y + 4})
		p.MoveTo(render.Point{X: cx - 5, Y: y + 10}).LineTo(render.Point{X: cx + 5, Y: y + 10})
		f.Path(&p, render.Style{Stroke: fg, Width: 1.2})
	})
}
