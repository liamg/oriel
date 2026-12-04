package sessions_test

import (
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/render"
)

func countOps(s *apptest.Scene, match func(render.Op) bool) int {
	n := 0
	for _, op := range s.List().Ops {
		if match(op) {
			n++
		}
	}
	return n
}

func gradientRect(op render.Op) bool { return op.Kind == render.OpRect && op.Style.Gradient != nil }

func tick(op render.Op) bool { return op.Kind == render.OpGlyphs && op.Run.Text == "✓" }

// A working session's tab shimmers. When its turn ends its spinner closes into a ✓ and holds a moment, then the tab
// shows the quiet mark it settles on, and stops shimmering.
func TestTabTurnDone(t *testing.T) {
	s := tabsScene(t, 1600, 2)
	o := s.UI().Options()
	o.ReducedMotion = false
	s.UI().SetOptions(o)
	s.SetNow(time.Unix(1000, 0))
	s.Quiet()
	step := func(d time.Duration) {
		for el := time.Duration(0); el < d; el += time.Second / 120 {
			s.SetNow(s.Now().Add(time.Second / 120))
			s.Frame()
		}
	}
	step(50 * time.Millisecond)
	working := countOps(s, gradientRect)
	if working < 2 {
		t.Errorf("a working tab draws %d gradient rects, want its shimmer's band", working)
	}
	ticks := countOps(s, tick)

	s.Apply(core.SessionStatusChanged{ID: "s1", Status: core.StatusQuiet})
	step(400 * time.Millisecond)
	if n := countOps(s, tick); n != ticks {
		t.Errorf("400ms after the turn ended, %d ✓ glyphs, want the %d before while the morph holds", n, ticks)
	}
	step(time.Second)
	if n := countOps(s, tick); n != ticks+1 {
		t.Errorf("once the morph's held, %d ✓ glyphs, want the quiet mark's over the %d before", n, ticks)
	}
	s.SetNow(time.Unix(1002, 0))
	step(50 * time.Millisecond)
	if n := countOps(s, gradientRect); n >= working {
		t.Errorf("a quiet tab draws %d gradient rects, no fewer than the %d it shimmered with", n, working)
	}
}
