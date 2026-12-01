package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/liamg/oriel/render"
)

func paintOps(u *UI, size render.Point, build func(c *Ctx)) []render.Op {
	var l render.List
	u.Frame(l.Record(1), size, build)
	return l.Ops
}

func describe(ops []render.Op) string {
	var out []string
	for _, op := range ops {
		switch op.Kind {
		case render.OpRect:
			d := "rect " + fmtRect(op.Rect)
			if op.Style.Fill.A > 0 {
				d += fmt.Sprintf(" fill #%02x%02x%02x", op.Style.Fill.R, op.Style.Fill.G, op.Style.Fill.B)
			}
			if op.Style.Width > 0 {
				d += fmt.Sprintf(" stroke %s #%02x%02x%02x", num(op.Style.Width), op.Style.Stroke.R, op.Style.Stroke.G, op.Style.Stroke.B)
			}
			out = append(out, d)
		case render.OpGlyphs:
			out = append(out, "text "+op.Run.Text+" @"+num(op.At.X)+","+num(op.At.Y))
		case render.OpPushClip:
			out = append(out, "clip "+fmtRect(op.Rect))
		case render.OpPushOpacity:
			out = append(out, "opacity "+num(op.Amount))
		case render.OpPop:
			out = append(out, "pop")
		}
	}
	return strings.Join(out, "\n")
}

func TestPaintOrderAndClipping(t *testing.T) {
	fill := Style{Fill: render.Color{R: 1, A: 255}}
	ops := paintOps(newUI(), render.Point{X: 200, Y: 100}, func(c *Ctx) {
		tip := fill
		tip.W, tip.H, tip.Z = Px(30), Px(10), 5
		tip.Float = &Float{Point: &render.Point{X: 150, Y: 0}}
		c.Box("tip", tip, nil)
		pane := fill
		pane.W, pane.H, pane.Clip = Px(100), Px(14), true
		c.Column("pane", pane, func(c *Ctx) {
			c.Text("in", "inside", TextStyle{})
			c.Text("out", "clipped away", TextStyle{})
		})
		low := fill
		low.W, low.H, low.Z = Px(10), Px(10), 1
		low.Float = &Float{Point: &render.Point{X: 0, Y: 90}}
		c.Box("low", low, nil)
	})
	want := strings.Join([]string{
		"rect 0,0 100x14 fill #010000", // the pane, one line tall; floats come after the flow
		"clip 0,0 100x14",
		"text inside @0,11",             // baseline: top plus ascent
		"pop",                           // "clipped away" starts at the clip's bottom edge, so it isn't painted
		"rect 0,90 10x10 fill #010000",  // z=1
		"rect 150,0 30x10 fill #010000", // z=5
	}, "\n")
	if got := describe(ops); got != want {
		t.Errorf("painted:\n%s\nwant:\n%s", got, want)
	}
}

func TestHit(t *testing.T) {
	u := newUI()
	var outer, inner, float, inlaid ID
	build := func(c *Ctx) {
		outer = c.Box("outer", Style{W: Px(100), H: Px(100), Clip: true}, func(c *Ctx) {
			inner = c.Box("inner", Style{W: Px(300), H: Px(50)}, nil)
			float = c.Box("float", Style{W: Px(20), H: Px(20), Z: LayerPopup, Float: &Float{Point: &render.Point{X: 90, Y: 10}}}, nil)
			inlaid = c.Box("inlaid", Style{W: Px(20), H: Px(20), Z: LayerContent, Float: &Float{Point: &render.Point{X: 90, Y: 60}}}, nil)
		})
	}
	paintOps(u, render.Point{X: 400, Y: 400}, build)
	for _, tt := range []struct {
		p    render.Point
		want []ID
	}{
		{render.Point{X: 10, Y: 10}, []ID{inner, outer}},
		{render.Point{X: 95, Y: 15}, []ID{float, inner, outer}},
		{render.Point{X: 150, Y: 10}, nil},         // inner reaches here, but outer clips it
		{render.Point{X: 105, Y: 15}, []ID{float}}, // floats over the content aren't clipped by their parent
		{render.Point{X: 95, Y: 65}, []ID{inlaid, outer}},
		{render.Point{X: 105, Y: 65}, nil}, // one inlaid in it is
		{render.Point{X: 10, Y: 70}, []ID{outer}},
	} {
		if got := u.Hit(tt.p); !slices.Equal(got, tt.want) {
			t.Errorf("Hit(%v) = %v, want %v", tt.p, got, tt.want)
		}
	}
	if r, ok := u.Rect(inner); !ok || r != render.XYWH(0, 0, 300, 50) {
		t.Errorf("Rect(inner) = %v, %v", r, ok)
	}
}

