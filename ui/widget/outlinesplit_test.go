package widget

import (
	"testing"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

// The rule between two open sections that grow is dragged up and down to share the height between them, with the
// row resize cursor over it. The shares go to the owner's OutlineShares, keyed by section, and a double click puts
// back even shares.
func TestOutlineSectionsResize(t *testing.T) {
	shares := OutlineShares{}
	var bodies [2]ui.ID
	h := newHarness(t, theme.Dark, small, func(c *ui.Ctx) {
		var sections []OutlineSection
		for i, title := range []string{"Requests", "Repos"} {
			sections = append(sections, OutlineSection{Key: title, Title: title, Open: true, Grow: true, Body: func(c *ui.Ctx) {
				bodies[i] = c.Box("body", ui.Style{W: ui.Flex(1), H: ui.Flex(1)}, nil)
			}})
		}
		Outline(c, "outline", sections, OutlineOpts{Label: "Navigator", Shares: shares})
	})
	h.frame()
	a, b := h.rect(bodies[0]), h.rect(bodies[1])
	// The rule starts at the first body's foot.
	line := render.Point{X: 300, Y: a.Max.Y}
	h.pointer(render.PointerMove, 0, line.X, line.Y+2)
	h.frame()
	if c := h.u.Cursor(); c != render.CursorResizeRow {
		t.Errorf("over the rule between the sections: cursor %v, want %v", c, render.CursorResizeRow)
	}
	h.drag(render.Point{X: line.X, Y: line.Y + 2}, render.Point{X: line.X, Y: line.Y + 62})
	a2, b2 := h.rect(bodies[0]), h.rect(bodies[1])
	if d := a2.Dy() - a.Dy(); d < 59 || d > 61 {
		t.Errorf("dragged 60px down: Requests grew %v", d)
	}
	if d := b.Dy() - b2.Dy(); d < 59 || d > 61 {
		t.Errorf("dragged 60px down: Repos shrank %v", d)
	}
	if shares["Requests"] <= shares["Repos"] {
		t.Errorf("shares %v: Requests should hold more", shares)
	}
	h.frame()
	h.click(line.X, a2.Max.Y+2)
	h.click(line.X, a2.Max.Y+2)
	h.frame()
	if a3, b3 := h.rect(bodies[0]), h.rect(bodies[1]); a3.Dy() != b3.Dy() {
		t.Errorf("double-clicked: %v and %v, want even shares", a3.Dy(), b3.Dy())
	}
}
