package ui

import "time"

// FlashTime is how long a Flash takes when its caller doesn't say.
const FlashTime = 300 * time.Millisecond

// flashRise is the share of a flash spent rising to full.
const flashRise = 0.12

type flashState struct {
	call  any
	since time.Time
}

type flashKey struct{ key any }

// Flash is how strongly a one-shot afterglow shows now, 0..1: it rises on the first frame asked with call, keyed by
// key under this node, and eases back to 0 over d (FlashTime when 0), scaled by the motion speed. A new call
// flashes again. It's 0 with reduced motion, while the window is unfocused or hidden, and once it has faded.
func (c *Ctx) Flash(key, call any, d time.Duration) float32 {
	if d <= 0 {
		d = FlashTime
	}
	st := State[flashState](c, childID(c.e.id, flashKey{key}))
	now := c.Now()
	if st.since.IsZero() || st.call != call {
		st.call, st.since = call, now
	}
	if c.Still() || c.u.unfocused || c.u.hidden {
		return 0
	}
	d = time.Duration(float32(d) / c.u.opts.MotionSpeed)
	t := float32(now.Sub(st.since)) / float32(d)
	if t >= 1 {
		return 0
	}
	c.u.wakeAt(now.Add(FrameInterval))
	if t < flashRise {
		r := t / flashRise
		return .4 + .6*r*(2-r)
	}
	f := 1 - (t-flashRise)/(1-flashRise)
	return f * f
}
