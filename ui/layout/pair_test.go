package layout

import (
	"slices"
	"strings"
	"testing"

	"github.com/liamg/oriel/render"
)

var (
	request = ViewRef{ID: "request", Instance: "t1"}
	changes = ViewRef{ID: "diff", Instance: "repo"}
)

// A companion opens beside the main view, in a group of its own; a file opened from there joins its group. Folded,
// the group's views are tabs in the main view's group, the companion's front view in front; unfolded, they're beside
// it again as they were. A flip by hand keeps, whatever the room; the room decides otherwise.
func TestCompanionPair(t *testing.T) {
	r := New()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(r.Open(request, Tab, Opts{}))
	must(r.Open(changes, Companion, Opts{}))
	want := func(what, dump string) {
		t.Helper()
		got := r.Dump()
		if !strings.HasPrefix(got, dump) {
			t.Errorf("%s:\n%s\nwant it to start:\n%s", what, got, dump)
		}
	}
	want("beside", `main
  split h [1 1]
    leaf [*request#t1]
    leaf [*diff#repo]
`)
	must(r.Open(code, Tab, Opts{Beside: &changes}))
	want("a file beside the changes joins their group", `main
  split h [1 1]
    leaf [*request#t1]
    leaf [diff#repo *editor#round.go]
`)
	r.FitPair(false)
	want("folded without room", `main
  leaf [request#t1 diff#repo *editor#round.go]
`)
	if r.Pair == nil || !r.Pair.Tabs || r.Pair.Pinned {
		t.Fatalf("the pair after folding: %+v", r.Pair)
	}
	r.FitPair(true)
	want("beside again with room", `main
  split h [1 1]
    leaf [*request#t1]
    leaf [diff#repo *editor#round.go]
`)
	r.TogglePair()
	want("⌘\\ folds it", `main
  leaf [request#t1 diff#repo *editor#round.go]
`)
	r.FitPair(true)
	want("a flip by hand keeps, whatever the room", `main
  leaf [request#t1 diff#repo *editor#round.go]
`)
	back, err := Restore(r.Save())
	must(err)
	if back.Pair == nil || !back.Pair.Tabs || !back.Pair.Pinned {
		t.Errorf("the pair didn't survive a save: %+v", back.Pair)
	}
	r.TogglePair()
	want("⌘\\ again puts it beside", `main
  split h [1 1]
    leaf [*request#t1]
    leaf [diff#repo *editor#round.go]
`)
	r.Close(changes)
	r.Close(code)
	if r.Pair != nil {
		t.Errorf("the pair outlived its views: %+v", r.Pair)
	}
	want("closed", `main
  leaf [*request#t1]
`)
}

// With nothing in the main area yet, a companion is its first tab; a view moved out of the pair by hand leaves it.
func TestCompanionAlone(t *testing.T) {
	r := New()
	if err := r.Open(changes, Companion, Opts{}); err != nil {
		t.Fatal(err)
	}
	if got := r.Dump(); !strings.HasPrefix(got, "main\n  leaf [*diff#repo]\n") {
		t.Errorf("a companion alone:\n%s", got)
	}
	if err := r.Move(changes, Docked, Opts{Edge: Right}); err != nil {
		t.Fatal(err)
	}
	if r.Pair != nil {
		t.Errorf("docked by hand, it's still the companion: %+v", r.Pair)
	}
}

// A dock shrinks to its strip and opens whole again; its views show only while it's whole. A view popped out of a
// dock floats, and goes back to that dock.
func TestDockShrinksAndPopsOut(t *testing.T) {
	r := New()
	console := ViewRef{ID: "agent-console"}
	if err := r.Open(console, Docked, Opts{Edge: Bottom, Shrunk: true}); err != nil {
		t.Fatal(err)
	}
	if d := r.Docks[Bottom]; !d.Open || !d.Shrunk || slices.Contains(r.Visible(), console) {
		t.Fatalf("opened shrunk: %+v, visible %v", d, r.Visible())
	}
	r.ShrinkDock(Bottom, false)
	if !slices.Contains(r.Visible(), console) {
		t.Errorf("opened whole, the console isn't visible: %v", r.Visible())
	}
	r.ShrinkDock(Bottom, true)
	if err := r.Open(term, Docked, Opts{Edge: Bottom}); err != nil {
		t.Fatal(err)
	}
	if r.Docks[Bottom].Shrunk {
		t.Error("a view opened in a shrunk dock left it shrunk")
	}
	if err := r.Open(probs, Docked, Opts{Edge: Bottom, Shrunk: true}); err != nil {
		t.Fatal(err)
	}
	if d := r.Docks[Bottom]; d.Shrunk || d.Leaf.Tabs[d.Leaf.Active] != term {
		t.Errorf("a view opened shrunk shrank a dock open whole, or took its front: %+v", d)
	}
	if err := r.PopOut(console, render.XYWH(100, 100, 600, 300)); err != nil {
		t.Fatal(err)
	}
	if got := r.Dump(); !strings.Contains(got, "float 100,100 600x300 from bottom [*agent-console]") {
		t.Errorf("popped out:\n%s", got)
	}
	if err := r.DockBack(console); err != nil {
		t.Fatal(err)
	}
	if w := r.Find(console); w == nil || w.Placement != Docked || w.Edge != Bottom || len(r.Floats) != 0 {
		t.Errorf("docked back at %+v, floats %v", w, r.Floats)
	}
}

