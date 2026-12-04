package widget

import (
	"slices"
	"testing"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

// A bar button shows its icon and a count of what's new beside it, none at 0; it's lit and selected while what it
// opens shows, named by its label, and reports a click.
func TestBarButton(t *testing.T) {
	n, on, clicks := 3, false, 0
	var id ui.ID
	h := newHarness(t, theme.Dark, render.Point{X: 200, Y: 60}, func(c *ui.Ctx) {
		id = c.Next("chat")
		if BarButton(c, "chat", BarButtonOpts{Label: "Chat", Badge: n, On: on, Icon: func(c *ui.Ctx, fg render.Color) {
			c.Box("icon", ui.Style{W: ui.Px(16), H: ui.Px(16), Fill: fg}, nil)
		}}) {
			clicks++
		}
	})
	h.frame()
	if !slices.Contains(h.texts(), "3") {
		t.Errorf("no count: %v", h.texts())
	}
	a := h.access(id)
	if a == nil || a.Name != "Chat" || a.Role != "button" || a.Selected {
		t.Fatalf("in the accessibility tree: %+v", a)
	}
	h.click(mid(h.rect(id)))
	if clicks != 1 {
		t.Errorf("%d clicks reported, want 1", clicks)
	}
	n, on = 0, true
	h.frame()
	if slices.Contains(h.texts(), "3") || slices.Contains(h.texts(), "0") {
		t.Errorf("a count at 0: %v", h.texts())
	}
	if a := h.access(id); a == nil || !a.Selected {
		t.Errorf("on, not selected: %+v", a)
	}
}
