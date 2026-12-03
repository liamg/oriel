package panes

import (
	"slices"
	"testing"

	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/layout"
)

// A split's panes keep the shares it gives them whatever their views draw. A view sized from its own width on the last
// frame, and a little wider than that, can't push its neighbour along frame after frame, and the two don't see-saw.
func TestASplitsPanesKeepTheirShares(t *testing.T) {
	h := newHarness(t)
	h.draw = func(c *ui.Ctx, v layout.ViewRef, focused bool) {
		w := float32(200)
		id := c.Next("view")
		if r, ok := c.Rect(id); ok && v == code {
			w = r.Dx() + 40
		}
		c.Column("view", ui.Style{W: ui.Flex(1), H: ui.Flex(1)}, func(c *ui.Ctx) {
			c.Box("content", ui.Style{W: ui.Px(w), H: ui.Px(20)}, nil)
		})
	}
	if err := h.r.Move(test, layout.Split, layout.Opts{Side: layout.SideRight}); err != nil {
		t.Fatal(err)
	}
	widths := func() []float32 {
		out := make([]float32, 2)
		for l, rc := range h.panes.Rects(h.u) {
			switch l.Tabs[l.Active] {
			case code:
				out[0] = rc.Dx()
			case test:
				out[1] = rc.Dx()
			}
		}
		return out
	}
	h.frame()
	want := widths()
	if want[0] == 0 || want[0] != want[1] {
		t.Fatalf("the split's two panes, of equal weights: %v wide", want)
	}
	for i := range 8 {
		h.frame()
		if got := widths(); !slices.Equal(got, want) {
			t.Fatalf("frame %d: the panes are %v wide, not the split's %v", i+1, got, want)
		}
	}
}