func TestStateIsDroppedWhenUnseen(t *testing.T) {
	u := newUI()
	var id ID
	u.Layout(render.Point{X: 100, Y: 100}, func(c *Ctx) { id = c.Box("gone", Style{ScrollY: true}, nil) })
	u.ScrollBy(id, 0, 10)
	u.Layout(render.Point{X: 100, Y: 100}, func(c *Ctx) {})
	if _, ok := u.Rect(id); ok {
		t.Error("an id not built this frame still has state")
	}
}

func list(n int, built *[]int) func(c *Ctx) {
	return func(c *Ctx) {
		c.List("list", Style{W: Flex(1), H: Px(100)}, n, 20, func(c *Ctx, i int) {
			*built = append(*built, i)
			c.Text(nil, "row", TextStyle{})
		})
	}
}

func TestListBuildsOnlyVisibleRows(t *testing.T) {
	u := newUI()
	var built []int
	size := render.Point{X: 200, Y: 300}
	u.Layout(size, list(10_000, &built)) // first frame: no height yet, so up to 64 rows
	id := childID(0, "list")
	built = nil
	u.ScrollBy(id, 0, 1010)
	u.Layout(size, list(10_000, &built))
	if want := []int{50, 51, 52, 53, 54, 55}; !slices.Equal(built, want) {
		t.Errorf("built rows %v, want %v", built, want)
	}
	row, _ := u.Rect(childID(id, 51))
	if row != render.XYWH(0, 10, 200, 20) {
		t.Errorf("row 51 at %v, want 0,10 200x20", row)
	}
	u.ScrollBy(id, 0, 1e9)
	built = nil
	u.Layout(size, list(10_000, &built))
	u.Layout(size, list(10_000, &built))
	if got := u.Scroll(id).Y; got != 10_000*20-100 {
		t.Errorf("scrolled to %v, want the end at %v", got, 10_000*20-100)
	}
	if last := built[len(built)-1]; last != 9_999 {
		t.Errorf("last row built %d", last)
	}
}

// A clipping box's border is drawn over its children, so content that fills it doesn't hide its edge.
func TestBorderOverClippedContent(t *testing.T) {
	edge, fill := render.Color{R: 255, A: 255}, render.Color{B: 255, A: 255}
	ops := paintOps(newUI(), render.Point{X: 100, Y: 100}, func(c *Ctx) {
		c.Box("pane", Style{W: Px(80), H: Px(80), Stroke: edge, Border: 1, Radius: 8, Clip: true}, func(c *Ctx) {
			c.Box("content", Style{W: Flex(1), H: Flex(1), Fill: fill}, nil)
		})
	})
	content, border := -1, -1
	for i, op := range ops {
		if op.Kind != render.OpRect {
			continue
		}
		if op.Style.Fill == fill {
			content = i
		}
		if op.Style.Stroke == edge {
			border = i
		}
	}
	if content < 0 || border < content {
		t.Errorf("the border (op %d) is under the content (op %d)", border, content)
	}
}

// items is a 100-tall Items column of n items, item i (i%3+1)×10 tall, noting which were built.
func items(n, reveal int, built *[]int) func(c *Ctx) {
	return func(c *Ctx) {
		c.Items("items", Style{W: Flex(1), H: Px(100)}, n, ItemsOpts{Estimate: 15, Reveal: reveal}, func(c *Ctx, i int) {
			*built = append(*built, i)
			c.Box("b", Style{W: Flex(1), H: Px(float32(i%3+1) * 10)}, nil)
		})
	}
}

// Items builds only the items in view, each as tall as it was last built, and scrolls one not yet built into view.
func TestItemsBuildsOnlyVisibleItems(t *testing.T) {
	u := newUI()
	var built []int
	size := render.Point{X: 200, Y: 300}
	id := childID(0, "items")
	u.Layout(size, items(10_000, -1, &built))
	u.Layout(size, items(10_000, -1, &built))
	built = nil
	u.Layout(size, items(10_000, -1, &built))
	// 10, 20, 30, 10, 20: the first five fill 90 of the 100, and the sixth runs past it.
	if want := []int{0, 1, 2, 3, 4, 5}; !slices.Equal(built, want) {
		t.Errorf("built %v, want %v", built, want)
	}
	if len(built) > 20 {
		t.Fatalf("built %d of 10,000", len(built))
	}
	built = nil
	u.Layout(size, items(10_000, 9_000, &built))
	u.Layout(size, items(10_000, -1, &built))
	r, ok := u.Rect(childID(id, 9_000))
	box, _ := u.Rect(id)
	if !ok || r.Min.Y < box.Min.Y || r.Max.Y > box.Max.Y {
		t.Errorf("item 9000 at %v (laid %v), the column at %v", r, ok, box)
	}
	if len(built) > 40 {
		t.Errorf("revealing item 9000 built %d items", len(built))
	}
}

