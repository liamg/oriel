package panes

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/internal/clock/clocktest"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/render/raster"
	"github.com/liamg/oriel/render/snapshot"
	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/layout"
)

// The views the tests lay out.
var (
	code  = layout.ViewRef{ID: "editor", Instance: "round.go"}
	test  = layout.ViewRef{ID: "editor", Instance: "round_test.go"}
	term  = layout.ViewRef{ID: "terminal", Instance: "1"}
	probs = layout.ViewRef{ID: "problems"}
	tree  = layout.ViewRef{ID: "explorer"}
	reqs  = layout.ViewRef{ID: "requests"}
)

// start is a typical arrangement: two files in main, the explorer docked left, problems and a
// terminal in the bottom dock.
func start(t *testing.T) *layout.Root {
	t.Helper()
	r := layout.New()
	for _, op := range []struct {
		v layout.ViewRef
		p layout.Placement
		o layout.Opts
	}{
		{code, layout.Tab, layout.Opts{}}, {test, layout.Tab, layout.Opts{}}, {tree, layout.Docked, layout.Opts{Edge: layout.Left}},
		{probs, layout.Docked, layout.Opts{Edge: layout.Bottom}}, {term, layout.Docked, layout.Opts{Edge: layout.Bottom}},
	} {
		if err := r.Open(op.v, op.p, op.o); err != nil {
			t.Fatal(err)
		}
	}
	r.Focus = &code
	r.Main.Active = 0
	return r
}

var screen = render.Point{X: 1200, Y: 800}

type harness struct {
	t     *testing.T
	u     *ui.UI
	r     *layout.Root
	panes Panes
	list  *render.List
	clock *clocktest.Fake
	held  bool    // the primary button is down, for moves
	draw  Content // each view's content; its name when nil
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	ts, err := typeset.NewBundled()
	if err != nil {
		t.Fatal(err)
	}
	st, _ := theme.Stack(theme.Builtins(), "oriel")
	th, err := theme.Resolve(st, theme.Dark)
	if err != nil {
		t.Fatal(err)
	}
	u := ui.New(ts, ui.TextStyle{Font: typeset.FontSpec{Family: typeset.UI, Size: 12}})
	u.SetTheme(th)
	u.SetOptions(func() ui.Options { o := u.Options(); o.ReducedMotion = true; return o }())
	h := &harness{t: t, u: u, r: start(t), clock: clocktest.New(time.Unix(1000, 0))}
	u.SetClock(h.clock)
	h.frame()
	h.frame()
	return h
}

func (h *harness) frame() {
	draw := h.draw
	if draw == nil {
		draw = func(c *ui.Ctx, v layout.ViewRef, focused bool) { c.Text("name", v.String(), ui.TextStyle{}) }
	}
	h.list = new(render.List)
	h.u.Frame(h.list.Record(1), screen, func(c *ui.Ctx) { View(c, "layout", h.r, &h.panes, draw) })
}

func (h *harness) ptr(k render.PointerKind, p render.Point) {
	b := render.Buttons(0)
	if k == render.PointerPress || k == render.PointerRelease || k == render.PointerMove && h.held {
		b = render.ButtonPrimary
	}
	h.u.Pointer(render.PointerEvent{Kind: k, Pos: p, Buttons: b})
	h.frame()
}

// tabAt is the centre of v's tab, from the latest frame's display list.
func (h *harness) tabAt(v layout.ViewRef) render.Point {
	for _, op := range h.list.Ops {
		if op.Kind == render.OpGlyphs && op.Run.Text == v.String() && op.At.Y < 1000 {
			// Tab labels sit in 30px strips; the content's copy of the name is lower down its pane.
			if row := int(op.At.Y); row%30 >= 10 && h.isTab(op) {
				return render.Point{X: op.At.X + 10, Y: op.At.Y - 4}
			}
		}
	}
	h.t.Fatalf("no tab for %s", v)
	return render.Point{}
}

func (h *harness) isTab(op render.Op) bool {
	return op.Run.Font.Size == 12 && op.Color != (render.Color{})
}

func TestRenderSnapshot(t *testing.T) {
	h := newHarness(t)
	snapshot.Golden(t, "testdata/view-start.list", []byte(snapshot.List(h.list)))
}

