package assistant_test

import (
	"context"
	"image"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/assistant"
	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
)

// The desk buddy: dragged somewhere, it's there again after a restart; Hide Ori puts it away, and its window still
// opens.
func TestTheDeskBuddyStaysWhereItsPut(t *testing.T) {
	state := t.TempDir()
	open := func() *apptest.Scene {
		s := apptest.New(t, apptest.Options{Config: func(cfg *apptest.Config) { cfg.StateDir = state }})
		s.Until("the buddy", func() bool { s.Frame(); return buddyNode(s) != nil })
		return s
	}
	s := open()
	n := buddyNode(s)
	if n == nil {
		t.Fatalf("no buddy:\n%s", s.Text())
	}
	from := apptest.Centre(n.Bounds)
	s.Drag(from, render.Point{X: 200, Y: 300})
	s.Quiet()
	moved := buddyNode(s).Bounds
	if moved == n.Bounds {
		t.Fatal("the drag didn't move it")
	}
	if assistantOf(s).Open() {
		t.Error("the drag opened Ori's window")
	}

	s = open()
	if got := buddyNode(s); got == nil || got.Bounds != moved {
		t.Fatalf("after a restart it's at %v, want %v", got, moved)
	}
	s.Click(apptest.Centre(moved), 0)
	s.Frame()
	if !assistantOf(s).Open() {
		t.Fatal("clicking the buddy didn't open Ori's window")
	}
	s.Run("assistant.close", nil)
	s.Frame()

	if menu := s.RightClick(apptest.Centre(moved)); !strings.Contains(menu, "Hide Ori") {
		t.Fatalf("its menu:\n%s", menu)
	}
	s.ClickNode("Hide Ori")
	s.Until("the buddy gone", func() bool { s.Frame(); return buddyNode(s) == nil })
	s.Run("assistant.toggle", nil) // ⌘/, which Home's start view keeps for its own keys
	s.Frame()
	if !assistantOf(s).Open() {
		t.Error("Ori's window didn't open with the buddy hidden")
	}
}

// buddyNode is the desk buddy in the accessibility tree: Home's rail has an Ori too.
func buddyNode(s *apptest.Scene) *render.AccessNode {
	var find func(n *render.AccessNode) *render.AccessNode
	find = func(n *render.AccessNode) *render.AccessNode {
		if n.Name == "Ori" && n.Bounds.Dx() == 96 && n.Bounds.Dy() == 72 {
			return n
		}
		for _, k := range n.Children {
			if f := find(k); f != nil {
				return f
			}
		}
		return nil
	}
	return find(s.Access())
}

// With the pointer over it, the buddy looks at it, wherever it goes; rubbed (the pointer going back and forth), it
// laughs, and rubbed again it laughs longer; once the pointer's gone it settles.
func TestTheBuddyFollowsThePointerAndLaughsWhenRubbed(t *testing.T) {
	s := apptest.New(t, apptest.Options{})
	s.Until("the buddy", func() bool { s.Frame(); return buddyNode(s) != nil })
	r := buddyNode(s).Bounds
	move := func(x, y float32) {
		s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: render.Point{X: x, Y: y}})
		s.Frame() // it feels the pointer
		s.Frame() // and turns to it
	}
	move(r.Min.X+4, r.Min.Y+4)
	if f := assistantOf(s).Face(); f.Yaw >= 0 || f.Pitch <= 0 {
		t.Errorf("with the pointer at its top left, it looks %v, %v", f.Yaw, f.Pitch)
	}
	move(r.Max.X-4, r.Max.Y-4)
	if f := assistantOf(s).Face(); f.Yaw <= 0 || f.Pitch >= 0 {
		t.Errorf("with the pointer at its bottom right, it looks %v, %v", f.Yaw, f.Pitch)
	}
	if assistantOf(s).Face().Laughing {
		t.Fatal("it laughed at a pointer just passing")
	}
	cx, cy := (r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2
	for i := range 6 {
		move(cx+float32(12*(i%2*2-1)), cy)
	}
	if !assistantOf(s).Face().Laughing {
		t.Fatal("rubbed, it didn't laugh")
	}
	s.PointerLeaves()
	s.Advance(5 * time.Second)
	s.Frame()
	if assistantOf(s).Face().Laughing {
		t.Error("it's still laughing long after")
	}
}

