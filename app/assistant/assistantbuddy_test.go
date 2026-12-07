package assistant_test

import (
	"strings"
	"testing"

	"github.com/liamg/oriel/app/apptest"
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
