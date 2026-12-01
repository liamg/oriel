package widget

import (
	"testing"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

// A pinned bar says one line folded; a click unfolds its body in place and another folds it, as its owner's key does.
func TestPinned(t *testing.T) {
	open := false
	var bar ui.ID
	h := newHarness(t, theme.Dark, render.Point{X: 700, Y: 300}, func(c *ui.Ctx) {
		bar = c.Next("brief")
		Pinned(c, "brief", &open, PinnedOpts{Kicker: "PR #790", Line: "Rate-limit search with a token bucket", Note: "mk", Key: "gb", Help: "test/pinned"},
			func(c *ui.Ctx) { c.Text("t", "Adds a token bucket per API key.", ui.TextStyle{}) })
	})
	h.frame()
	for _, s := range []string{"PR #790", "Rate-limit search with a token bucket", "mk", "gb", "▸"} {
		if !h.drew(s) {
			t.Errorf("didn't draw %q: %q", s, h.texts())
		}
	}
	if h.drew("Adds a token bucket per API key.") {
		t.Error("folded, it draws its body")
	}
	r := h.rect(bar)
	h.click(r.Min.X+20, r.Min.Y+16)
	h.frame()
	if !open || !h.drew("Adds a token bucket per API key.") || !h.drew("▾") {
		t.Errorf("a click didn't unfold it: %q", h.texts())
	}
	h.click(r.Min.X+20, r.Min.Y+16)
	h.frame()
	if open || h.drew("Adds a token bucket per API key.") {
		t.Error("a second click didn't fold it")
	}
}