// The resting face: content while nothing waits on the user, tense while CI is red on their PR, content again once
// it merges.
func TestTheFaceRestsOnHowThingsStand(t *testing.T) {
	s, _, _ := assistantScene(t, nil, nil, nil)
	if m := assistantOf(s).Face().Mood; m != 1 {
		t.Fatalf("with nothing waiting the mood is %d", m)
	}
	url := "https://github.com/acme/api/pull/4415"
	s.Registry().Fire(context.Background(), "PrChecksFailed", url, &prui.PrChecksFailed{Number: 4415, URL: url, Title: "Retry the webhook"})
	s.Until("tense", func() bool { s.Frame(); return assistantOf(s).Face().Mood == -1 })
	s.Registry().Fire(context.Background(), "PrMerged", url, &prui.PrMerged{Number: 4415, URL: url, Title: "Retry the webhook"})
	s.Until("content again", func() bool { s.Frame(); return assistantOf(s).Face().Mood == 1 })
}

// Under the pointer the buddy glows round its own outline, wherever the pointer turns its head: the glow is part
// of its picture, so it can't drift off the face. There's no wash over its box.
func TestTheBuddysHoverHugsItsOutline(t *testing.T) {
	s := apptest.New(t, apptest.Options{})
	s.Until("the buddy", func() bool { s.Frame(); return buddyNode(s) != nil })
	r := buddyNode(s).Bounds
	picture := func() *image.RGBA {
		s.Frame()
		s.Frame()
		var img *image.RGBA
		for _, op := range s.List().Ops {
			switch {
			case op.Kind == render.OpRect && op.Rect == r:
				t.Errorf("a wash over the buddy's box: %+v", op.Rect)
			case op.Kind == render.OpImage && op.At == r.Min:
				img = op.Image
			}
		}
		if img == nil {
			t.Fatal("no picture of the buddy")
		}
		return img
	}
	if l, rt := glowWidths(picture()); l > 1 || rt > 1 {
		t.Errorf("a glow %vpx and %vpx wide with no pointer over it", l, rt)
	}
	for name, p := range map[string]render.Point{
		"centre": {X: (r.Min.X + r.Max.X) / 2, Y: (r.Min.Y + r.Max.Y) / 2},
		"corner": {X: r.Min.X + 6, Y: r.Min.Y + 6},
	} {
		s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: p})
		img := picture()
		l, rt := glowWidths(img)
		if l < 3 || rt < 3 {
			t.Errorf("%s: no glow under the pointer (%vpx, %vpx)", name, l, rt)
		}
		if math.Abs(float64(l-rt)) > 1 {
			t.Errorf("%s: the glow reaches %vpx left of the face and %vpx right of it", name, l, rt)
		}
	}
}

// glowWidths is how far the glow reaches past the opaque shape's left and right edges, along the shape's middle row.
func glowWidths(img *image.RGBA) (left, right int) {
	b := img.Bounds()
	top, bottom := b.Max.Y, b.Min.Y
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.RGBAAt(x, y).A >= 200 {
				top, bottom = min(top, y), max(bottom, y)
			}
		}
	}
	y := (top + bottom) / 2
	first, last, solid0, solid1 := -1, -1, -1, -1
	for x := b.Min.X; x < b.Max.X; x++ {
		a := img.RGBAAt(x, y).A
		if a >= 8 {
			if first < 0 {
				first = x
			}
			last = x
		}
		if a >= 200 {
			if solid0 < 0 {
				solid0 = x
			}
			solid1 = x
		}
	}
	return solid0 - first, last - solid1
}

