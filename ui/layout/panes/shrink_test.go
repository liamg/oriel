package panes

import (
	"testing"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui/layout"
)

// A click on an open dock's bar shrinks it to its edge, as its shrink mark does, and a click on its strip opens it
// again: anywhere on the header of a dock showing one view, and beside the tabs of one showing several, where a click
// on a tab still brings its view to the front.
func TestAClickOnADocksBarShrinksIt(t *testing.T) {
	h := newHarness(t)
	click := func(p render.Point) {
		h.ptr(render.PointerMove, p)
		h.ptr(render.PointerPress, p)
		h.ptr(render.PointerRelease, p)
		h.frame()
	}
	bar := func(e layout.Edge) render.Point {
		r, ok := h.dockRect(e)
		if !ok {
			t.Fatalf("no %s dock drawn", e)
		}
		return render.Point{X: r.Min.X + r.Dx()/2, Y: r.Min.Y + tabH/2}
	}
	open := func() render.Point {
		n := h.access("Open the dock")
		if n == nil {
			t.Fatal("no strip to open the dock by")
		}
		return render.Point{X: (n.Bounds.Min.X + n.Bounds.Max.X) / 2, Y: (n.Bounds.Min.Y + n.Bounds.Max.Y) / 2}
	}

	click(bar(layout.Left))
	if !h.r.Docks[layout.Left].Shrunk {
		t.Fatal("a click on the header of the left dock's one view didn't shrink it")
	}
	click(open())
	if h.r.Docks[layout.Left].Shrunk {
		t.Fatal("a click on the left dock's strip didn't open it again")
	}

	click(h.tabAt(probs))
	if d := h.r.Docks[layout.Bottom]; d.Shrunk || d.Leaf.Tabs[d.Leaf.Active] != probs {
		t.Fatalf("a click on the bottom dock's problems tab: shrunk %v, %v in front; want it open on problems", d.Shrunk, d.Leaf.Tabs[d.Leaf.Active])
	}
	click(bar(layout.Bottom))
	if !h.r.Docks[layout.Bottom].Shrunk {
		t.Fatal("a click beside the bottom dock's tabs didn't shrink it")
	}
	click(open())
	if d := h.r.Docks[layout.Bottom]; d.Shrunk || d.Leaf.Tabs[d.Leaf.Active] != probs {
		t.Errorf("a click on the bottom dock's strip: shrunk %v, %v in front; want it open on problems", d.Shrunk, d.Leaf.Tabs[d.Leaf.Active])
	}
}