// Drag the terminal's tab over every drop target, pinning what lights up, then drop it on each.
func TestDragToEveryTarget(t *testing.T) {
	targets := []struct {
		name string
		at   func(main render.Rect) render.Point
	}{
		{"main, left edge", func(m render.Rect) render.Point { return render.Point{X: m.Min.X + m.Dx()*.1, Y: m.Min.Y + m.Dy()/2} }},
		{"main, right edge", func(m render.Rect) render.Point { return render.Point{X: m.Min.X + m.Dx()*.9, Y: m.Min.Y + m.Dy()/2} }},
		{"main, top edge", func(m render.Rect) render.Point { return render.Point{X: m.Min.X + m.Dx()/2, Y: m.Min.Y + m.Dy()*.1} }},
		{"main, bottom edge", func(m render.Rect) render.Point { return render.Point{X: m.Min.X + m.Dx()/2, Y: m.Min.Y + m.Dy()*.9} }},
		{"main, middle", func(m render.Rect) render.Point { return render.Point{X: m.Min.X + m.Dx()/2, Y: m.Min.Y + m.Dy()/2} }},
		{"the left window edge", func(render.Rect) render.Point { return render.Point{X: 5, Y: 300} }},
		{"the right window edge", func(render.Rect) render.Point { return render.Point{X: screen.X - 5, Y: 300} }},
		{"the bottom window edge", func(render.Rect) render.Point { return render.Point{X: 600, Y: screen.Y - 5} }},
		{"the left dock", func(render.Rect) render.Point { return render.Point{X: 120, Y: 300} }},
	}
	var b strings.Builder
	for _, tg := range targets {
		h := newHarness(t)
		main := h.panes.Rects(h.u)[h.r.Main]
		from := h.tabAt(term)
		h.held = true
		h.ptr(render.PointerMove, from)
		h.ptr(render.PointerPress, from)
		h.ptr(render.PointerMove, render.Point{X: from.X + 10, Y: from.Y - 10})
		to := tg.at(main)
		h.ptr(render.PointerMove, to)
		h.ptr(render.PointerMove, to)
		fmt.Fprintf(&b, "=== %s at %v,%v\n", tg.name, to.X, to.Y)
		for _, op := range h.list.Ops {
			if op.Kind == render.OpRect && op.Style.Width == 1.5 {
				fmt.Fprintf(&b, "lit %s\n", strings.TrimPrefix(snapshot.List(&render.List{Ops: []render.Op{op}}), "rect "))
			}
		}
		fmt.Fprintf(&b, "label %q\n", h.dropLabel())
		h.held = false
		h.ptr(render.PointerRelease, to)
		b.WriteString(h.r.Dump())
	}
	snapshot.Golden(t, "testdata/drag.golden", []byte(b.String()))
}

func TestClickTabAndContent(t *testing.T) {
	h := newHarness(t)
	h.ptr(render.PointerMove, h.tabAt(probs))
	p := h.tabAt(probs)
	h.ptr(render.PointerPress, p)
	h.ptr(render.PointerRelease, p)
	if w := h.r.Find(probs); w.Leaf.Tabs[w.Leaf.Active] != probs || h.r.Focus == nil || *h.r.Focus != probs {
		t.Errorf("clicking problems' tab: %s", h.r.Dump())
	}
}

func TestSplitterDrag(t *testing.T) {
	h := newHarness(t)
	if err := h.r.Move(term, layout.Split, layout.Opts{Side: layout.SideRight}); err != nil {
		t.Fatal(err)
	}
	h.frame()
	h.frame()
	rects := h.panes.Rects(h.u)
	var left render.Rect
	for l, rc := range rects {
		if len(l.Tabs) > 0 && l.Tabs[0] == code {
			left = rc
		}
	}
	x := left.Max.X
	h.held = true
	h.ptr(render.PointerMove, render.Point{X: x, Y: 300})
	h.ptr(render.PointerPress, render.Point{X: x, Y: 300})
	h.ptr(render.PointerMove, render.Point{X: x + 100, Y: 300})
	h.held = false
	h.ptr(render.PointerRelease, render.Point{X: x + 100, Y: 300})
	if w := h.r.Main.Weights; !(w[0] > w[1]) {
		t.Errorf("dragging the splitter right: weights %v", w)
	}
}

