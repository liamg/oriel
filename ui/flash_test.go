package ui

import (
	"testing"
	"time"
)

// A flash rises at once, fades to nothing over its time asking for the frames that move it, then stops asking; a
// new call flashes again. With reduced motion, or the window unfocused, it never shows.
func TestFlash(t *testing.T) {
	var call any = "yank 1"
	var got float32
	build := func(c *Ctx) {
		c.Row("row", Style{}, func(c *Ctx) { got = c.Flash("hl", call, 300*time.Millisecond) })
	}
	m := newMotion(t, false, build)
	if got <= 0 {
		t.Errorf("as it starts, %v, want it showing", got)
	}
	if m.u.NextFrame().IsZero() {
		t.Error("a flash under way asked for no frame")
	}
	m.clk.Advance(30 * time.Millisecond)
	m.frame()
	if got < .95 {
		t.Errorf("30ms in, %v, want near full", got)
	}
	m.clk.Advance(150 * time.Millisecond)
	m.frame()
	if got <= 0 || got >= .5 {
		t.Errorf("past half way, %v, want fading", got)
	}
	m.clk.Advance(150 * time.Millisecond)
	m.frame()
	if got != 0 {
		t.Errorf("past its time, %v, want 0", got)
	}
	if next := m.u.NextFrame(); !next.IsZero() {
		t.Errorf("faded, it asked for a frame at %v", next)
	}
	call = "yank 2"
	m.clk.Advance(30 * time.Millisecond)
	m.frame()
	m.clk.Advance(30 * time.Millisecond)
	m.frame()
	if got < .95 {
		t.Errorf("a new call 30ms in, %v, want near full", got)
	}

	still := newMotion(t, true, build)
	still.frame()
	if got != 0 {
		t.Errorf("with reduced motion, %v, want 0", got)
	}

	away := newMotion(t, false, build)
	away.u.SetWindow(false, false)
	call = "yank 3"
	away.frame()
	if got != 0 {
		t.Errorf("unfocused, %v, want 0", got)
	}
}
