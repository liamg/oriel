package panes

import (
	"testing"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui/layout"
)

func findAccess(n *render.AccessNode, ok func(*render.AccessNode) bool) *render.AccessNode {
	if n == nil || ok(n) {
		return n
	}
	for _, k := range n.Children {
		if f := findAccess(k, ok); f != nil {
			return f
		}
	}
	return nil
}

// A floating pane holding one view has no tabs to choose between: its title bar names the view and closes it.
func TestAFloatingPaneWithOneViewHasNoTabStrip(t *testing.T) {
	h := newHarness(t)
	if err := h.r.Move(probs, layout.Floating, layout.Opts{Rect: render.XYWH(400, 150, 500, 300)}); err != nil {
		t.Fatal(err)
	}
	h.frame()
	h.frame()
	win := h.access("Floating pane")
	if win == nil {
		t.Fatal("no floating pane")
	}
	if tl := findAccess(win, func(n *render.AccessNode) bool { return n.Role == render.RoleTabList }); tl != nil {
		t.Error("a floating pane with one view draws a tab strip")
	}
	x := findAccess(win, func(n *render.AccessNode) bool { return n.Name == "Close" })
	if x == nil {
		t.Fatal("no close button in the floating pane's title bar")
	}
	at := render.Point{X: (x.Bounds.Min.X + x.Bounds.Max.X) / 2, Y: (x.Bounds.Min.Y + x.Bounds.Max.Y) / 2}
	h.ptr(render.PointerMove, at)
	h.ptr(render.PointerPress, at)
	h.ptr(render.PointerRelease, at)
	h.frame()
	if h.r.Find(probs) != nil {
		t.Errorf("its ✕ left the view open:\n%s", h.r.Dump())
	}
}

// With two views, a floating pane keeps its tabs.
func TestAFloatingPaneWithTwoViewsKeepsItsTabs(t *testing.T) {
	h := newHarness(t)
	if err := h.r.Move(probs, layout.Floating, layout.Opts{Rect: render.XYWH(400, 150, 500, 300)}); err != nil {
		t.Fatal(err)
	}
	h.r.Floats[0].Leaf.Tabs = append(h.r.Floats[0].Leaf.Tabs, reqs)
	h.frame()
	h.frame()
	win := h.access("Floating pane")
	if win == nil {
		t.Fatal("no floating pane")
	}
	if tl := findAccess(win, func(n *render.AccessNode) bool { return n.Role == render.RoleTabList }); tl == nil {
		t.Errorf("a floating pane with two views has no tab strip:\n%s", h.r.Dump())
	}
}

// A tab dropped on the title bar of a floating pane with no tab strip joins it.
func TestATabDroppedOnAFloatsTitleBarJoinsIt(t *testing.T) {
	h := newHarness(t)
	if err := h.r.Move(probs, layout.Floating, layout.Opts{Rect: render.XYWH(400, 150, 500, 300)}); err != nil {
		t.Fatal(err)
	}
	h.frame()
	h.frame()
	from := h.tabAt(test)
	to := render.Point{X: 600, Y: 166}
	h.held = true
	h.ptr(render.PointerMove, from)
	h.ptr(render.PointerPress, from)
	h.ptr(render.PointerMove, render.Point{X: from.X + 10, Y: from.Y - 10})
	h.ptr(render.PointerMove, to)
	h.ptr(render.PointerMove, to)
	if got := h.dropLabel(); got != "Tab with problems" {
		t.Errorf("over the title bar the label is %q", got)
	}
	h.held = false
	h.ptr(render.PointerRelease, to)
	if w := h.r.Find(test); w == nil || w.Placement != layout.Floating || len(h.r.Floats[0].Leaf.Tabs) != 2 {
		t.Errorf("the drop didn't join the float:\n%s", h.r.Dump())
	}
}
