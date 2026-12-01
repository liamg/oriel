package gitui

import (
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// rightPaneName is the session's name for the diff's right column (core.Pane).
const rightPaneName = "diff.right"

const (
	rightDefault = 360 // the right column's width until it's resized
	rightMin     = 240
	centreLeast  = 400 // the room the hunks keep when the right column is widened
)

// rightPane is the right column's fold and width: the session's, else this diff's own for a tree in no session.
func (x *Diff) rightPane(st *diffState) core.Pane {
	if se, _, ok := kit.SessionAt(x.h.State(), st.root); ok {
		return se.Pane(rightPaneName)
	}
	return st.right
}

// setRight keeps p as the right column's state, in the session when the tree is in one so it lasts.
func (x *Diff) setRight(st *diffState, p core.Pane) error {
	st.right = p
	if se, _, ok := kit.SessionAt(x.h.State(), st.root); ok {
		return x.h.Apply(core.PaneSet{ID: se.ID, Name: rightPaneName, Pane: p})
	}
	return nil
}

// rightToggle is diff.right.toggle: st's right column folded as {folded} says, else the other way.
func (x *Diff) rightToggle(st *diffState, a registry.Args) error {
	p := x.rightPane(st)
	p.Folded = !p.Folded
	if v, ok := a["folded"].(bool); ok {
		p.Folded = v
	}
	return x.setRight(st, p)
}

// rightFoldButton is the chevron in the diff's header that folds the right column away.
func (x *Diff) rightFoldButton(c *ui.Ctx, st *diffState, shown bool) {
	if !shown || x.rightPane(st).Folded {
		return
	}
	c.Row("right-fold", ui.Style{Pad: ui.PadXY(8, 4)}, func(c *ui.Ctx) {
		if widget.IconButton(c, "fold", "»", widget.IconButtonOpts{Label: "Hide the right column", Help: "files/diff"}) {
			p := x.rightPane(st)
			p.Folded = true
			_ = x.setRight(st, p)
		}
	})
}

// rightColumn is the views registered under kit.DiffRight, at width as resized; folded, a strip whose chevron brings
// them back. sideW is the room the left column takes.
func (x *Diff) rightColumn(c *ui.Ctx, st *diffState, width, sideW float32) {
	th := c.Theme()
	p := x.rightPane(st)
	if p.Folded {
		c.Column("right", ui.Style{H: ui.Flex(1), Pad: ui.PadXY(4, 4), Fill: th.C(tDiffFiles)}, func(c *ui.Ctx) {
			if widget.IconButton(c, "unfold", "«", widget.IconButtonOpts{Label: "Show the right column", Help: "files/diff"}) {
				p.Folded = false
				_ = x.setRight(st, p)
			}
		})
		return
	}
	if !st.split.Held() {
		st.split.Size = p.Width
	}
	o := widget.SplitterOpts{Default: rightDefault, Min: rightMin, Max: width - sideW - centreLeast, After: true,
		Label: "Resize the right column", Help: "files/diff"}
	widget.Splitter(c, "right-edge", &st.split, o)
	if !st.split.Held() && st.split.Size != p.Width {
		p.Width = st.split.Size
		_ = x.setRight(st, p)
	}
	w := st.split.Width(o)
	c.Column("right", ui.Style{W: ui.Px(w), H: ui.Flex(1), Fill: th.C(tDiffFiles)}, func(c *ui.Ctx) {
		x.slots(c, kit.DiffRight, st.root, w)
	})
}
