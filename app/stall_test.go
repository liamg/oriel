package app_test

import (
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/registry"
)

// stallRecorder is a test's T that keeps what a fatal failure says and ends the test there, as FailNow would.
type stallRecorder struct {
	testing.TB
	fatal string
}

func (r *stallRecorder) Fatalf(f string, args ...any) {
	r.fatal = fmt.Sprintf(f, args...)
	r.SkipNow()
}

// stalled runs wait in a scene of rec's and answers what it failed saying.
func stalled(t *testing.T, wait func(s *apptest.Scene, rec *stallRecorder)) string {
	rec := &stallRecorder{}
	t.Run("scene", func(t *testing.T) {
		rec.TB = t
		wait(apptest.New(rec, apptest.Options{}), rec)
	})
	return rec.fatal
}

// A wait that only a move of the scene's clock could end, with nothing running, fails soon, saying so and where the
// timer it's stuck behind was set, rather than waiting out apptest.Timeout.
func TestAWaitStuckOnTheClockSaysSo(t *testing.T) {
	got := stalled(t, func(s *apptest.Scene, _ *stallRecorder) {
		s.Quiet()
		var done atomic.Bool
		s.Clock().AfterFunc(time.Minute, func() { done.Store(true) })
		s.Until("the minute's timer", done.Load)
	})
	for _, want := range []string{"waiting for the minute's timer", "until the scene's clock moves", "in 1m0s", "stall_test.go:"} {
		if !strings.Contains(got, want) {
			t.Errorf("the failure lacks %q:\n%s", want, got)
		}
	}
}

// With the clock held, a wait for work that waits on it fails the same way, naming the work.
func TestAWaitOnAHeldClockSaysSo(t *testing.T) {
	got := stalled(t, func(s *apptest.Scene, _ *stallRecorder) {
		s.Quiet()
		s.HoldClock()
		var waiting atomic.Bool
		waiting.Store(true)
		s.Registry().Contribute(registry.Busy{Name: "the debounce", Busy: waiting.Load, Waiting: waiting.Load})
		s.Clock().AfterFunc(time.Second, func() { waiting.Store(false) })
		s.Quiet()
	})
	for _, want := range []string{"the app to settle", "the debounce", "the clock is held", "in 1s", "stall_test.go:"} {
		if !strings.Contains(got, want) {
			t.Errorf("the failure lacks %q:\n%s", want, got)
		}
	}
}

// Work the wait steps the clock for isn't a stall: Quiet moves the clock on to the debounce and settles.
func TestAWaitThatStepsTheClockIsntStuck(t *testing.T) {
	got := stalled(t, func(s *apptest.Scene, _ *stallRecorder) {
		s.Quiet()
		var waiting atomic.Bool
		waiting.Store(true)
		s.Registry().Contribute(registry.Busy{Name: "the debounce", Busy: waiting.Load, Waiting: waiting.Load})
		s.Clock().AfterFunc(time.Minute, func() { waiting.Store(false) })
		s.Quiet()
	})
	if got != "" {
		t.Errorf("a wait the clock's step ends failed:\n%s", got)
	}
}