// Ori points at a session that needs you for a glance, with a hand beside its head even when the session's tab is
// straight above it, then rests its hands while it keeps looking.
func TestOriPointsBesideItsHead(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	s.Until("the buddy", func() bool { s.Frame(); return buddyNode(s) != nil })
	s.Run("session.start", registry.Args{"kind": "work", "name": "rounding", "provider": "fake", "repos": []string{lw.Repo}})
	work := lw.Fake.WaitStarted(t)
	s.Quiet()
	s.Drag(apptest.Centre(buddyNode(s).Bounds), render.Point{X: apptest.MockupSize.X / 2, Y: 160}) // under its one tab
	s.PointerLeaves()
	s.Quiet()

	work.Ask(agent.Permission{ID: "p1", Tool: "Bash", Summary: "make e2e"})
	s.Until("Ori looking at it", func() bool { s.Frame(); return assistantOf(s).Face().Look != "" })
	img := buddyPicture(t, s)
	if top, h := topRow(img), img.Bounds().Dy(); top < h/20 {
		t.Errorf("a hand on its head: the picture's top is at row %d of %d", top, h)
	}
	if handsAtRest(img) {
		t.Error("no hand pointing at the session")
	}

	s.Advance(assistant.LookFor + time.Second)
	img = buddyPicture(t, s)
	if assistantOf(s).Face().Look == "" {
		t.Fatal("it stopped looking at a session that still needs you")
	}
	if !handsAtRest(img) {
		t.Error("still pointing after the glance")
	}
}

// buddyPicture is the buddy's picture as drawn now.
func buddyPicture(t *testing.T, s *apptest.Scene) *image.RGBA {
	t.Helper()
	s.Frame()
	s.Frame()
	r := buddyNode(s).Bounds
	for _, op := range s.List().Ops {
		if op.Kind == render.OpImage && op.At == r.Min {
			return op.Image
		}
	}
	t.Fatal("no picture of the buddy")
	return nil
}

func opaque(img *image.RGBA, x, y int) bool { return img.RGBAAt(x, y).A >= 200 }

// topRow is the picture's highest opaque row.
func topRow(img *image.RGBA) int {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if opaque(img, x, y) {
				return y - b.Min.Y
			}
		}
	}
	return b.Dy()
}

// handsAtRest says both hands are low at its sides: something opaque in each outer bottom corner.
func handsAtRest(img *image.RGBA) bool {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	low := func(x0, x1 int) bool {
		for y := h / 2; y < h; y++ {
			for x := x0; x < x1; x++ {
				if opaque(img, b.Min.X+x, b.Min.Y+y) {
					return true
				}
			}
		}
		return false
	}
	return low(0, w/6) && low(w-w/6, w)
}

// Ori blinks, amber eyes too: a session waiting on the user doesn't stop it.
func TestOriBlinksWhileASessionNeedsYou(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	s.Until("the buddy", func() bool { s.Frame(); return buddyNode(s) != nil })
	o := s.UI().Options()
	o.ReducedMotion = false
	s.UI().SetOptions(o)
	s.Run("session.start", registry.Args{"kind": "work", "name": "rounding", "provider": "fake", "repos": []string{lw.Repo}})
	lw.Fake.WaitStarted(t).Ask(agent.Permission{ID: "p1", Tool: "Bash", Summary: "make e2e"})
	s.Until("amber eyes", func() bool { s.Frame(); return assistantOf(s).Face().Alert })
	s.Advance(assistant.LookFor + time.Second) // done pointing; its head holds still on the session

	shut, next := assistant.OriBlink(s.Now())
	if shut {
		_, next = assistant.OriBlink(next)
	}
	s.Advance(next.Sub(s.Now()) + assistant.OriBlinkFor/2)
	blink := buddyPicture(t, s)
	s.Advance(assistant.DriftCycle) // its head's idle drift comes round again; no blink falls there
	if shut, _ := assistant.OriBlink(s.Now()); shut {
		t.Fatal("a blink a drift cycle after another")
	}
	open := buddyPicture(t, s)
	if samePicture(blink, open) {
		t.Error("its eyes didn't shut for a blink")
	}
}
