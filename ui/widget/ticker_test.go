package widget

import (
	"testing"
	"time"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

// A ticker says who's working on what, the call running and for how long, and its figures, on one line; its timer
// keeps time, and a click on it is answered.
func TestTicker(t *testing.T) {
	var clicked bool
	var line ui.ID
	start := time.Unix(1000, 0)
	h := newHarness(t, theme.Dark, render.Point{X: 900, Y: 100}, func(c *ui.Ctx) {
		line = c.Next("ticker")
		if Ticker(c, "ticker", TickerOpts{Label: "Claude", Doing: "Add a fuzz test", Tool: "Bash", Call: "go test -fuzz=FuzzBucket", Since: start,
			Figures: []string{"ctx 31%", "$1.84"}, Busy: true, Action: "Activity", Key: "⌘⇧A", Help: "test/ticker"}) {
			clicked = true
		}
	})
	h.clock.Set(start.Add(41 * time.Second))
	h.frame()
	for _, s := range []string{"Claude", "on", "Add a fuzz test", "Bash", "go test -fuzz=FuzzBucket", "41s", "ctx 31%", "$1.84", "Activity", "▴"} {
		if !h.drew(s) {
			t.Errorf("didn't draw %q: %q", s, h.texts())
		}
	}
	if r := h.rect(line); r.Dy() != TickerH {
		t.Errorf("the ticker is %v high, want %v", r.Dy(), TickerH)
	}
	h.clock.Set(start.Add(65 * time.Second))
	h.frame()
	if !h.drew("1m 05s") {
		t.Errorf("the timer didn't keep time: %q", h.texts())
	}
	h.click(mid(h.rect(line)))
	if !clicked {
		t.Error("a click on the ticker wasn't answered")
	}
}
