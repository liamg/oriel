package widget

import (
	"testing"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

// A pill says its status in its own case, its mark before it, and stays whole in a row too narrow for it: its text
// is never cut.
func TestPill(t *testing.T) {
	h := newHarness(t, theme.Dark, render.Point{X: 140, Y: 60}, func(c *ui.Ctx) {
		c.Row("row", ui.Style{W: ui.Flex(1), Gap: 6}, func(c *ui.Ctx) {
			Pill(c, "read", "7 of 7 files read", PillOpts{Mark: "✓", Tone: c.Theme().C(theme.OK), Help: "test/pill"})
			c.Row("rest", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) { c.Text("t", "and what follows it", ui.TextStyle{}) })
		})
	})
	h.frame()
	for _, s := range []string{"✓", "7 of 7 files read"} {
		if !h.drew(s) {
			t.Errorf("didn't draw %q: %q", s, h.texts())
		}
	}
}
