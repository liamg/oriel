package widget

import (
	"testing"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

// FitWidth builds its body to the width it's given: its guess on the first frame, which asks for the next, then the
// width laid out, inside its padding, following the window as it's resized.
func TestFitWidth(t *testing.T) {
	var got []float32
	h := newHarness(t, theme.Dark, render.Point{X: 300, Y: 200}, func(c *ui.Ctx) {
		c.Row("row", ui.Style{W: ui.Flex(1), Pad: ui.Pad(10)}, func(c *ui.Ctx) {
			FitWidth(c, "fit", ui.Style{Pad: ui.PadXY(5, 0)}, 1000, func(c *ui.Ctx, w float32) {
				got = append(got, w)
				c.Box("content", ui.Style{W: ui.Px(w), H: ui.Px(10)}, nil)
			})
		})
	})
	if len(got) != 1 || got[0] != 1000 {
		t.Fatalf("first frame built at %v, want the guess", got)
	}
	if h.u.NextFrame().IsZero() {
		t.Error("the first frame didn't ask for another")
	}
	h.frame()
	if w := got[len(got)-1]; w != 270 {
		t.Errorf("built at %v, want 270 (300 less the row's and its own padding)", w)
	}
	h.size = render.Point{X: 200, Y: 200}
	h.frame()
	h.frame()
	if w := got[len(got)-1]; w != 170 {
		t.Errorf("resized, built at %v, want 170", w)
	}
}