// A splitter moves as far as it's dragged though the press and the first moves come in before a frame is built, as
// they do on a busy machine: the drag is measured from where the press went down.
func TestSplitterDragBeforeAFrame(t *testing.T) {
	h := newHarness(t)
	if err := h.r.Move(term, layout.Split, layout.Opts{Side: layout.SideRight}); err != nil {
		t.Fatal(err)
	}
	h.frame()
	h.frame()
	var left, right render.Rect
	for l, rc := range h.panes.Rects(h.u) {
		if len(l.Tabs) > 0 && l.Tabs[0] == code {
			left = rc
		}
		if len(l.Tabs) > 0 && l.Tabs[0] == term {
			right = rc
		}
	}
	x, y := left.Max.X, float32(300)
	send := func(k render.PointerKind, dx float32, b render.Buttons) {
		h.u.Pointer(render.PointerEvent{Kind: k, Pos: render.Point{X: x + dx, Y: y}, Buttons: b})
	}
	send(render.PointerMove, 0, 0)
	h.frame()
	send(render.PointerPress, 0, render.ButtonPrimary)
	send(render.PointerMove, 30, render.ButtonPrimary) // no frame yet
	h.frame()
	send(render.PointerMove, 100, render.ButtonPrimary)
	h.frame()
	send(render.PointerRelease, 100, render.ButtonPrimary)
	h.frame()
	w := h.r.Main.Weights
	moved := w[0]/(w[0]+w[1])*(left.Dx()+right.Dx()) - left.Dx()
	if moved < 99 || moved > 101 {
		t.Errorf("a 100px drag moved the split %.1fpx", moved)
	}
}

func TestFocusDir(t *testing.T) {
	h := newHarness(t)
	if err := h.r.Move(term, layout.Split, layout.Opts{Side: layout.SideRight}); err != nil {
		t.Fatal(err)
	}
	h.r.Focus = &code
	h.frame()
	h.frame()
	rects := h.panes.Rects(h.u)
	for _, step := range []struct {
		d    layout.Dir
		want layout.ViewRef
	}{{layout.DirRight, term}, {layout.DirLeft, code}, {layout.DirLeft, tree}, {layout.DirRight, code}, {layout.DirDown, probs}, {layout.DirUp, code}} {
		h.r.FocusDir(step.d, rects)
		if *h.r.Focus != step.want {
			t.Fatalf("⌃W %s: focus %s, want %s", step.d, h.r.Focus, step.want)
		}
	}
}

// A drag in progress, as drawn: the terminal's tab over main's right edge, which lights up.
func TestDragShot(t *testing.T) {
	h := newHarness(t)
	main := h.panes.Rects(h.u)[h.r.Main]
	from := h.tabAt(term)
	h.held = true
	h.ptr(render.PointerMove, from)
	h.ptr(render.PointerPress, from)
	h.ptr(render.PointerMove, render.Point{X: from.X + 10, Y: from.Y - 10})
	to := render.Point{X: main.Min.X + main.Dx()*.9, Y: main.Min.Y + main.Dy()/2}
	h.ptr(render.PointerMove, to)
	h.ptr(render.PointerMove, to)
	bg := h.u.Theme().C(theme.BgBase)
	snapshot.GoldenPNG(t, "testdata/drag-right.png", raster.Render(h.list, screen, 1, bg), 0.02, 0.001)
}

// A dock slides shut and open from its edge, its content fading, on the motion spring: the start, a midpoint
// and the settled frame; with reduced motion it jumps.
func TestDockMotion(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		h := newHarness(t)
		o := h.u.Options()
		o.ReducedMotion = reduced
		h.u.SetOptions(o)
		var b strings.Builder
		step := func(name string, d time.Duration) {
			for el := time.Duration(0); el < d; el += time.Second / 120 {
				h.clock.Advance(time.Second / 120)
				h.frame()
			}
			if d == 0 {
				h.frame()
			}
			fmt.Fprintf(&b, "== %s\n%s", name, snapshot.List(h.list))
		}
		for _, open := range []bool{false, true} {
			h.r.Docks[layout.Bottom].Open = open
			step(fmt.Sprintf("open=%v start", open), 0)
			step(fmt.Sprintf("open=%v mid", open), 60*time.Millisecond)
			step(fmt.Sprintf("open=%v settled", open), 250*time.Millisecond)
		}
		name := "testdata/dock-motion.list"
		if reduced {
			name = "testdata/dock-motion-reduced.list"
		}
		snapshot.Golden(t, name, []byte(b.String()))
		if !h.u.NextFrame().IsZero() && h.u.NextFrame().Equal(h.clock.Now()) {
			t.Error("the dock is still moving after 310 ms")
		}
	}
}

