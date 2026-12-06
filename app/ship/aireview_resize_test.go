package ship_test

import (
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/render"
)

// The second opinion's column beside the diff is dragged by its left edge to resize it: dragged left, it grows.
func TestTheSecondOpinionsColumnResizes(t *testing.T) {
	s := aiReviewScene(t)
	edge := s.Find("Resize the side column")
	if edge == nil {
		t.Fatal("the side column has no edge to drag")
	}
	at := apptest.Centre(edge.Bounds)
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: at})
	s.Frame()
	if c := s.UI().Cursor(); c != render.CursorResizeCol {
		t.Errorf("over the side column's edge: cursor %v, want %v", c, render.CursorResizeCol)
	}
	s.Drag(at, render.Point{X: at.X - 80, Y: at.Y})
	s.Frame()
	if moved := apptest.Centre(s.Find("Resize the side column").Bounds).X - at.X; moved < -81 || moved > -79 {
		t.Errorf("dragged 80px left: the edge moved %v", moved)
	}
}
