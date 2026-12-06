package navigator_test

import (
	"os"
	"path/filepath"
	"strings"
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

// The rule between Requests and Repos is dragged to share the column's height between them; the shares are kept for
// the directory, so the next window on it opens with them.
func TestTheNavigatorsSectionsResize(t *testing.T) {
	ps, state := apptest.SidebarProjects(t), t.TempDir()
	s := sessionOn(t, ps, state)
	req, repos := s.NodeRole(render.RoleRegion, "Requests").Bounds, s.NodeRole(render.RoleRegion, "Repos").Bounds
	at := render.Point{X: (req.Min.X + req.Max.X) / 2, Y: req.Max.Y + 1}
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: at})
	s.Frame()
	if c := s.UI().Cursor(); c != render.CursorResizeRow {
		t.Errorf("over the rule under Requests: cursor %v, want %v", c, render.CursorResizeRow)
	}
	s.Drag(at, render.Point{X: at.X, Y: at.Y + 60})
	s.Frame()
	got := s.NodeRole(render.RoleRegion, "Requests").Bounds.Dy()
	if d := got - req.Dy(); d < 59 || d > 61 {
		t.Fatalf("dragged 60px down: Requests grew %v", d)
	}
	if d := repos.Dy() - s.NodeRole(render.RoleRegion, "Repos").Bounds.Dy(); d < 59 || d > 61 {
		t.Errorf("dragged 60px down: Repos shrank %v", d)
	}
	s.Quiet()
	again := sessionOn(t, ps, state)
	if h := again.NodeRole(render.RoleRegion, "Requests").Bounds.Dy(); h < got-1 || h > got+1 {
		t.Errorf("the next window's Requests is %v high, want %v", h, got)
	}
}

// Folded to its icons, the navigator has no edge to drag: the strip keeps its size.
func TestTheNavigatorsStripDoesntResize(t *testing.T) {
	s := sessionOn(t, apptest.SidebarProjects(t), t.TempDir())
	s.Click(apptest.Centre(s.Node("Fold the navigator to its icons").Bounds), 0)
	s.Frame()
	strip := s.Node("Navigator").Bounds
	edge := render.Point{X: strip.Max.X - 1, Y: (strip.Min.Y + strip.Max.Y) / 2}
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: edge})
	s.Frame()
	if c := s.UI().Cursor(); c == render.CursorResizeCol {
		t.Error("the folded strip's edge shows the resize cursor")
	}
}

// kept is the navigator's state file in state, as written so far; "" for none.
func kept(t *testing.T, s *apptest.Scene, state string) string {
	t.Helper()
	s.Quiet()
	files, _ := filepath.Glob(filepath.Join(state, "navigator-*.json"))
	if len(files) == 0 {
		return ""
	}
	b, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A drag of the navigator's edge or its sections' rule writes its state once, as it's let go: a write each frame
// would come back from the file mid-drag as someone else's and move the edge.
func TestADragKeepsTheNavigatorOnceLetGo(t *testing.T) {
	ps, state := apptest.SidebarProjects(t), t.TempDir()
	s := sessionOn(t, ps, state)
	req := s.NodeRole(render.RoleRegion, "Requests").Bounds
	nav := s.Node("Navigator").Bounds
	for _, d := range []struct {
		what     string
		from, by render.Point
		key      string
	}{
		{"the edge", render.Point{X: nav.Max.X - 2, Y: (nav.Min.Y + nav.Max.Y) / 2}, render.Point{X: 80}, `"width"`},
		{"the rule", render.Point{X: (req.Min.X + req.Max.X) / 2, Y: req.Max.Y + 1}, render.Point{Y: 60}, `"shares"`},
	} {
		before := kept(t, s, state)
		s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: d.from})
		s.Frame()
		s.UI().Pointer(render.PointerEvent{Kind: render.PointerPress, Pos: d.from, Buttons: render.ButtonPrimary})
		s.Frame()
		to := render.Point{X: d.from.X + d.by.X, Y: d.from.Y + d.by.Y}
		for i := 1; i <= 4; i++ {
			f := float32(i) / 4
			s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Buttons: render.ButtonPrimary,
				Pos: render.Point{X: d.from.X + d.by.X*f, Y: d.from.Y + d.by.Y*f}})
			s.Frame()
		}
		if got := kept(t, s, state); got != before {
			t.Errorf("dragging %s wrote the state while held: %s", d.what, got)
		}
		s.UI().Pointer(render.PointerEvent{Kind: render.PointerRelease, Pos: to, Buttons: render.ButtonPrimary})
		s.Frame()
		s.Frame()
		if got := kept(t, s, state); !strings.Contains(got, d.key) {
			t.Errorf("let go of %s, the state has no %s: %s", d.what, d.key, got)
		}
	}
}

// Folded, the navigator shown over the content as the pointer rests on its strip is resized by its edge too: the
// drag keeps it shown, though the pointer runs past its edge before it has grown.
func TestThePeeksEdgeResizesIt(t *testing.T) {
	s := sessionOn(t, apptest.SidebarProjects(t), t.TempDir())
	s.Click(apptest.Centre(s.Node("Fold the navigator to its icons").Bounds), 0)
	s.Quiet()
	s.Frame()
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: apptest.Centre(s.Node("Navigator").Bounds)})
	s.Frame()
	s.Frame()
	edge := s.Find("Resize the navigator")
	if edge == nil {
		t.Fatal("resting on the strip didn't show the navigator with its edge")
	}
	at := apptest.Centre(edge.Bounds)
	s.Drag(at, render.Point{X: at.X + 80, Y: at.Y})
	s.Quiet()
	after := s.Find("Resize the navigator")
	if after == nil {
		t.Fatal("dragging its edge put the navigator away")
	}
	if moved := apptest.Centre(after.Bounds).X - at.X; moved < 79 || moved > 81 {
		t.Errorf("dragged 80px right: the edge moved %v", moved)
	}
}
