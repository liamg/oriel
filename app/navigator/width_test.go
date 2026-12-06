package navigator_test

import (
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/render"
)

// sessionOn is a work session's window on projects, its state kept in state.
func sessionOn(t *testing.T, ps []core.Project, state string) *apptest.Scene {
	t.Helper()
	s := apptest.New(t, apptest.Options{WorkDir: ps[0].Dir, Size: wide, Config: func(c *apptest.Config) { c.StateDir = state }})
	for _, ev := range []core.Event{
		core.SessionSynced{Session: core.SessionState{ID: "eng-2310", Name: "ENG-2310 admin filters", Kind: core.KindWork, Projects: ps}},
		core.SessionFocused{ID: "eng-2310"},
	} {
		if err := s.Store().Apply(ev); err != nil {
			t.Fatal(err)
		}
	}
	s.Quiet()
	s.Frame()
	return s
}

// The navigator's right edge shows the resize cursor and is dragged to resize it; the width is kept for the
// directory, so the next window on it opens at that width.
func TestTheNavigatorsEdgeResizesIt(t *testing.T) {
	ps, state := apptest.SidebarProjects(t), t.TempDir()
	s := sessionOn(t, ps, state)
	nav := s.Node("Navigator").Bounds
	edge := render.Point{X: nav.Max.X - 2, Y: (nav.Min.Y + nav.Max.Y) / 2}
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: edge})
	s.Frame()
	if c := s.UI().Cursor(); c != render.CursorResizeCol {
		t.Errorf("over the navigator's edge: cursor %v, want %v", c, render.CursorResizeCol)
	}
	s.Drag(edge, render.Point{X: edge.X + 80, Y: edge.Y})
	got := s.Node("Navigator").Bounds.Dx()
	if got != nav.Dx()+80 {
		t.Fatalf("dragged 80px: navigator %v wide, want %v", got, nav.Dx()+80)
	}
	s.Quiet()
	again := sessionOn(t, ps, state)
	if w := again.Node("Navigator").Bounds.Dx(); w != got {
		t.Errorf("the next window's navigator is %v wide, want %v", w, got)
	}
}
