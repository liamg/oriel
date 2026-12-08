package widget

import (
	"testing"
	"time"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

// A floater clicks, drags (staying in the view), holds, and right-clicks; a drag isn't a click.
func TestFloater(t *testing.T) {
	var st FloaterState
	var res FloaterResult
	var clicks, drops, holds, contexts int
	h := newHarness(t, theme.Dark, render.Point{X: 400, Y: 300}, func(c *ui.Ctx) {
		res = Floater(c, "f", &st, FloaterOpts{Size: render.Point{X: 40, Y: 30}, Default: render.Point{X: 300, Y: 200}, Label: "buddy", FadeOver: .65}, nil)
		if res.Clicked {
			clicks++
		}
		if res.Dropped {
			drops++
		}
		if res.Held {
			holds++
		}
		if res.Context != nil {
			contexts++
		}
	})
	h.frame()
	if res.Rect.Min != (render.Point{X: 300, Y: 200}) {
		t.Fatalf("at %v, want the default", res.Rect.Min)
	}
	h.click(320, 215)
	if clicks != 1 || drops != 0 {
		t.Fatalf("a click: %d clicks, %d drops", clicks, drops)
	}

	h.pointer(render.PointerPress, render.ButtonPrimary, 320, 215)
	h.frame()
	h.pointer(render.PointerMove, render.ButtonPrimary, 200, 100)
	h.frame()
	if !st.Dragging() || st.At != (render.Point{X: 180, Y: 85}) {
		t.Fatalf("dragging %v, at %v", st.Dragging(), st.At)
	}
	h.pointer(render.PointerMove, render.ButtonPrimary, 1000, -50)
	h.frame()
	if st.At != (render.Point{X: 360, Y: 0}) {
		t.Errorf("dragged past the view's edge to %v", st.At)
	}
	h.pointer(render.PointerRelease, render.ButtonPrimary, 1000, -50)
	h.frame()
	if drops != 1 || clicks != 1 {
		t.Fatalf("a drag: %d drops, %d clicks", drops, clicks)
	}

	h.pointer(render.PointerMove, 0, 380, 15)
	h.frame()
	h.pointer(render.PointerPress, render.ButtonPrimary, 380, 15)
	h.frame()
	h.clock.Advance(500 * time.Millisecond)
	h.frame()
	if !res.Holding {
		t.Error("not holding after the hold time")
	}
	h.pointer(render.PointerRelease, render.ButtonPrimary, 380, 15)
	h.frame()
	if holds != 1 || clicks != 1 {
		t.Fatalf("a hold: %d holds, %d clicks", holds, clicks)
	}

	h.rightClick(380, 15)
	if contexts != 1 {
		t.Errorf("right-click: %d", contexts)
	}
	if n := h.access(res.ID); n == nil || n.Name != "buddy" {
		t.Errorf("access: %+v", n)
	}
}

// A floater put somewhere keeps its place from the nearest corner: a smaller view pushes it inside, and the view
// growing back returns it there. One never moved follows its Default.
func TestFloaterKeepsItsPlaceAsTheViewResizes(t *testing.T) {
	var put, left FloaterState
	size := render.Point{X: 40, Y: 30}
	var def render.Point
	h := newHarness(t, theme.Dark, render.Point{X: 400, Y: 300}, func(c *ui.Ctx) {
		Floater(c, "put", &put, FloaterOpts{Size: size, Default: render.Point{X: 10, Y: 10}, Label: "put"}, nil)
		def = render.Point{X: c.Size().X - 50, Y: c.Size().Y - 40}
		Floater(c, "left", &left, FloaterOpts{Size: size, Default: def, Label: "left"}, nil)
	})
	h.frame()
	h.pointer(render.PointerPress, render.ButtonPrimary, 20, 20)
	h.frame()
	h.pointer(render.PointerMove, render.ButtonPrimary, 350, 250) // 30 in from the right, 40 up from the bottom
	h.frame()
	h.pointer(render.PointerRelease, render.ButtonPrimary, 350, 250)
	h.frame()
	want := put.At
	if want != (render.Point{X: 340, Y: 240}) {
		t.Fatalf("dropped at %v", want)
	}

	h.size = render.Point{X: 200, Y: 150}
	h.frame()
	if put.At != (render.Point{X: 140, Y: 90}) {
		t.Errorf("in a smaller view, at %v: want the same distance from the bottom right", put.At)
	}
	h.size = render.Point{X: 300, Y: 50}
	h.frame()
	if put.At != (render.Point{X: 240, Y: 0}) {
		t.Errorf("in a view too short for its distance from the bottom, at %v", put.At)
	}
	h.size = render.Point{X: 400, Y: 300}
	h.frame()
	if put.At != want {
		t.Errorf("the view grown back, at %v; want %v, where it was put", put.At, want)
	}
	if left.At != def {
		t.Errorf("never moved, at %v; want its default %v", left.At, def)
	}
}
