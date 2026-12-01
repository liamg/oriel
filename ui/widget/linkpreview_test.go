package widget

import (
	"testing"
	"time"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

type fakePreviews map[string]LinkPreview

func (f fakePreviews) LinkPreview(url string) (LinkPreview, bool) {
	p, ok := f[url]
	return p, ok
}

// Resting the pointer on a link in text opens a card of where it leads, once it has rested a moment: what the app's
// previews say of it, being looked up, or its address alone; it goes when the pointer does.
func TestLinkPreviewCard(t *testing.T) {
	previews := fakePreviews{
		"https://example.com/post": {Kicker: "example.com", Title: "Rate limits, explained", Text: "How a token bucket keeps one key from starving the rest."},
		"https://example.com/slow": {Pending: true},
	}
	h := newHarness(t, theme.Dark, render.Point{X: 800, Y: 400}, func(c *ui.Ctx) {
		c.Column("col", ui.Style{Pad: ui.Pad(20)}, func(c *ui.Ctx) {
			Rich(c, "text", []Span{{Text: "See "}, {Text: "the post", Link: "https://example.com/post"}, {Text: ", "},
				{Text: "the slow one", Link: "https://example.com/slow"}, {Text: " and "}, {Text: "another", Link: "https://example.com/else"}}, 600,
				UIFont(13, render.Color{R: 200, G: 200, B: 200, A: 255}), RichOpts{})
		})
	})
	ui.Provide[LinkPreviews](h.u, previews)
	h.frame()
	rest := func(name string) {
		x, y := mid(h.find(name).Bounds)
		h.pointer(render.PointerMove, 0, x, y)
		h.frame()
	}
	rest("the post")
	if h.drew("Rate limits, explained") {
		t.Fatal("the card opened at once")
	}
	h.clock.Advance(LinkRest)
	h.frame()
	for _, s := range []string{"EXAMPLE.COM", "Rate limits, explained", "How a token bucket keeps one key from starving the", "rest.", "https://example.com/post"} {
		if !h.drew(s) {
			t.Errorf("the card lacks %q: %q", s, h.texts())
		}
	}
	h.pointer(render.PointerMove, 0, 790, 390)
	h.frame()
	h.frame()
	if h.drew("Rate limits, explained") {
		t.Error("the card stayed once the pointer left")
	}

	rest("the slow one")
	h.clock.Advance(LinkRest)
	h.frame()
	if !h.drew("Looking it up…") || !h.drew("https://example.com/slow") {
		t.Errorf("a link being looked up: %q", h.texts())
	}
	rest("another")
	h.clock.Advance(LinkRest + time.Millisecond)
	h.frame()
	if !h.drew("https://example.com/else") || h.drew("Looking it up…") {
		t.Errorf("a link nothing knows: %q", h.texts())
	}
}
