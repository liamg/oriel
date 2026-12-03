package widget

import (
	"testing"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

// An ActionBar: its facts fold behind "…" when it's narrow and come back when it widens, its primary action stays in
// view at any width and says why it's off, a click on a linked fact or an action says which, and a double click on
// the title asks to rename.
func TestActionBarFoldsFactsAndKeepsItsPrimaryAction(t *testing.T) {
	var res ActionBarResult
	off := "3 threads open"
	h := newHarness(t, theme.Dark, render.Point{X: 1200, Y: 60}, func(c *ui.Ctx) {
		res = ActionBar(c, "bar", ActionBarOpts{Badge: "plan", BadgeTone: c.Theme().C(theme.Accent), Title: "Round invoice lines half-to-even",
			Facts: []BarFact{
				{Key: "branch", Text: "rethink/rounding ↑3"},
				{Key: "ticket", Text: "ENG-2231 · in progress", Link: true},
				{Key: "agent", Text: "claude · working", Chip: true, Tone: c.Theme().C(theme.StatusWorking)},
			},
			Actions: []BarAction{{Label: "Preview diff"}, {Label: "Start work", Key: "⌘⏎", Primary: true, Off: off, Note: "3 open"}},
			Menu:    []MenuItem{{Label: "Rename…", Help: "test/bar"}},
			Help:    "test/bar", Label: "Session"})
	})
	for range 3 {
		h.frame()
	}
	for _, s := range []string{"PLAN", "Round invoice lines half-to-even", "rethink/rounding ↑3", "ENG-2231 · in progress", "CLAUDE · WORKING", "3 open"} {
		if !h.drew(s) {
			t.Fatalf("a wide bar didn't draw %q: %q", s, h.texts())
		}
	}
	start := h.find("Start work ⌘⏎")
	if start == nil || !start.Disabled {
		t.Fatalf("Start work isn't drawn disabled while it's off: %+v", start)
	}

	h.click(mid(h.find("ENG-2231 · in progress").Bounds))
	if res.Fact != 1 {
		t.Errorf("a click on the linked ticket gave fact %d, want 1", res.Fact)
	}
	h.click(mid(h.find("Preview diff").Bounds))
	if res.Action != 0 {
		t.Errorf("a click on Preview diff gave action %d, want 0", res.Action)
	}
	title := h.find("Round invoice lines half-to-even")
	x, y := mid(title.Bounds)
	h.click(x, y)
	h.pointer(render.PointerPress, render.ButtonPrimary, x, y)
	h.frame()
	h.pointer(render.PointerRelease, render.ButtonPrimary, x, y)
	h.frame()
	if !res.Renamed {
		t.Error("a double click on the title didn't ask to rename")
	}

	off = ""
	h.size = render.Point{X: 640, Y: 60}
	for range 3 {
		h.frame()
	}
	if h.drew("CLAUDE · WORKING") || h.find("More") == nil {
		t.Errorf("a narrow bar didn't fold its last facts behind …: %q", h.texts())
	}
	start = h.find("Start work ⌘⏎")
	if start == nil || start.Disabled || start.Bounds.Max.X > 640 {
		t.Fatalf("a narrow bar's primary action isn't in view and on: %+v", start)
	}
	h.click(mid(start.Bounds))
	if res.Action != 1 {
		t.Errorf("a click on Start work gave action %d, want 1", res.Action)
	}

	h.size = render.Point{X: 1200, Y: 60}
	for range 3 {
		h.frame()
	}
	if !h.drew("CLAUDE · WORKING") || h.find("More") != nil {
		t.Errorf("widened again, the facts didn't come back: %q", h.texts())
	}
}