// A dock's inner edge is a handle: the resize cursor over it, and a drag changes the dock's size.
func TestDockEdgeDrag(t *testing.T) {
	h := newHarness(t)
	left, ok := h.dockRect(layout.Left)
	bottom, ok2 := h.dockRect(layout.Bottom)
	if !ok || !ok2 {
		t.Fatal("no left or bottom dock")
	}
	for _, d := range []struct {
		e      layout.Edge
		at     render.Point
		by     render.Point
		cursor render.Cursor
		grows  float32
	}{
		{layout.Left, render.Point{X: left.Max.X, Y: 300}, render.Point{X: 80}, render.CursorResizeCol, 80},
		{layout.Bottom, render.Point{X: 600, Y: bottom.Min.Y}, render.Point{Y: -50}, render.CursorResizeRow, 50},
	} {
		before := h.r.Docks[d.e].Size
		h.ptr(render.PointerMove, d.at)
		if c := h.u.Cursor(); c != d.cursor {
			t.Errorf("%s edge: cursor %v, want %v", d.e, c, d.cursor)
		}
		h.held = true
		h.ptr(render.PointerPress, d.at)
		h.ptr(render.PointerMove, render.Point{X: d.at.X + d.by.X, Y: d.at.Y + d.by.Y})
		h.held = false
		h.ptr(render.PointerRelease, render.Point{X: d.at.X + d.by.X, Y: d.at.Y + d.by.Y})
		if got := h.r.Docks[d.e].Size - before; got != d.grows {
			t.Errorf("%s edge dragged: grew %v, want %v", d.e, got, d.grows)
		}
	}
}

// dockRect is where e's dock was drawn, found by its accessible name.
func (h *harness) dockRect(e layout.Edge) (render.Rect, bool) {
	var find func(n *render.AccessNode) (render.Rect, bool)
	find = func(n *render.AccessNode) (render.Rect, bool) {
		if n.Name == dockNames[e] {
			return n.Bounds, true
		}
		for _, k := range n.Children {
			if r, ok := find(k); ok {
				return r, true
			}
		}
		return render.Rect{}, false
	}
	return find(h.u.AccessTree())
}

// A view opened for a project names it on its tab ("api · tree"), and a tab Lead gives a colour leads with that
// colour's square and the tooltip Tip gives.
func TestTabProjectAndLead(t *testing.T) {
	h := newHarness(t)
	scoped := layout.ViewRef{ID: "tree", Project: "api"}
	if err := h.r.Open(scoped, layout.Docked, layout.Opts{Edge: layout.Left}); err != nil {
		t.Fatal(err)
	}
	square := render.Color{R: 0xa7, G: 0x8b, B: 0xfa, A: 0xff}
	h.panes.Lead = func(v layout.ViewRef) (render.Color, bool) { return square, v == code }
	h.panes.Tip = func(v layout.ViewRef) string {
		if v == code {
			return "api · proto/usage.proto"
		}
		return ""
	}
	h.frame()
	labelled, led := false, false
	var at render.Point
	for _, op := range h.list.Ops {
		if op.Kind == render.OpGlyphs && op.Run.Text == "api · tree" {
			labelled = true
		}
		if op.Kind == render.OpGlyphs && op.Run.Text == code.String() && h.isTab(op) && at == (render.Point{}) {
			at = render.Point{X: op.At.X + 10, Y: op.At.Y - 4}
		}
		if op.Kind == render.OpRect && op.Style.Fill == square {
			led = true
		}
	}
	if !labelled {
		t.Error("the scoped view's tab doesn't name its project")
	}
	if !led {
		t.Error("no lead square on the code tab")
	}
	h.ptr(render.PointerMove, at)
	h.clock.Advance(time.Second)
	h.frame()
	h.frame()
	tipped := false
	for _, op := range h.list.Ops {
		if op.Kind == render.OpGlyphs && strings.Contains(op.Run.Text, "proto/usage.proto") {
			tipped = true
		}
	}
	if !tipped {
		t.Errorf("hovering the tab at %v doesn't show its tooltip", at)
	}
}

// A dock holding one view shows it under a header (its project and title, and a close), not a strip of one tab;
// a second view there brings the tabs back. Main's leaves keep their tabs.
func TestDockedViewAloneHasAHeader(t *testing.T) {
	h := newHarness(t)
	scoped := layout.ViewRef{ID: "tree", Project: "api"}
	h.r.Close(tree)
	if err := h.r.Open(scoped, layout.Docked, layout.Opts{Edge: layout.Left}); err != nil {
		t.Fatal(err)
	}
	h.frame()
	tabs := func() (lists, tabs int, names []string) {
		var walk func(n *ui.AccessNode)
		walk = func(n *ui.AccessNode) {
			switch n.Role {
			case ui.RoleTabList:
				lists++
			case ui.RoleTab:
				tabs++
				names = append(names, n.Name)
			}
			for _, k := range n.Children {
				walk(k)
			}
		}
		walk(h.u.AccessTree())
		return
	}
	// main's two files and the bottom dock's two views are tabs; the left dock's one view isn't.
	if lists, n, names := tabs(); lists != 2 || n != 4 || slices.ContainsFunc(names, func(s string) bool { return strings.Contains(s, "tree") }) {
		t.Errorf("with one view in the left dock: %d tab lists, %d tabs %q; want 2 and 4, none for tree", lists, n, names)
	}
	header := false
	for _, op := range h.list.Ops {
		if op.Kind == render.OpGlyphs && op.Run.Text == "TREE" {
			header = true
		}
	}
	if !header {
		t.Error("no header naming the docked view")
	}
	if err := h.r.Open(layout.ViewRef{ID: "outline"}, layout.Docked, layout.Opts{Edge: layout.Left}); err != nil {
		t.Fatal(err)
	}
	h.frame()
	if lists, _, _ := tabs(); lists != 3 {
		t.Errorf("with two views in the left dock: %d tab lists, want 3", lists)
	}
}

