package apptest

import (
	"context"
	"strings"
	"testing"

	"github.com/liamg/oriel/app/apptest/rig"
	"github.com/liamg/oriel/internal/waitfor"
	"github.com/liamg/oriel/render/headless"
)

// Recv waits for ch to send, and answers what it sent; it fails the test after Timeout, naming what. It's the hang
// guard on a channel, with the harness's one timeout rather than a guess of the test's own.
func Recv[T any](t testing.TB, what string, ch <-chan T) T {
	t.Helper()
	return waitfor.RecvFor(t, Timeout, what, ch, rig.Stuck)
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
	return waitfor.RecvFor(w.T, Timeout, what, ch, w.stuck)
}

// FrameOf waits for a frame of win that satisfies ok, and answers it; it fails the test after Timeout naming what,
// with win's last frame and what each of more says of it. It's for an app a test runs itself, with no Window around
// it.
func FrameOf(t testing.TB, win *headless.Window, what string, ok func(headless.Frame) bool, more ...func(headless.Frame) string) headless.Frame {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	f, err := win.WaitFrame(ctx, ok)
	if err != nil {
		var b strings.Builder
		for _, m := range more {
			b.WriteString("; " + m(f))
		}
		t.Fatalf("no frame with %s%s; last frame:\n%s%s", what, b.String(), f.Text(), rig.Stuck())
	}
	return f
}
