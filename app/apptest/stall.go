package apptest

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/liamg/oriel/registry"
)

// stallGrace is how long a wait goes on with only the scene's clock able to end it before it fails saying so,
// rather than waiting out Timeout.
const stallGrace = 2 * time.Second

// stall notices, across one wait's turns, when nothing but a move of the scene's clock could change what it waits
// for: nothing running, nothing handed to the loop, no redraw asked for, a timer set, and the wait not moving the
// clock to it (nothing busy said it waits on it, or the clock is held).
type stall struct{ since time.Time }

// check fails the test once the wait has stalled on the clock for stallGrace.
func (st *stall) check(s *Scene, what string) {
	s.T.Helper()
	timers := s.clock.waiting()
	if len(timers) == 0 || s.Queued() || s.Poked() || s.clock.firing.Load() > 0 || registry.RunningNow(s.Registry()) {
		st.since = time.Time{}
		return
	}
	now := time.Now()
	if st.since.IsZero() {
		st.since = now
		return
	}
	if now.Sub(st.since) < stallGrace {
		return
	}
	held := ""
	if s.clockHeld.Load() {
		held = " (the clock is held: HoldClock)"
	}
	var set strings.Builder
	for i, t := range timers {
		if i == 5 {
			fmt.Fprintf(&set, "\n  and %d more", len(timers)-i)
			break
		}
		fmt.Fprintf(&set, "\n  in %s, set at %s", t.at.Sub(s.Now()), t.from)
	}
	if w := s.UI().NextFrame(); !w.IsZero() {
		fmt.Fprintf(&set, "\n  the window's next frame: in %s", w.Sub(s.Now()))
	}
	s.T.Fatalf("waiting for %s: nothing is running, and nothing will change until the scene's clock moves%s.\n"+
		"timers set:%s\nmove it on (s.Advance), or wait for what steps it (Quiet, a registry.Busy that's Waiting)%s",
		what, held, set.String(), s.stuck())
}

// timerFrom is where a timer was set: the first caller outside the clock's own packages.
func timerFrom() string {
	pcs := make([]uintptr, 16)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(3, pcs)])
	first := ""
	for {
		f, more := frames.Next()
		if first == "" {
			first = fmt.Sprintf("%s:%d", f.File, f.Line)
		}
		if !strings.Contains(f.File, "/internal/clock/") && !strings.Contains(f.File, "/app/apptest/") {
			return fmt.Sprintf("%s:%d (%s)", f.File, f.Line, f.Function)
		}
		if !more {
			return first
		}
	}
}
