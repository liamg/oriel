package widget

import (
	"testing"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

// A StepTrack lists its steps in order, the current one selected; a click on a step reports it, and one that's off
// reports nothing.
func TestStepTrack(t *testing.T) {
	steps := []Step{{Label: "Build", State: StepDone}, {Label: "Ship", State: StepCurrent, Count: "2/3"}, {Label: "Merged", Off: true}}
	clicked := -1
	h := newHarness(t, theme.Dark, small, func(c *ui.Ctx) {
		if i := StepTrack(c, "steps", steps, StepTrackOpts{Label: "Lifecycle", Help: "test/steps"}); i >= 0 {
			clicked = i
		}
	})
	h.frame()
	for _, s := range []string{"Build", "Ship", "2/3", "Merged", "✓"} {
		if !h.drew(s) {
			t.Errorf("didn't draw %q: %q", s, h.texts())
		}
	}
	var items []*render.AccessNode
	var walk func(n *render.AccessNode)
	walk = func(n *render.AccessNode) {
		if n.Role == render.RoleListItem {
			items = append(items, n)
		}
		for _, k := range n.Children {
			walk(k)
		}
	}
	walk(h.u.AccessTree())
	if len(items) != 3 || items[0].Name != "Build" || !items[1].Selected || items[0].Selected {
		t.Fatalf("the steps read as %+v", items)
	}
	h.click(mid(items[0].Bounds))
	if clicked != 0 {
		t.Errorf("a click on Build reported %d", clicked)
	}
	clicked = -1
	h.click(mid(items[2].Bounds))
	if clicked != -1 {
		t.Errorf("a click on a step that's off reported %d", clicked)
	}
}
