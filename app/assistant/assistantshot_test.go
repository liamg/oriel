package assistant_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/render"
)

// "What does this mean?": Ori's screenshot is the window as it is, without Ori's own window or face, with a ring
// where the pointer is and a map of the panes.
func TestOriTakesAScreenshot(t *testing.T) {
	s, ua, _ := asstWorkScene(t)
	ua.Emit(agent.TurnStart{})
	if _, err := settleCall(t, s, asstCall(ua, "focus_file", map[string]any{"project": "pricing", "path": "round.go", "line": 3})); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	win := assistantOf(s).WindowRect()
	if win.Dx() <= 0 {
		t.Fatal("Ori's window isn't up")
	}
	buddy := buddyNode(s)
	if buddy == nil {
		t.Fatal("no buddy")
	}
	ptr := render.Point{X: win.Max.X + 120, Y: win.Min.Y + 40}
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: ptr})
	s.Frame()

	out, err := settleCall(t, s, asstCall(ua, "screenshot", map[string]any{}))
	if err != nil {
		t.Fatal(err)
	}
	text, imgs := agent.ResultParts(out)
	if len(imgs) != 1 || imgs[0].MIME != "image/png" {
		t.Fatalf("no picture: %q", text)
	}
	if !strings.Contains(text, "Panes, in the picture's pixels:\n- ") || !strings.Contains(text, "round.go:3 in pricing") || !strings.Contains(text, "marked with a ring") {
		t.Errorf("the map: %s", text)
	}
	shot, err := png.Decode(bytes.NewReader(imgs[0].Data))
	if err != nil {
		t.Fatal(err)
	}
	if b := shot.Bounds(); max(b.Dx(), b.Dy()) > 1568 {
		t.Errorf("the picture is %v", b)
	}
	drawn := s.Host().Shot(nil)
	k := float32(shot.Bounds().Dx()) / float32(drawn.Bounds().Dx())
	at := func(p render.Point) image.Point { return image.Pt(int(p.X*k), int(p.Y*k)) }
	if r, g, b, _ := shot.At(at(ptr).X+7, at(ptr).Y).RGBA(); r>>8 < 0xc0 || g>>8 > 0x80 || b>>8 < 0x60 {
		t.Errorf("no ring at the pointer: %x %x %x", r>>8, g>>8, b>>8)
	}

	// The window as drawn has Ori in it; the shot doesn't.
	for _, c := range []render.Point{apptest.Centre(win), apptest.Centre(buddy.Bounds)} {
		if p := at(c); sameColour(drawn.At(int(c.X), int(c.Y)), shot.At(p.X, p.Y)) {
			t.Errorf("the shot at %v is as drawn, with Ori in it", p)
		}
	}
}

func sameColour(a, b color.Color) bool {
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	near := func(x, y uint32) bool { return max(x, y)-min(x, y) < 0x0800 }
	return near(ar, br) && near(ag, bg) && near(ab, bb)
}
