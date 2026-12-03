package widget

import (
	"strings"
	"testing"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

// A callout says what holds the view up, cut to its width, and its button reports a press.
func TestCallout(t *testing.T) {
	pressed := 0
	h := newHarness(t, theme.Dark, render.Point{X: 360, Y: 80}, func(c *ui.Ctx) {
		c.Column("v", ui.Style{W: ui.Flex(1)}, func(c *ui.Ctx) {
			if Callout(c, "w", CalloutOpts{Tone: c.Theme().C(theme.StatusNeedsYou), Kicker: "Waiting on you",
				Text: "Claude asks: which rounding do you want for halves of a cent on invoice lines?", More: "+1 more",
				Action: "Answer", Help: "test/callout"}) {
				pressed++
			}
		})
	})
	h.frame()
	if n := h.find("Waiting on you"); n == nil {
		t.Fatal("no group named for the callout")
	}
	if !h.drew("Answer") || !h.drew("+1 more") {
		t.Errorf("drew %q", h.texts())
	}
	if out := strings.Join(h.texts(), "|"); !strings.Contains(out, "…") {
		t.Errorf("a text too long for the row isn't cut: %s", out)
	}
	b := h.find("Answer")
	if b == nil {
		t.Fatal("no Answer button")
	}
	h.click(mid(b.Bounds))
	if pressed != 1 {
		t.Errorf("pressed %d times for one click", pressed)
	}
}
