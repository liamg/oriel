package panes

import (
	"testing"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui/layout"
)

// A split's line is 1px, but the pointer takes it a few pixels either side: it shows the resize cursor there, and a
// drag from there moves the split.
func TestASplitterIsGrabbedNearItsLine(t *testing.T) {
	h := newHarness(t)
	if err := h.r.Move(term, layout.Split, layout.Opts{Side: layout.SideRight}); err != nil {
		t.Fatal(err)
	}
	h.frame()
	h.frame()
	var left render.Rect
	for l, rc := range h.panes.Rects(h.u) {
		if len(l.Tabs) > 0 && l.Tabs[0] == code {
			left = rc
		}
	}
	for _, dx := range []float32{-3, 3} {
		at := render.Point{X: left.Max.X + dx, Y: 300}
		h.ptr(render.PointerMove, at)
		if c := h.u.Cursor(); c != render.CursorResizeCol {
			t.Errorf("%+vpx from the line: cursor %v, want %v", dx, c, render.CursorResizeCol)
		}
	}
	before := h.r.Main.Weights[0]
	at := render.Point{X: left.Max.X - 3, Y: 300}
	h.held = true
	h.ptr(render.PointerMove, at)
	h.ptr(render.PointerPress, at)
	h.ptr(render.PointerMove, render.Point{X: at.X + 100, Y: 300})
	h.held = false
	h.ptr(render.PointerRelease, render.Point{X: at.X + 100, Y: 300})
	if w := h.r.Main.Weights[0]; !(w > before) {
		t.Errorf("a drag from 3px left of the line: weight %v, was %v", w, before)
	}
}
