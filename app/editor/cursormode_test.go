package editor_test

import (
	"testing"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
)

// The cursor takes its mode's colour, as the status line's mode chip does, easing to it: insert's as i is pressed.
func TestCursorModeColour(t *testing.T) {
	s := flashScene(t)
	th := s.UI().Theme()
	normal, insert := th.C(theme.Accent), th.Tone("editor.cursor.insert", render.Color{})
	if normal == insert {
		t.Fatal("insert's cursor is normal's colour: nothing to see")
	}
	bar := func() (render.Color, bool) {
		at := s.Node("cursor").Bounds
		for _, op := range s.List().Ops {
			if op.Kind == render.OpRect && op.Rect.Min == at.Min {
				return op.Style.Fill, true
			}
		}
		return render.Color{}, false
	}
	keys(s, "i")
	settleFrames(s, 3)
	mid, ok := bar()
	if !ok {
		t.Fatal("no cursor drawn in insert mode")
	}
	if mid == insert || mid == normal {
		t.Errorf("just after i, the cursor is %v, want on its way from %v to %v", mid, normal, insert)
	}
	settleFrames(s, 60)
	if got, _ := bar(); got != insert {
		t.Errorf("settled in insert mode, the cursor is %v, want %v", got, insert)
	}
}
