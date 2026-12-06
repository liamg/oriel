package gitui_test

import (
	"strings"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/gitx/gittest"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
)

// Side by side, the grab on a hunk's header is dragged to give the old or new side more of every line.
func TestTheDiffsSidesResize(t *testing.T) {
	r := gittest.New(t)
	r.Write(map[string]string{"notes.txt": "first\nsecond\nthird\n"})
	r.Commit("Ada", "base")
	r.Write(map[string]string{"notes.txt": "first\nchanged\nthird\n"})
	s := apptest.New(t, apptest.Options{WorkDir: r.Dir, Size: render.Point{X: 1200, Y: 800}})
	if err := s.Registry().Options().Set("diff.layout", registry.LayerUser, registry.At{}, "split"); err != nil {
		t.Fatal(err)
	}
	s.Run("diff.open", registry.Args{"root": r.Dir})
	s.Until("the diff drawn", func() bool { return strings.Contains(s.Text(), "changed") })
	s.Quiet()
	textX := func(text string) float32 {
		for _, op := range s.List().Ops {
			if op.Kind == render.OpGlyphs && op.Run.Text == text {
				return op.At.X
			}
		}
		t.Fatalf("%q isn't drawn", text)
		return 0
	}
	oldX, newX := textX("second"), textX("changed")
	at := apptest.Centre(s.Node("Resize the old and new sides").Bounds)
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: at})
	s.Frame()
	if c := s.UI().Cursor(); c != render.CursorResizeCol {
		t.Errorf("over the grab: cursor %v, want %v", c, render.CursorResizeCol)
	}
	s.Drag(at, render.Point{X: at.X + 80, Y: at.Y})
	s.Quiet()
	if moved := textX("second") - oldX; moved != 0 {
		t.Errorf("the old side's text moved %v", moved)
	}
	if moved := textX("changed") - newX; moved < 78 || moved > 82 {
		t.Errorf("dragged 80px right: the new side's text moved %v", moved)
	}
}
