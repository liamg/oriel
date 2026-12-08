package assistant_test

import (
	"image"
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/assistant"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
)

// Left alone with personality on, now and then the buddy does something of its own; a pointer over it stops it at
// once. Without personality, or with reduced motion, it never does.
func TestTheBuddyDoesThingsByItself(t *testing.T) {
	s := apptest.New(t, apptest.Options{})
	s.Until("the buddy", func() bool { s.Frame(); return buddyNode(s) != nil })
	idle := func(why string) {
		t.Helper()
		for range 20 {
			s.Advance(20 * time.Second)
			s.Frame()
			if a := assistantOf(s).Face().Antic; a != "" {
				t.Fatalf("%s, it played %q", why, a)
			}
		}
	}
	idle("with reduced motion")
	o := s.UI().Options()
	o.ReducedMotion = false
	s.UI().SetOptions(o)
	rest := buddyPicture(t, s)
	var seen string
	for range 20 {
		s.Advance(20 * time.Second)
		s.Frame()
		if seen = assistantOf(s).Face().Antic; seen != "" {
			break
		}
	}
	if seen == "" {
		t.Fatal("left alone for minutes, it did nothing")
	}
	moved := false
	for range 10 {
		s.Advance(150 * time.Millisecond)
		if !samePicture(buddyPicture(t, s), rest) {
			moved = true
			break
		}
	}
	if !moved {
		t.Errorf("playing %q, it didn't move", seen)
	}

	r := buddyNode(s).Bounds
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: apptest.Centre(r)})
	s.Frame()
	s.Frame()
	if a := assistantOf(s).Face().Antic; a != "" {
		t.Errorf("with the pointer over it, it's still playing %q", a)
	}
	s.PointerLeaves()

	if err := s.Registry().Options().Set("assistant.personality", registry.LayerUser, registry.At{}, false); err != nil {
		t.Fatal(err)
	}
	idle("with personality off")
}

// Every antic moves the buddy away from rest, and none takes any part of it out of its picture.
func TestEveryAnticStaysInThePicture(t *testing.T) {
	rest := assistant.RestPicture()
	all := assistant.AnticPictures(9)
	if len(all) < 20 {
		t.Errorf("%d antics, want 20 or so", len(all))
	}
	for name, frames := range all {
		moved := false
		for i, img := range frames {
			if !samePicture(img, rest) {
				moved = true
			}
			if edge := touchesEdge(img); edge != "" {
				t.Errorf("%s, frame %d: cut off at the %s", name, i, edge)
			}
		}
		if !moved {
			t.Errorf("%s never moves", name)
		}
	}
}

func samePicture(a, b *image.RGBA) bool {
	if a.Bounds() != b.Bounds() {
		return false
	}
	for i := range a.Pix {
		if d := int(a.Pix[i]) - int(b.Pix[i]); d > 8 || d < -8 {
			return false
		}
	}
	return true
}

// touchesEdge names an edge of the picture something solid is drawn against, "" for none.
func touchesEdge(img *image.RGBA) string {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		if opaque(img, b.Min.X, y) {
			return "left"
		}
		if opaque(img, b.Max.X-1, y) {
			return "right"
		}
	}
	for x := b.Min.X; x < b.Max.X; x++ {
		if opaque(img, x, b.Min.Y) {
			return "top"
		}
		if opaque(img, x, b.Max.Y-1) {
			return "bottom"
		}
	}
	return ""
}
