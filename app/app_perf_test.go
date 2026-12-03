//go:build perf

package app_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/render/headless"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// Sweeping down a menu, each row's highlight eases in while the pointer goes on moving over it: moves that change
// nothing build no frame, but mustn't hold back the frames the easing needs.
func TestMenuHoverWhileThePointerMovesBudget(t *testing.T) {
	b := boot(t, menuView{})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	b.win.WaitFrame(ctx, func(f headless.Frame) bool { return strings.Contains(f.Text(), "Close All") })
	for n := len(b.win.Frames()); ; {
		time.Sleep(200 * time.Millisecond) //oriel:realtime a perf budget: the easing settles on the real clock the frames are drawn by
		if m := len(b.win.Frames()); m == n || ctx.Err() != nil {
			break
		} else {
			n = m
		}
	}
	// The root view sits under the titlebar; the menu's rows are 30px under 4px of pad.
	row := func(i int) render.Point {
		return render.Point{X: 144, Y: kit.TitleH + 4 + 15 + 30*float32(i)}
	}
	frames := b.win.Frames()
	last := frames[len(frames)-1]
	bg := fillAt(last, row(2), render.Color{})
	hover := fillAt(last, row(0), bg) // the first row starts highlighted
	if hover.A == 0 {
		t.Fatal("no highlight on the first row")
	}
	near := func(a, b render.Color) bool {
		d := func(x, y uint8) bool { return max(x, y)-min(x, y) <= 2 }
		return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B) && d(a.A, b.A)
	}
	const stay, every = 400 * time.Millisecond, 2 * time.Millisecond
	for i := 1; i < 4; i++ {
		start := len(b.win.Frames())
		for j := range int(stay / every) {
			b.win.Send(render.PointerEvent{Kind: render.PointerMove, Pos: render.Point{X: row(i).X + float32(j%20), Y: row(i).Y}})
			time.Sleep(every) //oriel:realtime a perf budget: the pointer moves at a person's pace, in real time
		}
		moving := b.win.Frames()[start:]
		var got render.Color
		if len(moving) > 0 {
			got = fillAt(moving[len(moving)-1], row(i), bg)
		}
		if !near(got, hover) {
			t.Errorf("after %v of moves over row %d it's drawn %v in %d frames, not the highlight %v", stay, i, got, len(moving), hover)
		}
	}
	b.close(t)
}

// fillAt is the colour of the last rect drawn under p that isn't fill, or zero.
func fillAt(f headless.Frame, p render.Point, not render.Color) render.Color {
	var got render.Color
	for _, op := range f.Ops {
		r := op.Rect
		if op.Kind == render.OpRect && op.Style.Fill.A > 0 && op.Style.Fill != not && p.X >= r.Min.X && p.X < r.Max.X && p.Y >= r.Min.Y && p.Y < r.Max.Y {
			got = op.Style.Fill
		}
	}
	return got
}

// menuView is a plugin view showing a menu at the root view's corner.
type menuView struct{}

func (menuView) Manifest() plugin.Manifest { return plugin.Manifest{ID: "test.menu"} }
func (menuView) Activate(_ context.Context, h plugin.Host) error {
	items := []widget.MenuItem{{Label: "Close"}, {Label: "Close Others"}, {Label: "Close to the Right"}, {Label: "Close All"}}
	h.View(kit.RootView, uireg.ViewFunc(func(uireg.ViewCtx) ui.Node {
		return &ui.Func{Key: "menu", Fn: func(c *ui.Ctx) { widget.Menu(c, "menu", items, widget.MenuOpts{}) }}
	}))
	return nil
}
func (menuView) Deactivate(context.Context) error { return nil }
