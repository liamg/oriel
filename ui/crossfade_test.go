package ui

import (
	"testing"
	"time"

	"github.com/liamg/oriel/theme"
)

func resolved(t *testing.T, v theme.Variant) *theme.Resolved {
	t.Helper()
	st, err := theme.Stack(theme.Builtins(), "oriel")
	if err != nil {
		t.Fatal(err)
	}
	th, err := theme.Resolve(st, v)
	if err != nil {
		t.Fatal(err)
	}
	return th
}

// Setting a theme by another name or variant crossfades to it: what's built sees colours between the two, then the
// new theme's once the motion spring has settled, and no more frames are asked for. The same theme set again, or
// any with reduced motion, takes at once.
func TestThemeCrossfade(t *testing.T) {
	dark, light := resolved(t, theme.Dark), resolved(t, theme.Light)
	var bg theme.Color
	build := func(c *Ctx) {
		if th := c.Theme(); th != nil {
			bg = th.C(theme.BgBase)
		}
	}
	m := newMotion(t, false, build)
	m.u.SetTheme(dark)
	m.frame()
	m.u.SetTheme(light)
	m.clk.Advance(30 * time.Millisecond)
	m.frame()
	from, to := dark.C(theme.BgBase), light.C(theme.BgBase)
	if bg == from || bg == to {
		t.Errorf("30ms into the switch the background is %v, want between %v and %v", bg, from, to)
	}
	for range 40 {
		m.clk.Advance(time.Second / 120)
		m.frame()
	}
	if bg != to || m.u.Theme() != light {
		t.Errorf("settled, the background is %v, want %v, and the theme the one set", bg, to)
	}
	if next := m.u.NextFrame(); !next.IsZero() {
		t.Errorf("settled, it asked for a frame at %v", next)
	}
	m.u.SetTheme(resolved(t, theme.Light))
	m.frame()
	if bg != to {
		t.Errorf("the same theme set again moved the background to %v", bg)
	}

	still := newMotion(t, true, build)
	still.u.SetTheme(dark)
	still.frame()
	still.u.SetTheme(light)
	still.frame()
	if bg != to {
		t.Errorf("with reduced motion, the background is %v, want the new theme's %v at once", bg, to)
	}
}
