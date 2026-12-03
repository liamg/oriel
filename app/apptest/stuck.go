package apptest

import (
	"fmt"
	"strings"

	"github.com/liamg/oriel/app/apptest/rig"
	"github.com/liamg/oriel/registry"
)

// busyNow names what the scene has under way: contributors busy (the loop's queue among them), a redraw asked for
// since the last frame.
func (s *Scene) busyNow() []string {
	busy := registry.BusyNow(s.Registry())
	if s.Poked() {
		busy = append(busy, "a redraw asked for")
	}
	return busy
}

// stuck is what a wait that timed out adds to its message, so a failure says where the app stood: its notices, what
// was still busy, the last frame and the goroutines at work.
func (s *Scene) stuck() string {
	return fmt.Sprintf("\nnotices: %q\nstill busy: %s\nthe frame:\n%s%s", rig.NoticeTexts(s.Store().State().Notifications),
		orNothing(s.busyNow()), s.Headless.Text(), rig.Stuck())
}

// stuck is Scene.stuck for a window: its notices, the last frame it drew and the goroutines at work.
func (w *Window) stuck() string {
	last := ""
	if fs := w.Win.Frames(); len(fs) > 0 {
		last = fs[len(fs)-1].Text()
	}
	return fmt.Sprintf("\nnotices: %q\nthe frame:\n%s%s", rig.NoticeTexts(w.Store.State().Notifications), last, rig.Stuck())
}

func orNothing(busy []string) string {
	if len(busy) == 0 {
		return "nothing"
	}
	return strings.Join(busy, ", ")
}
