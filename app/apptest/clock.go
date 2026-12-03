package apptest

import (
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/liamg/oriel/internal/clock"
)

// sceneClock is a scene's clock (registry.Registry.Clock): it reads the scene's Now, and what's timed on it waits
// until the scene's time passes it, with Advance, or Quiet when it's all there is to wait for. What's timed for now
// runs at once, on a goroutine of its own, as on the system's clock: work waiting for it needn't wait for the test.
type sceneClock struct {
	now    func() time.Time
	mu     sync.Mutex
	timers []*sceneTimer
	firing atomic.Int32 // what's timed for now, not run yet
}

// nowTimer is what's timed for now on a sceneClock, counted until it has run or is stopped.
type nowTimer struct {
	c *sceneClock
	t clock.Timer
}

func (t nowTimer) Stop() bool {
	if !t.t.Stop() {
		return false
	}
	t.c.firing.Add(-1)
	return true
}

type sceneTimer struct {
	c    *sceneClock
	at   time.Time
	f    func()
	from string // where it was set
}

func (c *sceneClock) Now() time.Time { return c.now() }

func (c *sceneClock) AfterFunc(d time.Duration, f func()) clock.Timer {
	if d <= 0 {
		c.firing.Add(1)
		return nowTimer{c, clock.Real().AfterFunc(0, func() {
			defer c.firing.Add(-1)
			f()
		})}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	t := &sceneTimer{c: c, at: c.now().Add(d), f: f, from: timerFrom()}
	c.timers = append(c.timers, t)
	return t
}

func (t *sceneTimer) Stop() bool {
	t.c.mu.Lock()
	defer t.c.mu.Unlock()
	was := slices.Contains(t.c.timers, t)
	t.c.timers = slices.DeleteFunc(t.c.timers, func(o *sceneTimer) bool { return o == t })
	return was
}

// next is when the first timer waiting is due, if one is.
func (c *sceneClock) next() (time.Time, bool) {
	t, ok := c.nextTimer()
	if !ok {
		return time.Time{}, false
	}
	return t.at, true
}

// waiting is the timers set, soonest first.
func (c *sceneClock) waiting() []sceneTimer {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]sceneTimer, 0, len(c.timers))
	for _, t := range c.timers {
		out = append(out, *t)
	}
	slices.SortStableFunc(out, func(a, b sceneTimer) int { return a.at.Compare(b.at) })
	return out
}

// nextTimer is the first timer waiting, if one is.
func (c *sceneClock) nextTimer() (sceneTimer, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var first *sceneTimer
	for _, t := range c.timers {
		if first == nil || t.at.Before(first.at) {
			first = t
		}
	}
	if first == nil {
		return sceneTimer{}, false
	}
	return *first, true
}

// due takes the first timer due by end, if one is.
func (c *sceneClock) due(end time.Time) (*sceneTimer, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	i := -1
	for j, t := range c.timers {
		if !t.at.After(end) && (i < 0 || t.at.Before(c.timers[i].at)) {
			i = j
		}
	}
	if i < 0 {
		return nil, false
	}
	t := c.timers[i]
	c.timers = slices.Delete(c.timers, i, i+1)
	return t, true
}

// Now is the window's clock.
func (s *Scene) Now() time.Time {
	s.nowMu.Lock()
	defer s.nowMu.Unlock()
	return s.now
}

// SetNow sets the window's clock, running nothing timed on it (Advance does).
func (s *Scene) SetNow(t time.Time) {
	s.nowMu.Lock()
	defer s.nowMu.Unlock()
	s.now = t
}

// Advance moves the scene's clock on by d, running what's timed on it on the way, each at its own time, in order.
func (s *Scene) Advance(d time.Duration) {
	s.T.Helper()
	end := s.Now().Add(d)
	for {
		t, ok := s.clock.due(end)
		if !ok {
			break
		}
		if t.at.After(s.Now()) {
			s.SetNow(t.at)
		}
		t.f()
	}
	s.SetNow(end)
}

// stepClock moves the scene's clock to the first timer waiting on it, if there is one, and runs it.
func (s *Scene) stepClock() bool {
	if s.clockHeld.Load() {
		return false
	}
	at, ok := s.clock.next()
	if !ok {
		return false
	}
	s.Advance(max(at.Sub(s.Now()), 0))
	return true
}

// At is a time of day on Day.
func At(h, m, s int) time.Time {
	return Day.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(s)*time.Second)
}

// Clock is the scene's clock: it reads Now, and what's timed on it runs as Advance or Quiet passes it.
func (s *Scene) Clock() clock.Clock { return s.clock }

// NowClock reads the scene's Now, but what's timed on it runs by the system's clock, which neither Advance nor Quiet
// moves: for timers a test shouldn't step to, such as a conversation's idle end.
func (s *Scene) NowClock() clock.Clock { return nowClock(s.Now) }

// nowClock is a clock.Clock that reads now; its timers are the real clock's.
type nowClock func() time.Time

func (c nowClock) Now() time.Time { return c() }

func (nowClock) AfterFunc(d time.Duration, f func()) clock.Timer { return clock.Real().AfterFunc(d, f) }

// HoldClock keeps the scene's clock where it is: no wait (Quiet, Until, Idle…) moves it on to a timer any more, only
// Advance and SetNow do. It's for a test of what the clock shows (a golden's "just now", "checked 1s ago"), which a
// wait stepping on to some poll's timer would make depend on how long the work took; a wait that needs a timer to fire
// then fails, naming what's still busy, rather than moving the time it shows.
func (s *Scene) HoldClock() { s.clockHeld.Store(true) }