// Alone puts a view in its dock by itself: what was there closes.
func TestOpenAlone(t *testing.T) {
	r := start(t)
	other := layout.ViewRef{ID: "outline"}
	if err := r.Open(other, layout.Docked, layout.Opts{Edge: layout.Left, Alone: true}); err != nil {
		t.Fatal(err)
	}
	if got := r.Docks[layout.Left].Leaf.Tabs; len(got) != 1 || got[0] != other {
		t.Errorf("left dock = %v, want only %v", got, other)
	}
}

// More tabs than the strip fits, the last active: scrolled back to the start, by the wheel or a trackpad, the strip
// stays there rather than jumping back to the active tab each frame, and counts the tabs past its right edge.
func TestTabStripScrollsAwayFromTheActiveTab(t *testing.T) {
	h := newHarness(t)
	var first, last layout.ViewRef
	for i := range 40 {
		last = layout.ViewRef{ID: "editor", Instance: fmt.Sprintf("file%02d.go", i)}
		if i == 0 {
			first = last
		}
		if err := h.r.Open(last, layout.Tab, layout.Opts{}); err != nil {
			t.Fatal(err)
		}
	}
	h.r.Focus = &last
	for range 3 {
		h.frame()
	}
	if !h.tabShown(last) || h.tabShown(first) {
		t.Fatal("the last tab active, the strip isn't scrolled to it")
	}
	h.u.Pointer(render.PointerEvent{Kind: render.PointerScroll, Pos: h.tabAt(last), Scroll: render.Point{Y: -1e5}})
	for range 5 {
		h.frame()
	}
	if !h.tabShown(first) {
		t.Fatal("scrolled to the start, the strip came back to the active tab")
	}
	if !slices.ContainsFunc(h.list.Ops, func(op render.Op) bool { return op.Kind == render.OpGlyphs && strings.HasSuffix(op.Run.Text, " ›") }) {
		t.Error("no count of the tabs past the strip's right edge")
	}
}

// tabShown is whether v's tab label is drawn on screen in the latest frame.
func (h *harness) tabShown(v layout.ViewRef) bool {
	for _, op := range h.list.Ops {
		if op.Kind == render.OpGlyphs && op.Run.Text == v.String() && h.isTab(op) && op.At.X >= 0 && op.At.X < screen.X {
			return true
		}
	}
	return false
}

// A view split off main and dragged back into the middle of another leaf joins that leaf's tabs, from either side.
func TestDragSplitIntoTabs(t *testing.T) {
	for _, side := range []layout.Side{layout.SideLeft, layout.SideRight, layout.SideUp, layout.SideDown} {
		t.Run(string(side), func(t *testing.T) {
			h := newHarness(t)
			if err := h.r.Move(term, layout.Split, layout.Opts{Side: side, Beside: &code}); err != nil {
				t.Fatal(err)
			}
			h.frame()
			h.frame()
			from := h.tabAt(term)
			rc := h.panes.Rects(h.u)[h.r.Find(code).Leaf]
			to := render.Point{X: rc.Min.X + rc.Dx()/2, Y: rc.Min.Y + rc.Dy()/2}
			h.held = true
			h.ptr(render.PointerMove, from)
			h.ptr(render.PointerPress, from)
			h.ptr(render.PointerMove, render.Point{X: from.X + 10, Y: from.Y - 10})
			h.ptr(render.PointerMove, to)
			h.ptr(render.PointerMove, to)
			h.held = false
			h.ptr(render.PointerRelease, to)
			h.frame()
			if w := h.r.Find(term); w == nil || w.Leaf != h.r.Main || !slices.Contains(w.Leaf.Tabs, code) {
				t.Errorf("the terminal didn't join the editor's tabs:\n%s", h.r.Dump())
			}
		})
	}
}

