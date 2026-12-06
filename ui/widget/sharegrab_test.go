package widget

import (
	"fmt"
	"testing"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

// A ShareGrab over a header is dragged sideways to share the rows under it between their two boxes, between its Min
// and Max; a double click puts back even shares. Grabs that hold the same state move together.
func TestShareGrabSharesTheRows(t *testing.T) {
	st := &ShareState{}
	o := ShareGrabOpts{Min: .2, Max: .8, Width: 800, Label: "Resize the sides"}
	var left [2]ui.ID
	h := newHarness(t, theme.Dark, render.Point{X: 800, Y: 300}, func(c *ui.Ctx) {
		c.Column("rows", ui.Style{W: ui.Flex(1), H: ui.Flex(1)}, func(c *ui.Ctx) {
			for i := range 2 {
				c.Row(fmt.Sprint("head", i), ui.Style{W: ui.Flex(1), H: ui.Px(20)}, func(c *ui.Ctx) { ShareGrab(c, "grab", st, o) })
				c.Row(i, ui.Style{W: ui.Flex(1), H: ui.Px(20)}, func(c *ui.Ctx) {
					left[i] = c.Box("old", ui.Style{W: ui.Flex(st.Share(o)), H: ui.Flex(1)}, nil)
					c.Box("new", ui.Style{W: ui.Flex(1 - st.Share(o)), H: ui.Flex(1)}, nil)
				})
			}
		})
	})
	h.frame()
	mid := h.rect(left[0]).Max.X
	h.pointer(render.PointerMove, 0, mid, 10)
	h.frame()
	if c := h.u.Cursor(); c != render.CursorResizeCol {
		t.Errorf("over the grab: cursor %v, want %v", c, render.CursorResizeCol)
	}
	h.pointer(render.PointerMove, 0, mid, 30)
	h.frame()
	if c := h.u.Cursor(); c == render.CursorResizeCol {
		t.Error("over a row under the grab: a resize cursor")
	}
	h.drag(render.Point{X: mid, Y: 10}, render.Point{X: mid + 80, Y: 10})
	h.frame()
	if got := st.Share(o); got < .599 || got > .601 {
		t.Errorf("dragged 80px of 800 right: share %v, want .6", got)
	}
	if a, b := h.rect(left[0]).Dx(), h.rect(left[1]).Dx(); a != b {
		t.Errorf("the second row didn't follow: %v and %v", a, b)
	}
	h.drag(render.Point{X: mid + 80, Y: 50}, render.Point{X: 790, Y: 50})
	if got := st.Share(o); got != .8 {
		t.Errorf("dragged past its Max: share %v, want .8", got)
	}
	at := h.rect(left[0]).Max.X
	h.click(at, 10)
	h.click(at, 10)
	if got := st.Share(o); got != .5 {
		t.Errorf("double-clicked: share %v, want .5", got)
	}
}

// A grab let go while it wasn't built (scrolled out of view mid-drag) starts its next drag from the share it left.
func TestShareGrabsNextDragStartsFromItsShare(t *testing.T) {
	st := &ShareState{}
	o := ShareGrabOpts{Min: .2, Max: .8, Width: 800, Label: "Resize the sides"}
	shown := true
	h := newHarness(t, theme.Dark, render.Point{X: 800, Y: 300}, func(c *ui.Ctx) {
		c.Row("head", ui.Style{W: ui.Flex(1), H: ui.Px(20)}, func(c *ui.Ctx) {
			if shown {
				ShareGrab(c, "grab", st, o)
			}
		})
	})
	h.frame()
	h.pointer(render.PointerMove, 0, 400, 10)
	h.frame()
	h.pointer(render.PointerPress, render.ButtonPrimary, 400, 10)
	h.frame()
	h.pointer(render.PointerMove, render.ButtonPrimary, 480, 10)
	h.frame()
	shown = false
	h.frame()
	h.pointer(render.PointerRelease, render.ButtonPrimary, 480, 10)
	h.frame()
	shown = true
	h.frame()
	if got := st.Share(o); got < .599 || got > .601 {
		t.Fatalf("dragged 80px of 800: share %v, want .6", got)
	}
	h.drag(render.Point{X: 480, Y: 10}, render.Point{X: 520, Y: 10})
	if got := st.Share(o); got < .649 || got > .651 {
		t.Errorf("dragged 40px more: share %v, want .65", got)
	}
}
