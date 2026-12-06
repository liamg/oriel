package widget

import (
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui"
)

// ShareState is the share of a row the box before the line gets, held by its caller: 0 until it's first dragged, so
// the two boxes share evenly.
type ShareState struct {
	share  float32
	start  float32 // the share when the drag began
	holder ui.ID   // the grab held, of those that share the state; 0 for none
}

// ShareGrabOpts are a ShareGrab's limits and the row it shares.
type ShareGrabOpts struct {
	Min, Max float32 // the least and most the box before the line gets, as a share of the row
	Width    float32 // the row's width: how far a share moves for a pixel dragged
	Label    string  // its name to assistive technology: "Resize the sides"
	Help     string
}

// Share is the box before the line's share of the row, held between Min and Max.
func (st *ShareState) Share(o ShareGrabOpts) float32 {
	s := st.share
	if s == 0 {
		s = .5
	}
	if o.Max > 0 {
		s = min(s, o.Max)
	}
	return max(s, o.Min)
}

// Dragging says a grab is held.
func (st *ShareState) Dragging() bool { return st.holder != 0 }

// ShareGrab floats over its parent at st's share of its width, where the line between two boxes sized Flex(st.Share)
// and Flex(1-st.Share) falls in the rows under it. It's dragged sideways to share those rows, and lit while it's
// under the pointer; a double click puts back even shares. Grabs that hold one ShareState move together. It sits on
// a header, so the rows' own clicks keep the whole row. It reports whether the share changed.
func ShareGrab(c *ui.Ctx, key any, st *ShareState, o ShareGrabOpts) bool {
	th := c.Theme()
	was := st.Share(o)
	id := c.Next(key)
	in := c.Interaction(id)
	switch {
	case in.DoubleClicked:
		st.share, st.holder = 0, 0
	case in.Held && o.Width > 0:
		if from, ok := in.PressedAt(); ok {
			if st.holder != id {
				st.start, st.holder = was, id
			}
			st.share = st.start + (in.Pointer().X-from.X)/o.Width
			st.share = st.Share(o)
		}
	case st.holder == id:
		st.holder = 0
	}
	line := render.Color{}
	if in.Hovered || in.Held {
		line = th.C(tSplitterHot)
	}
	c.Box(key, ui.Style{W: ui.Px(splitterGrab), H: ui.Flex(1), Interactive: true, NoHover: true, Cursor: render.CursorResizeCol,
		Role: ui.RoleSlider, Label: o.Label, Help: o.Help, Z: ui.LayerContent + 1, Main: ui.Center,
		Float: &ui.Float{At: render.Point{X: st.Share(o)}, Self: render.Point{X: .5}, Fill: true}}, func(c *ui.Ctx) {
		c.Box("line", ui.Style{W: ui.Px(2), H: ui.Flex(1), Fill: line}, nil)
	})
	return st.Share(o) != was
}
