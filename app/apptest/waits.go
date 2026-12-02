package apptest

import (
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/liamg/oriel/registry/services"

	"github.com/liamg/oriel/app/apptest/rig"
	"github.com/liamg/oriel/app/editor"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/watch"
)

// WaitExit waits for the app to exit on its own, as quitting does, failing the test if it exited with an error.
func (w *Window) WaitExit() {
	w.T.Helper()
	select {
	case err := <-w.done:
		w.once.Do(func() {})
		if err != nil {
			w.T.Fatalf("the app exited with %v", err)
		}
	case <-time.After(10 * time.Second):
		w.T.Fatal("Oriel didn't quit")
	}
}

// WaitProject waits for the window to be on the project dir (Host.Here).
func (w *Window) WaitProject(dir string) {
	w.T.Helper()
	w.WaitFor("the window on "+dir, func() bool { return filepath.Clean(w.Host.Here().Project) == filepath.Clean(dir) })
}

// WaitSessionOpen waits for the session named name to be in front with the window moved onto its project and laid
// out there (Window.Arrived: its kind's layout landed, and drawn), and answers it. The move lands after the session
// comes to the front, and the layout after the move, so a test does nothing before them that they'd undo: where
// focus is, or what's where.
func (w *Window) WaitSessionOpen(name string) core.SessionState {
	w.T.Helper()
	st := w.UntilState(name+" in front", func(st core.State) bool { return FocusedOn(st, name) })
	se, _ := st.Session(Named(st, name))
	snap := se.Snapshot()
	if p, ok := snap.Primary(); ok {
		w.WaitProject(p.Dir)
		w.WaitFor("the window laid out on "+p.Dir, func() bool {
			win, ok := kit.WindowOf(w.Host)
			return !ok || win.Arrived()
		})
		w.Taken()
	}
	return snap
}

// Drain waits for every event sent to the window to be taken, then for the app to go idle after them (Idle): what
// a test waits for before it asserts that a click or a key did nothing, rather than a while.
func (w *Window) Drain() {
	w.T.Helper()
	w.Taken()
	w.Idle()
}

// Taken waits for the events sent to the window to be taken and handled: none left to read, then two frames built,
// as a key read while a frame is owed goes in once it's drawn. It's for a click or a key or two; a key typed behind
// several kept ones can wait longer, so a test of what keys did waits for that. It doesn't wait for work they started.
func (w *Window) Taken() {
	w.T.Helper()
	Poll(w.T, "the window to take what was sent", func() bool { return w.Win.Pending() == 0 })
	for range 2 {
		_, built := w.look()
		Recv(w.T, "a frame after what was sent", built)
	}
	if err := w.Do(func() error { return nil }); err != nil {
		w.T.Fatal(err)
	}
}

// WaitSearch frames until project search has finished and the frame has want, and answers the frame's text.
func (s *Scene) WaitSearch(want string) string {
	s.T.Helper()
	deadline := time.Now().Add(Timeout)
	for {
		PluginOf[*editor.Search](s, "search").Wait()
		s.Frame()
		text := s.Text()
		if strings.Contains(text, want) {
			return text
		}
		if time.Now().After(deadline) {
			s.T.Fatalf("no %q:\n%s", want, text)
		}
	}
}

// Idle waits until the app has nothing under way or due, over two frames running: no contributor busy
// (registry.Busy), no read a frame asked for (kit.Reads) under way, and no watched source (services.Watches)
// reading, or due a read for a subscriber that wants one now. Each look waits for the frame built after it (the
// look asks for one), so what that frame starts is seen by the next. It's what the app is when it's left alone: not
// a while, the work done. It fails the test, naming what's still at work, if that never comes. The window must be
// showing: a hidden one builds nothing.
func (w *Window) Idle() {
	w.T.Helper()
	deadline := time.After(Timeout)
	for calm := 0; calm < 2; {
		busy, built := w.look()
		if len(busy) > 0 {
			calm = 0
		} else {
			calm++
		}
		select {
		case <-built:
		case <-deadline:
			w.T.Fatalf("the app never went idle: still at work: %s", strings.Join(append(busy, "the frame after a look"), ", "))
		}
	}
}

// look names what the app has under way or due, looked at on the loop, and answers a channel closed once the next
// frame is built.
func (w *Window) look() (busy []string, built <-chan struct{}) {
	done := make(chan struct{})
	if err := w.Do(func() error {
		busy = append(registry.BusyNow(w.Host), dueSources(w.Host, w.Store.State())...)
		var once sync.Once
		var cancel registry.Disposable
		cancel = w.Host.Framed(func() { once.Do(func() { cancel.Dispose(); close(done) }) })
		return nil
	}); err != nil {
		w.T.Fatal(err)
	}
	return busy, done
}

// dueSources are the keys of the sources the app's and each session's managers are reading, or would read now.
func dueSources(r registry.Registry, st core.State) []string {
	ws, ok := services.WatchesOf(r)
	if !ok {
		return nil
	}
	ms := []*watch.Manager{ws.App()}
	for _, se := range st.Sessions {
		ms = append(ms, ws.For(se.ID))
	}
	var out []string
	for _, m := range ms {
		if m == nil {
			continue
		}
		for _, s := range m.Stats() {
			active := s.State == "watching" || s.State == "polling"
			// A stale source read within its MaxAge waits for it to pass: not due now.
			due := s.LastRead.IsZero() || s.Stale && time.Since(s.LastRead) >= s.Need.MaxAge
			if s.State == "reading" || active && due {
				out = append(out, m.Name()+": "+s.Key)
			}
		}
	}
	return out
}

// Until draws frames, running the work handed to the loop, until ok; it fails the test after Timeout.
func (s *Scene) Until(what string, ok func() bool) {
	s.T.Helper()
	if !s.Headless.Until(Timeout, ok) {
		s.T.Fatalf("waiting for %s; notices %q:\n%s%s", what, rig.NoticeTexts(s.Store().State().Notifications), s.Text(), rig.Stuck())
	}
}

// UntilState draws frames until ok holds of the state, as Until does, and answers that state.
func (s *Scene) UntilState(what string, ok func(core.State) bool) core.State {
	s.T.Helper()
	var st core.State
	s.Until(what, func() bool { st = s.Store().State(); return ok(st) })
	return st
}

// WaitFor frames until the frame's text, its lines run together, has want, for up to Timeout, and answers that text.
func (s *Scene) WaitFor(want string) string {
	s.T.Helper()
	deadline := time.Now().Add(Timeout)
	for {
		s.Frame()
		text := strings.ReplaceAll(s.Text(), "\n", "")
		if strings.Contains(text, want) || time.Now().After(deadline) {
			return text
		}
		time.Sleep(5 * time.Millisecond)
	}
}