// Closing a split's only tab by its ✕ takes the split away, from either side.
func TestCloseSplitByItsX(t *testing.T) {
	for _, side := range []layout.Side{layout.SideLeft, layout.SideRight} {
		t.Run(string(side), func(t *testing.T) {
			h := newHarness(t)
			if err := h.r.Move(term, layout.Split, layout.Opts{Side: side, Beside: &code}); err != nil {
				t.Fatal(err)
			}
			h.frame()
			h.frame()
			x := h.access("Close " + term.String())
			if x == nil {
				t.Fatal("no ✕ on the terminal's tab")
			}
			at := render.Point{X: (x.Bounds.Min.X + x.Bounds.Max.X) / 2, Y: (x.Bounds.Min.Y + x.Bounds.Max.Y) / 2}
			h.ptr(render.PointerMove, at)
			h.ptr(render.PointerPress, at)
			h.ptr(render.PointerRelease, at)
			h.frame()
			if h.r.Find(term) != nil || !h.r.Main.IsLeaf() {
				t.Errorf("the split didn't close:\n%s", h.r.Dump())
			}
		})
	}
}

func (h *harness) access(name string) *render.AccessNode {
	var find func(n *render.AccessNode) *render.AccessNode
	find = func(n *render.AccessNode) *render.AccessNode {
		if n == nil || n.Name == name {
			return n
		}
		for _, k := range n.Children {
			if f := find(k); f != nil {
				return f
			}
		}
		return nil
	}
	return find(h.u.AccessTree())
}

// dropLabel is the label naming what a drop does, from the latest frame.
func (h *harness) dropLabel() string {
	for _, op := range h.list.Ops {
		if op.Kind == render.OpGlyphs && op.Run.Font.Weight == typeset.SemiBold && op.Run.Font.Size == 12 {
			return op.Run.Text
		}
	}
	return ""
}

// A tab dragged into the middle of a group lights its tab strip, with a slot for the new tab after the last.
func TestDragIntoTabsShowsTheSlot(t *testing.T) {
	h := newHarness(t)
	main := h.panes.Rects(h.u)[h.r.Main]
	from := h.tabAt(term)
	h.held = true
	h.ptr(render.PointerMove, from)
	h.ptr(render.PointerPress, from)
	h.ptr(render.PointerMove, render.Point{X: from.X + 10, Y: from.Y - 10})
	to := render.Point{X: main.Min.X + main.Dx()/2, Y: main.Min.Y + main.Dy()/2}
	h.ptr(render.PointerMove, to)
	h.ptr(render.PointerMove, to)
	if got := h.dropLabel(); got != "Tab with editor#round.go" {
		t.Errorf("label %q", got)
	}
	bg := h.u.Theme().C(theme.BgBase)
	snapshot.GoldenPNG(t, "testdata/drag-tab.png", raster.Render(h.list, screen, 1, bg), 0.02, 0.001)
}

// Over a floating pane, a drop floats: the target is only outlined, dashed, with no glow.
func TestDragToFloatIsDashed(t *testing.T) {
	h := newHarness(t)
	if err := h.r.Move(probs, layout.Floating, layout.Opts{Rect: render.XYWH(400, 150, 500, 300)}); err != nil {
		t.Fatal(err)
	}
	h.frame()
	h.frame()
	from := h.tabAt(test)
	h.held = true
	h.ptr(render.PointerMove, from)
	h.ptr(render.PointerPress, from)
	h.ptr(render.PointerMove, render.Point{X: from.X + 10, Y: from.Y - 10})
	to := render.Point{X: 650, Y: 300}
	h.ptr(render.PointerMove, to)
	h.ptr(render.PointerMove, to)
	if got := h.dropLabel(); got != "Float" {
		t.Errorf("label %q", got)
	}
	bg := h.u.Theme().C(theme.BgBase)
	snapshot.GoldenPNG(t, "testdata/drag-float.png", raster.Render(h.list, screen, 1, bg), 0.02, 0.001)
	h.held = false
	h.ptr(render.PointerRelease, to)
	if w := h.r.Find(test); w == nil || w.Placement != layout.Floating {
		t.Errorf("the drop didn't float:\n%s", h.r.Dump())
	}
}