// Items scrolled past its end builds the items that the clamped scroll shows, not only the ones past it.
func TestItemsScrolledPastTheEnd(t *testing.T) {
	u := newUI()
	var built []int
	size := render.Point{X: 200, Y: 300}
	id := childID(0, "items")
	for range 2 {
		u.Layout(size, items(20, -1, &built))
	}
	u.ScrollTo(id, render.Point{Y: 10_000})
	built = nil
	u.Layout(size, items(20, -1, &built))
	h := float32(0)
	for _, i := range built {
		h += float32(i%3+1) * 10
	}
	if h < 100 || !slices.Contains(built, 19) {
		t.Errorf("built %v (%v tall) at the end of a 100-tall column", built, h)
	}
}

// Items with End follows its end until it's scrolled away, and builds what's in view where it's left.
func TestItemsEndLetsGoWhenScrolled(t *testing.T) {
	u := newUI()
	size := render.Point{X: 200, Y: 300}
	id := childID(0, "items")
	n := 50
	var built []int
	build := func(c *Ctx) {
		c.Items("items", Style{W: Flex(1), H: Px(100)}, n, ItemsOpts{Estimate: 15, Reveal: -1, End: true}, func(c *Ctx, i int) {
			built = append(built, i)
			c.Box("b", Style{W: Flex(1), H: Px(20)}, nil)
		})
	}
	for range 3 {
		u.Layout(size, build)
	}
	if y := u.Scroll(id).Y; y != 900 {
		t.Fatalf("opened at %v, want its end, 900", y)
	}
	u.ScrollBy(id, 0, -500)
	n = 60
	built = nil
	u.Layout(size, build)
	u.Layout(size, build)
	if y := u.Scroll(id).Y; y != 400 {
		t.Errorf("scrolled up to 400 and grown, at %v", y)
	}
	if !slices.Contains(built, 20) || slices.Contains(built, 59) {
		t.Errorf("built %v at 400", built)
	}
}

// Items with a Rev that holds keeps its items' keys and heights between frames: a frame asks for none of the keys
// again, yet lays out the items in view where they were, and scrolls to one by its height as built.
func TestItemsWithARevDoesNoWorkPerItem(t *testing.T) {
	u := newUI()
	size := render.Point{X: 200, Y: 300}
	id := childID(0, "items")
	const n = 100_000
	keys, rev, reveal := 0, any(1), -1
	var built []int
	build := func(c *Ctx) {
		c.Items("items", Style{W: Flex(1), H: Px(100)}, n, ItemsOpts{Estimate: 15, Reveal: reveal, Rev: rev,
			Key: func(i int) any { keys++; return i }}, func(c *Ctx, i int) {
			built = append(built, i)
			c.Box("b", Style{W: Flex(1), H: Px(float32(i%3+1) * 10)}, nil)
		})
	}
	for range 3 {
		u.Layout(size, build)
	}
	keys, built = 0, nil
	u.Layout(size, build)
	if keys > 50 {
		t.Errorf("a frame with the same Rev asked for %d keys of %d items", keys, n)
	}
	if want := []int{0, 1, 2, 3, 4, 5}; !slices.Equal(built, want) {
		t.Errorf("built %v, want %v", built, want)
	}
	reveal = 9_000
	u.Layout(size, build)
	reveal = -1
	u.Layout(size, build)
	r, ok := u.Rect(childID(id, 9_000))
	box, _ := u.Rect(id)
	if !ok || r.Min.Y < box.Min.Y || r.Max.Y > box.Max.Y {
		t.Errorf("item 9000 at %v (laid %v), the column at %v", r, ok, box)
	}
	rev, keys = 2, 0
	u.Layout(size, build)
	if keys < n {
		t.Errorf("a new Rev asked for %d keys; want every item's again", keys)
	}
}
