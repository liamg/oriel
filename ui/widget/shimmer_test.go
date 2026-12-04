package widget

import (
	"testing"
	"time"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui"
)

func gradients(h *harness) int {
	n := 0
	for _, op := range h.list.Ops {
		if op.Kind == render.OpRect && op.Style.Gradient != nil {
			n++
		}
	}
	return n
}

// A shimmer's band sweeps across its node, then rests until its next sweep; with reduced motion it isn't drawn.
func TestShimmer(t *testing.T) {
	build := func(c *ui.Ctx) {
		c.Row("pill", ui.Style{W: ui.Px(120), H: ui.Px(20)}, func(c *ui.Ctx) { Shimmer(c, "s", ShimmerOpts{Radius: 10}) })
	}
	h := motionHarness(t, false, build)
	h.frame()
	h.clock.Advance(100 * time.Millisecond) // into the sweep
	h.frame()
	if gradients(h) != 2 {
		t.Fatalf("as it sweeps, %d gradient rects, want the band's 2", gradients(h))
	}
	if h.u.NextFrame().IsZero() {
		t.Error("a shimmer asked for no frame")
	}
	var xs []float32
	for range 3 {
		h.clock.Advance(130 * time.Millisecond)
		h.frame()
		for _, op := range h.list.Ops {
			if op.Style.Gradient != nil {
				xs = append(xs, op.Rect.Min.X)
				break
			}
		}
	}
	if len(xs) != 3 || !(xs[0] < xs[1] && xs[1] < xs[2]) {
		t.Errorf("the band at %v, want it moving right", xs)
	}
	h.clock.Advance(time.Second)
	h.frame()
	if gradients(h) != 0 {
		t.Errorf("between sweeps, %d gradient rects, want none", gradients(h))
	}

	still := motionHarness(t, true, build)
	still.frame()
	still.frame()
	if gradients(still) != 0 || !still.u.NextFrame().IsZero() {
		t.Errorf("with reduced motion, %d gradient rects and a frame asked at %v, want neither", gradients(still), still.u.NextFrame())
	}
}

// A done spinner closes its arc and draws a ✓ on the spring, then holds it, asking for no more frames.
func TestSpinnerDone(t *testing.T) {
	done := false
	build := func(c *ui.Ctx) { Spinner(c, "spin", SpinnerOpts{Done: done}) }
	h := motionHarness(t, false, build)
	h.frame()
	done = true
	h.frame()
	start := paths(h)
	h.advance(60 * time.Millisecond)
	mid := paths(h)
	h.advance(300 * time.Millisecond)
	end := paths(h)
	if start != 1 || mid != 2 {
		t.Errorf("the arc alone as it starts, then arc and ✓: %d and %d paths", start, mid)
	}
	if end != 1 {
		t.Errorf("settled, %d paths, want the ✓ alone", end)
	}
	if !h.u.NextFrame().IsZero() {
		t.Errorf("settled, it asked for a frame at %v", h.u.NextFrame())
	}
}

// paths is how many paths the frame draws.
func paths(h *harness) int {
	n := 0
	for _, op := range h.list.Ops {
		if op.Kind == render.OpPath {
			n++
		}
	}
	return n
}

// A glow ring glows round the node it's given, as strong as its tone's alpha, and isn't drawn at 0.
func TestGlowRing(t *testing.T) {
	var a uint8 = 200
	build := func(c *ui.Ctx) {
		c.Row("row", ui.Style{}, func(c *ui.Ctx) {
			dot := c.Box("dot", ui.Style{W: ui.Px(9), H: ui.Px(9)}, nil)
			GlowRing(c, "glow", dot, render.Color{R: 255, A: a})
		})
	}
	h := motionHarness(t, false, build)
	h.frame()
	h.frame()
	glows := func() (n int) {
		for _, op := range h.list.Ops {
			if op.Kind == render.OpEffect && op.Effect == render.GlowDisc && op.Color.A == a {
				n++
			}
		}
		return n
	}
	if glows() != 1 {
		t.Errorf("%d glows, want 1", glows())
	}
	a = 0
	h.frame()
	if glows() != 0 {
		t.Errorf("at 0, %d glows, want none", glows())
	}
}
