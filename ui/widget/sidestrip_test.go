package widget

import (
	"image"
	"testing"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

// A side strip reads its panels' titles down the strip, turned a quarter clockwise: each a picture taller than it's
// wide, inked, under the mark that says which way it opens. A title too long for the strip is cut to fit, and a click
// anywhere on the strip opens it.
func TestSideStripTurnsItsTitles(t *testing.T) {
	clicked := false
	height := float32(400)
	title := "Requests"
	h := newHarness(t, theme.Dark, render.Point{X: 200, Y: 400}, func(c *ui.Ctx) {
		c.Row("row", ui.Style{W: ui.Flex(1), H: ui.Px(height)}, func(c *ui.Ctx) {
			if SideStrip(c, "strip", SideStripOpts{Items: []SideStripItem{{Title: title, Count: 2}}, Right: true, Label: "Show Requests", Help: "test/strip"}) {
				clicked = true
			}
		})
	})
	h.frame()
	if !h.drew("‹") {
		t.Errorf("no ‹ mark: %q", h.texts())
	}
	if h.drew("Requests") {
		t.Error("the title is drawn level")
	}
	imgs := h.images()
	if len(imgs) != 1 {
		t.Fatalf("%d pictures, want the turned title", len(imgs))
	}
	img := imgs[0].Image
	tall := img.Bounds().Dy()
	if tall <= img.Bounds().Dx()*3 {
		t.Errorf("the title's picture is %v: not turned to read down", img.Bounds())
	}
	if !inked(img) {
		t.Error("the turned title has no ink")
	}

	strip := h.find("Show Requests")
	if strip == nil {
		t.Fatal("no strip named Show Requests")
	}
	h.click(mid(strip.Bounds))
	if !clicked {
		t.Error("a click on the strip didn't report")
	}

	title, height = "Requests about the rounding of negative values", 160
	h.frame()
	h.frame()
	cut := h.images()[0].Image.Bounds().Dy()
	if cut >= 160 || cut <= tall {
		t.Errorf("a long title in a 160px strip is %dpx, want cut to fit and longer than %dpx", cut, tall)
	}
}

// inked says img has a pixel drawn.
func inked(img *image.RGBA) bool {
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] > 0 {
			return true
		}
	}
	return false
}
