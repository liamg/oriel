// Package clock is time as code that schedules work reads it: now, and a function run after a while. The real one
// is the system's; a test's (clocktest) moves only when the test moves it, so what's timed happens exactly then.
package clock

import (
	"context"
	"time"
)

// Clock tells the time and runs functions later.
type Clock interface {
	Now() time.Time
	// AfterFunc runs f once d has passed: the system's clock on a goroutine of its own, a test's as it moves past.
	AfterFunc(d time.Duration, f func()) Timer
}

// Timer is a function waiting to run.
type Timer interface {
	// Stop keeps it from running, saying whether it was still waiting.
	Stop() bool
}

// Real is the system's clock.
func Real() Clock { return real{} }

// Or is c, or the system's clock when c is nil.
func Or(c Clock) Clock {
	if c == nil {
		return real{}
	}
	return c
}

// Sleep waits d on c (the system's when nil), or until ctx ends, saying whether d passed.
func Sleep(ctx context.Context, c Clock, d time.Duration) bool {
	done := make(chan struct{})
	t := Or(c).AfterFunc(d, func() { close(done) })
	select {
	case <-done:
		return true
	case <-ctx.Done():
		t.Stop()
		return false
	}
}

type real struct{}

func (real) Now() time.Time                            { return time.Now() }
func (real) AfterFunc(d time.Duration, f func()) Timer { return time.AfterFunc(d, f) }
