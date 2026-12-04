package shell_test

import (
	"context"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/apptest/rig"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/ui/layout"
)

// counted counts its activations and deactivations.
type counted struct {
	activated, deactivated atomic.Int32
}

func (p *counted) Manifest() plugin.Manifest { return plugin.Manifest{ID: "test/counted"} }

func (p *counted) Activate(context.Context, plugin.Host) error {
	p.activated.Add(1)
	return nil
}

func (p *counted) Deactivate(context.Context) error {
	p.deactivated.Add(1)
	return nil
}

// Plugins live as long as the app: bringing a session in another directory to the front moves the window onto it
// underneath them, and doesn't start them again.
func TestFollowingASessionKeepsThePluginsRunning(t *testing.T) {
	lw := rig.NewHost(t)
	p := &counted{}
	w := apptest.NewWindow(t, apptest.WindowOpts{State: t.TempDir(), Config: apptest.Connect(lw.W), Plugins: []plugin.Plugin{p}})
	w.UntilState("the machine", func(st core.State) bool { return !st.Machine.Sampled.IsZero() })
	dirOf := func(id core.SessionID) string {
		se, _ := w.Store.Session(id)
		return kit.SessionDir(se.Snapshot())
	}
	on := func(id core.SessionID) {
		t.Helper()
		want := dirOf(id)
		w.WaitFor("the window on "+string(id)+"'s directory", func() bool {
			win, ok := kit.WindowOf(w.Host)
			return ok && win.Dir() == want
		})
	}
	// A session started is brought to the front once it has: the window on it, before another is.
	start := func(name string) core.SessionID {
		t.Helper()
		w.RunFinished("session.start", registry.Args{"kind": "work", "name": name, "provider": "fake", "repos": lw.Repo})
		lw.Fake.WaitStarted(t)
		st := w.UntilState("session "+name+" in front", func(st core.State) bool {
			se, ok := st.Session(apptest.Named(st, name))
			return ok && kit.SessionDir(se.Snapshot()) != "" && st.Focus == se.ID()
		})
		se, _ := st.Session(apptest.Named(st, name))
		on(se.ID())
		return se.ID()
	}
	follows := func(id core.SessionID) {
		t.Helper()
		if err := w.Store.Apply(core.SessionFocused{ID: id}); err != nil {
			t.Fatal(err)
		}
		on(id)
	}
	a, b := start("a"), start("b")
	if dirOf(a) == dirOf(b) {
		t.Fatalf("both sessions are in %s", dirOf(a))
	}
	follows(a)
	w.Idle()
	// A global float stays over every session; another float stays with its session's layout.
	w.Run("view.open", registry.Args{"id": "problems", "place": "float", "global": true})
	w.Run("view.open", registry.Args{"id": kit.RequestsView, "place": "float"})
	follows(b)
	w.Idle()
	floating := func(id string) bool {
		var ok bool
		if err := w.Do(func() error {
			for _, f := range w.Host.Layout().Floats {
				ok = ok || slices.ContainsFunc(f.Leaf.Tabs, func(v layout.ViewRef) bool { return v.ID == id })
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if !floating("problems") || floating(kit.RequestsView) {
		t.Errorf("on b: want the global float and not a's other one")
	}
	follows(a)
	w.Idle()
	if !floating("problems") || !floating(kit.RequestsView) {
		t.Errorf("back on a: want both floats")
	}
	if n, d := p.activated.Load(), p.deactivated.Load(); n != 1 || d != 0 {
		t.Errorf("following sessions activated the plugin %d times and deactivated it %d times, want once and never", n, d)
	}
	for _, n := range w.Store.State().Notifications {
		if n.Severity == core.SevWarning || n.Severity == core.SevError {
			t.Errorf("following sessions raised a %s from %s: %s: %s", n.Severity, n.Source, n.Title, n.Text)
		}
	}
}

// holding takes Window.Hold as the window moves, and lets the test release it.
type holding struct {
	release chan func()
}

func (p *holding) Manifest() plugin.Manifest        { return plugin.Manifest{ID: "test/holding"} }
func (p *holding) Deactivate(context.Context) error { return nil }
func (p *holding) Activate(_ context.Context, h plugin.Host) error {
	kit.OnDirChanged(h, "holds the window", func(kit.DirChanged) {
		w, _ := kit.WindowOf(h)
		p.release <- w.Hold()
	})
	return nil
}

// A plugin still reading what the new directory's views need holds the window behind the opening cover, and the
// directory is laid out once it lets go.
func TestAMoveWaitsForWhatHoldsIt(t *testing.T) {
	p := &holding{release: make(chan func(), 1)}
	r := apptest.NewWindow(t, apptest.WindowOpts{State: t.TempDir(), WorkDir: t.TempDir(), Plugins: []plugin.Plugin{p}})
	dir := t.TempDir()
	if err := r.Do(func() error {
		w, _ := kit.WindowOf(r.Host)
		return w.Reopen(dir, "")
	}); err != nil {
		t.Fatal(err)
	}
	release := <-p.release
	r.WaitText("Opening")
	before := len(r.Win.Frames())
	if err := r.Do(func() error { r.Host.Redraw(); return nil }); err != nil {
		t.Fatal(err)
	}
	if f := r.WaitAfter("a frame while it's held", before, func(string) bool { return true }); !strings.Contains(f, "Opening") {
		t.Fatalf("the window laid the directory out while a plugin held it:\n%s", f)
	}
	release()
	r.WaitGone("Opening")
}
