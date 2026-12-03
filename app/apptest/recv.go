package apptest

import (
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest/rig"
	"github.com/liamg/oriel/internal/waitfor"
)

// Recv waits for ch to send, and answers what it sent; it fails the test after Timeout, naming what. It's the hang
// guard on a channel, with the harness's one timeout rather than a guess of the test's own.
func Recv[T any](t testing.TB, what string, ch <-chan T) T {
	t.Helper()
	timer := time.NewTimer(Timeout)
	defer timer.Stop()
	select {
	case v := <-ch:
		return v
	case <-timer.C:
		t.Fatalf("waiting for %s%s", what, rig.Stuck())
	}
	var zero T
	return zero
}

// Poll waits for ok, looking again every millisecond, and fails the test after Timeout, naming what. It's for what
// no scene or window draws: a file, a fake's record, a goroutine's result. A scene's own conditions are Until's.
func Poll(t testing.TB, what string, ok func() bool) {
	t.Helper()
	waitfor.PollFor(t, Timeout, what, ok, rig.Stuck)
}

// RecvIn is Recv for what the app answers after something done in w: on a timeout it shows w's last frame too, to
// say what the action met.
func RecvIn[T any](w *Window, what string, ch <-chan T) T {
	w.T.Helper()
	timer := time.NewTimer(Timeout)
	defer timer.Stop()
	select {
	case v := <-ch:
		return v
	case <-timer.C:
		text := ""
		if fs := w.Win.Frames(); len(fs) > 0 {
			text = fs[len(fs)-1].Text()
		}
		w.T.Fatalf("waiting for %s; the frame:\n%s%s", what, text, rig.Stuck())
	}
	var zero T
	return zero
}