// A view opened Fixed stays in its dock: dragging its header doesn't move it, and Drop refuses it.
func TestFixedViewDoesNotMove(t *testing.T) {
	h := newHarness(t)
	if err := h.r.Open(tree, layout.Docked, layout.Opts{Edge: layout.Left, Fixed: true}); err != nil {
		t.Fatal(err)
	}
	h.frame()
	left, ok := h.dockRect(layout.Left)
	if !ok {
		t.Fatal("no left dock")
	}
	from := render.Point{X: left.Min.X + 40, Y: left.Min.Y + 15}
	main := h.panes.Rects(h.u)[h.r.Main]
	to := render.Point{X: main.Min.X + main.Dx()/2, Y: main.Min.Y + main.Dy()/2}
	h.held = true
	h.ptr(render.PointerMove, from)
	h.ptr(render.PointerPress, from)
	h.ptr(render.PointerMove, render.Point{X: from.X + 10, Y: from.Y + 10})
	h.ptr(render.PointerMove, to)
	h.held = false
	h.ptr(render.PointerRelease, to)
	if w := h.r.Find(tree); w == nil || w.Placement != layout.Docked || w.Edge != layout.Left {
		t.Errorf("dragging a fixed view's header moved it:\n%s", h.r.Dump())
	}
	if err := h.r.Drop(tree, layout.Target{Zone: layout.ZoneCenter}); err == nil {
		t.Error("Drop moved a fixed view")
	}
	if w := h.r.Find(tree); w == nil || w.Placement != layout.Docked {
		t.Errorf("after Drop:\n%s", h.r.Dump())
	}
}

// A view whose title runs long, a request named after its whole prompt, gets a tab of bounded width, its title cut
// with "…" and whole in its tooltip.
func TestLongTitleIsCut(t *testing.T) {
	h := newHarness(t)
	long := strings.Repeat("we need a nicer readme image ", 4)
	h.panes.Title = func(v layout.ViewRef) string {
		if v == reqs {
			return long
		}
		return ""
	}
	if err := h.r.Open(reqs, layout.Tab, layout.Opts{}); err != nil {
		t.Fatal(err)
	}
	h.r.Focus = &reqs
	h.frame()
	h.frame()
	var at render.Point
	for _, op := range h.list.Ops {
		if op.Kind == render.OpGlyphs && h.isTab(op) && strings.HasPrefix(op.Run.Text, "we need") {
			if !strings.HasSuffix(op.Run.Text, "…") {
				t.Errorf("the long title isn't cut: %q", op.Run.Text)
			}
			if w := op.Run.Advance; w > tabMaxW {
				t.Errorf("the title is %.0fpx wide, want at most %d", w, tabMaxW)
			}
			at = render.Point{X: op.At.X + 10, Y: op.At.Y - 4}
		}
	}
	if at == (render.Point{}) {
		t.Fatal("no tab for the long title")
	}
	h.ptr(render.PointerMove, at)
	h.clock.Advance(time.Second)
	h.frame()
	h.frame()
	if !slices.ContainsFunc(h.list.Ops, func(op render.Op) bool {
		return op.Kind == render.OpGlyphs && !h.isTab(op) && strings.Contains(op.Run.Text, "readme image we need")
	}) {
		t.Error("hovering the cut tab doesn't show its whole title")
	}
}

// A tab dragged along its own tab strip moves to the slot under the pointer: in main and in a dock.
func TestDragReordersTabs(t *testing.T) {
	for _, tc := range []struct {
		name    string
		v, onto layout.ViewRef
		leaf    func(r *layout.Root) *layout.Node
		want    string
	}{
		{"main", test, code, func(r *layout.Root) *layout.Node { return r.Main }, "editor#round_test.go editor#round.go"},
		{"dock", term, probs, func(r *layout.Root) *layout.Node { return r.Docks[layout.Bottom].Leaf }, "terminal#1 problems"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			from := h.tabAt(tc.v)
			to := h.tabAt(tc.onto)
			to.X -= 6 // the front half of the tab
			h.held = true
			h.ptr(render.PointerMove, from)
			h.ptr(render.PointerPress, from)
			h.ptr(render.PointerMove, render.Point{X: from.X - 10, Y: from.Y})
			h.ptr(render.PointerMove, to)
			h.ptr(render.PointerMove, to)
			if got := h.dropLabel(); got != "Move tab" {
				t.Errorf("label %q", got)
			}
			bg := h.u.Theme().C(theme.BgBase)
			snapshot.GoldenPNG(t, "testdata/drag-reorder-"+tc.name+".png", raster.Render(h.list, screen, 1, bg), 0.02, 0.001)
			h.held = false
			h.ptr(render.PointerRelease, to)
			h.frame()
			l := tc.leaf(h.r)
			var got []string
			for _, v := range l.Tabs {
				got = append(got, v.String())
			}
			if strings.Join(got, " ") != tc.want {
				t.Errorf("tabs %v, want %s", got, tc.want)
			}
			if l.Tabs[l.Active] != tc.v {
				t.Errorf("%s isn't in front:\n%s", tc.v, h.r.Dump())
			}
		})
	}
}