// A page that takes the whole width folds the companion behind it, keeping itself in front; the conversation back in
// front puts the companion beside it again.
func TestCompanionFoldsBehindAWidePage(t *testing.T) {
	r := New()
	ship := ViewRef{ID: "ship"}
	for _, op := range []struct {
		v ViewRef
		p Placement
	}{{request, Tab}, {changes, Companion}} {
		if err := r.Open(op.v, op.p, Opts{}); err != nil {
			t.Fatal(err)
		}
	}
	r.Focus = &request
	if err := r.Open(ship, Tab, Opts{}); err != nil {
		t.Fatal(err)
	}
	r.FoldPairBehind()
	if got := r.Dump(); !strings.HasPrefix(got, "main\n  leaf [request#t1 *ship diff#repo]\n") || !r.Pair.Behind {
		t.Fatalf("folded behind the page:\n%s", got)
	}
	if front, ok := r.PairFront(); !ok || front != ship {
		t.Errorf("in front: %v", front)
	}
	r.UnfoldPair()
	if got := r.Dump(); !strings.HasPrefix(got, "main\n  split h [1 1]\n    leaf [request#t1 *ship]\n    leaf [*diff#repo]\n") || r.Pair.Behind {
		t.Errorf("unfolded:\n%s", got)
	}
}

// Shrunk, the companion leaves the tree for a strip beside the main view, still open: the room no longer decides, and
// opening it, or UnshrinkPair, puts it back beside the main view. A shrunk companion folded into the main view's group
// leaves it the same way, and closing it closes it.
func TestCompanionShrinksBesideTheMainView(t *testing.T) {
	r := New()
	for _, op := range []struct {
		v ViewRef
		p Placement
	}{{request, Tab}, {changes, Companion}} {
		if err := r.Open(op.v, op.p, Opts{}); err != nil {
			t.Fatal(err)
		}
	}
	r.Focus = &changes
	r.ShrinkPair()
	if got := r.Dump(); !strings.HasPrefix(got, "main\n  leaf [*request#t1]\n") || !r.Pair.Shrunk || r.InPair(changes) {
		t.Fatalf("shrunk:\n%s", got)
	}
	if r.Find(changes) != nil || !slices.Contains(r.All(), changes) || slices.Contains(r.Shown(), changes) {
		t.Errorf("shrunk, the companion isn't kept out of sight: all %v, shown %v", r.All(), r.Shown())
	}
	if r.Focus == nil || *r.Focus != request {
		t.Errorf("focus %v, want it on the request", r.Focus)
	}
	r.FitPair(true)
	if !r.Pair.Shrunk {
		t.Error("the room opened a companion shrunk by hand")
	}
	if err := r.Open(changes, Companion, Opts{}); err != nil {
		t.Fatal(err)
	}
	if got := r.Dump(); !strings.HasPrefix(got, "main\n  split h [1 1]\n    leaf [*request#t1]\n    leaf [*diff#repo]\n") || r.Pair.Shrunk || !r.InPair(changes) {
		t.Fatalf("opened again:\n%s", got)
	}

	r.FoldPair()
	r.ShrinkPair()
	if got := r.Dump(); !strings.HasPrefix(got, "main\n  leaf [*request#t1]\n") || !r.Pair.Shrunk {
		t.Fatalf("shrunk from folded:\n%s", got)
	}
	r.UnshrinkPair()
	if got := r.Dump(); !strings.HasPrefix(got, "main\n  split h [1 1]\n    leaf [*request#t1]\n    leaf [*diff#repo]\n") {
		t.Fatalf("unshrunk:\n%s", got)
	}
	r.ShrinkPair()
	r.Close(changes)
	if r.Pair != nil || slices.Contains(r.All(), changes) {
		t.Errorf("closed while shrunk, the companion stays: %+v", r.Pair)
	}
}
