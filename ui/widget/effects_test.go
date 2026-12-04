package widget

import (
	"testing"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

func named(t *testing.T, name string) *theme.Resolved {
	t.Helper()
	r, err := theme.ResolveNamed(theme.Builtins(), name, theme.Dark)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func countOps(h *harness, match func(render.Op) bool) int {
	n := 0
	for _, op := range h.list.Ops {
		if match(op) {
			n++
		}
	}
	return n
}

// The theme's effects draw what they name: scanlines over the window in hacker, a grid behind a backdrop where grid is
// on, and a scrim frosts what it covers in neon; in the default dark theme, none of them.
func TestThemeEffects(t *testing.T) {
	open := true
	build := func(c *ui.Ctx) {
		c.Column("page", ui.Style{W: ui.Flex(1), H: ui.Flex(1)}, func(c *ui.Ctx) { GridBackdrop(c, "grid") })
		if open {
			Scrim(c, "scrim", ScrimOpts{Z: ui.LayerDialog, Fill: render.Color{A: 180}}, nil)
		}
	}
	thin := func(op render.Op) bool { return op.Kind == render.OpRect && (op.Rect.Dy() == 1 || op.Rect.Dx() == 1) }
	blur := func(op render.Op) bool { return op.Kind == render.OpEffect && op.Effect == render.Blur }
	scrimFill := func(op render.Op) bool { return op.Kind == render.OpRect && op.Style.Fill == render.Color{A: 180} }

	h := newHarness(t, theme.Dark, render.Point{X: 300, Y: 200}, build)
	if n := countOps(h, thin); n != 0 {
		t.Errorf("oriel dark draws %d hairlines, want no grid or scanlines", n)
	}
	if countOps(h, blur) != 0 || countOps(h, scrimFill) != 1 {
		t.Errorf("oriel dark: %d blurs and %d scrim fills, want a plain scrim", countOps(h, blur), countOps(h, scrimFill))
	}

	h.u.SetTheme(named(t, "hacker"))
	h.frame()
	if n := countOps(h, func(op render.Op) bool { return thin(op) && op.Rect.Dx() == 300 }); n < 60 {
		t.Errorf("hacker draws %d lines across the window, want its scanlines every 3px", n)
	}

	h.u.SetTheme(named(t, "neon"))
	h.frame()
	if countOps(h, blur) != 1 || countOps(h, scrimFill) != 0 {
		t.Errorf("neon: %d blurs and %d scrim fills, want the scrim frosted in place of its fill", countOps(h, blur), countOps(h, scrimFill))
	}

	open = false
	light, err := theme.ResolveNamed(theme.Builtins(), "oriel", theme.Light)
	if err != nil {
		t.Fatal(err)
	}
	h.u.SetTheme(light)
	h.frame()
	if n := countOps(h, thin); n < 10 {
		t.Errorf("oriel light draws %d hairlines, want its grid", n)
	}
}
