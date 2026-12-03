package waitfor

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"
)

// fatals is a T whose Fatalf records the failure and ends the goroutine, as testing's does.
type fatals struct {
	testing.TB
	msg string
}

func (f *fatals) Helper() {}
func (f *fatals) Fatalf(format string, args ...any) {
	f.msg = fmt.Sprintf(format, args...)
	runtime.Goexit()
}

// run calls fn with a recording T on a goroutine of its own, and answers what it failed with.
func run(t *testing.T, fn func(testing.TB)) string {
	f := &fatals{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn(f)
	}()
	<-done
	return f.msg
}

// Recv answers what the channel sends.
func TestRecvAnswersWhatsSent(t *testing.T) {
	ch := make(chan int, 1)
	ch <- 7
	if got := Recv(t, "seven", ch); got != 7 {
		t.Errorf("got %d", got)
	}
}

// A channel that never sends fails the test, naming what it waited for and what more says.
func TestRecvNamesWhatNeverCame(t *testing.T) {
	msg := run(t, func(tb testing.TB) {
		RecvFor(tb, time.Millisecond, "the answer", make(chan int), func() string { return "the server was asleep" })
	})
	if !strings.Contains(msg, "waiting for the answer") || !strings.Contains(msg, "the server was asleep") {
		t.Errorf("failed with %q", msg)
	}
}