// A tab dragged onto another group's tab strip, between two tabs, joins it there.
func TestDragIntoTabsBetween(t *testing.T) {
	h := newHarness(t)
	from := h.tabAt(term)
	to := h.tabAt(test)
	to.X -= 6
	h.held = true
	h.ptr(render.PointerMove, from)
	h.ptr(render.PointerPress, from)
	h.ptr(render.PointerMove, render.Point{X: from.X + 10, Y: from.Y - 10})
	h.ptr(render.PointerMove, to)
	h.ptr(render.PointerMove, to)
	h.held = false
	h.ptr(render.PointerRelease, to)
	h.frame()
	var got []string
	for _, v := range h.r.Main.Tabs {
		got = append(got, v.String())
	}
	if want := "editor#round.go terminal#1 editor#round_test.go"; strings.Join(got, " ") != want {
		t.Errorf("tabs %v, want %s", got, want)
	}
}

// The focused tab's accent runs along its foot, where it meets its view: along its head it sat against the session
// tabs above, and read as theirs.
func TestFocusedTabsAccentIsAlongItsFoot(t *testing.T) {
	h := newHarness(t)
	h.frame()
	var title *render.Op
	for i, op := range h.list.Ops {
		if op.Kind == render.OpGlyphs && op.Run.Text == code.String() && h.isTab(op) {
			title = &h.list.Ops[i]
			break
		}
	}
	if title == nil {
		t.Fatal("no tab for the code view")
	}
	found := false
	for _, op := range h.list.Ops {
		r := op.Rect
		if op.Kind != render.OpRect || r.Dy() != 2 || r.Min.X > title.At.X || r.Max.X < title.At.X+title.Run.Advance {
			continue
		}
		found = true
		if r.Min.Y < title.At.Y {
			t.Errorf("the focused tab's accent is at %v, above its title (baseline %v): want it along the tab's foot", r.Min.Y, title.At.Y)
		}
	}
	if !found {
		t.Error("the focused tab has no accent")
	}
}

// A floating pane is a window, as Ori's is: dragged by its title bar it moves, dragged by its corner it grows, and the
// layout keeps where it was left.
func TestAFloatingPaneMovesAndResizes(t *testing.T) {
	h := newHarness(t)
	if err := h.r.Move(probs, layout.Floating, layout.Opts{Rect: render.XYWH(400, 150, 500, 300)}); err != nil {
		t.Fatal(err)
	}
	h.frame()
	h.frame()
	if h.access("Floating pane") == nil {
		t.Fatal("no floating pane")
	}
	drag := func(from, to render.Point) {
		h.ptr(render.PointerMove, from)
		h.held = true
		h.ptr(render.PointerPress, from)
		h.ptr(render.PointerMove, render.Point{X: (from.X + to.X) / 2, Y: (from.Y + to.Y) / 2})
		h.ptr(render.PointerMove, to)
		h.held = false
		h.ptr(render.PointerRelease, to)
	}
	drag(render.Point{X: 650, Y: 166}, render.Point{X: 750, Y: 216})
	if got := h.r.Floats[0].Rect; got != render.XYWH(500, 200, 500, 300) {
		t.Fatalf("dragged by its title bar, the pane is at %v", got)
	}
	drag(render.Point{X: 993, Y: 493}, render.Point{X: 1093, Y: 543})
	if got := h.r.Floats[0].Rect; got != render.XYWH(500, 200, 600, 350) {
		t.Errorf("dragged by its corner, the pane is %v", got)
	}
}

// Where the theme's brackets effect is on, the focused pane among several carries a bracket in each corner; the
// default theme draws none.
func TestFocusedPaneBrackets(t *testing.T) {
	h := newHarness(t)
	corners := func() (n int) {
		for _, op := range h.list.Ops {
			if op.Kind == render.OpPath && op.Style.Width == 1.5 && len(op.Path.Segs) == 3 {
				n++
			}
		}
		return n
	}
	if n := corners(); n != 0 {
		t.Errorf("oriel draws %d brackets, want none", n)
	}
	neon, err := theme.ResolveNamed(theme.Builtins(), "neon", theme.Dark)
	if err != nil {
		t.Fatal(err)
	}
	h.u.SetTheme(neon)
	h.frame()
	if n := corners(); n != 4 {
		t.Errorf("neon draws %d brackets, want the focused pane's 4", n)
	}
}
