package widget

import (
	"testing"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

// An outline's headings fold and open their sections by click and from the keyboard; open sections that grow share
// the height left, and a folded one shows only its heading.
func TestOutline(t *testing.T) {
	open := []bool{true, true, false}
	var bodies [3]ui.ID
	var outline ui.ID
	h := newHarness(t, theme.Dark, small, func(c *ui.Ctx) {
		var sections []OutlineSection
		for i, title := range []string{"Requests", "Repos", "Notes"} {
			sections = append(sections, OutlineSection{Key: title, Title: title, Count: 3 - i, Open: open[i], Grow: i < 2, Body: func(c *ui.Ctx) {
				bodies[i] = c.Box("body", ui.Style{W: ui.Flex(1), H: ui.Flex(1)}, func(c *ui.Ctx) { c.Text("t", title+" body", ui.TextStyle{}) })
			}})
		}
		outline = c.Next("outline")
		if r := Outline(c, "outline", sections, OutlineOpts{Label: "Navigator", Help: "test/outline"}); r.Toggled >= 0 {
			open[r.Toggled] = !open[r.Toggled]
		}
	})
	h.frame()
	for _, s := range []string{"REQUESTS", "REPOS", "NOTES", "Requests body", "Repos body", "3", "2"} {
		if !h.drew(s) {
			t.Errorf("didn't draw %q: %q", s, h.texts())
		}
	}
	if h.drew("Notes body") {
		t.Error("a folded section drew its body")
	}
	if a, b := h.rect(bodies[0]), h.rect(bodies[1]); a.Dy() < 100 || a.Dy() != b.Dy() {
		t.Errorf("the open sections don't share the height: %v and %v", a, b)
	}

	var headings []*render.AccessNode
	var walk func(n *render.AccessNode)
	walk = func(n *render.AccessNode) {
		if n.Role == render.RoleTreeItem {
			headings = append(headings, n)
		}
		for _, k := range n.Children {
			walk(k)
		}
	}
	walk(h.u.AccessTree())
	if len(headings) != 3 || headings[0].Expanded == nil || !*headings[0].Expanded || *headings[2].Expanded {
		t.Fatalf("the headings read as %+v", headings)
	}
	h.click(mid(headings[0].Bounds))
	h.frame()
	if open[0] || h.drew("Requests body") {
		t.Error("a click on Requests didn't fold it")
	}
	if h.u.Focused() != outline {
		t.Fatal("a click on a heading didn't focus the outline")
	}
	h.keys("j", "j", "CR")
	h.frame()
	if !open[2] || !h.drew("Notes body") {
		t.Error("j j Enter didn't open Notes")
	}
	h.keys("h")
	if open[2] {
		t.Error("h didn't fold Notes")
	}
	h.keys("k", "k", "l")
	if !open[0] {
		t.Error("k k l didn't open Requests")
	}
}
