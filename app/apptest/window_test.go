package apptest

import (
	"testing"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// A click isn't aimed at a frame that read input, which is drawn as it was before the input took effect: the frame
// that reads the click closing a cover still draws the cover, and a click aimed there would close it again, never
// reaching what's under it. It's aimed at the next, which shows the cover gone.
func TestAClickIsAimedAtWhatInputDid(t *testing.T) {
	ran := make(chan string, 4)
	covered := true
	r := NewWindow(t, WindowOpts{State: t.TempDir(), Setup: func(h plugin.Host) {
		h.Command(registry.Command{ID: "test.under.run", Run: func(registry.Ctx, registry.Args) error { ran <- "under"; return nil }})
		h.Contribute(uireg.StartEntry{Name: "under", Title: "Say under", Desc: "under the cover", Command: "test.under.run", Order: 5})
		h.View(kit.OverlayPrefix+"cover", uireg.ViewFunc(func(uireg.ViewCtx) ui.Node {
			return &ui.Func{Key: "cover", Fn: func(c *ui.Ctx) {
				if !covered {
					return
				}
				if widget.Scrim(c, "scrim", widget.ScrimOpts{Z: ui.LayerDialog}, func(c *ui.Ctx) {
					if widget.Button(c, "uncover", "Uncover", widget.ButtonOpts{}) {
						covered = false
					}
				}) {
					covered = false
				}
			}}
		}))
	}})
	uncover := r.TextPoint("Uncover")
	r.TextPoint("Say under")
	under := textIn("Say under", false)
	if err := r.Do(func() error {
		r.Click(uncover)
		var d registry.Disposable
		d = r.Host.Framed(func() { // after each frame, starting with the one that reads the click on Uncover
			if r.aim(under, render.ButtonPrimary, 1, 0) {
				d.Dispose()
			}
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := Recv(t, "the click under the cover", ran); got != "under" {
		t.Errorf("the click ran %q", got)
	}
}
