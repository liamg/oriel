package gitui_test

import (
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/gitx/gittest"
	"github.com/liamg/oriel/registry"
)

// A finding whose code is gone since it was made, or on a file the change no longer touches, still shows in the
// diff: above the files, saying why it isn't on the diff's lines and quoting the code it was on, and a click opens
// it. One on a changed line shows
// between the lines, not there.
func TestDiffListsThreadsNotOnItsLines(t *testing.T) {
	r := gittest.New(t)
	r.Write(map[string]string{"a.go": "package p\n\nfunc keep() {}\n", "c.go": "package p\n"})
	r.Commit("Ada", "base")
	r.Write(map[string]string{"a.go": "package p\n\nfunc keep() {}\n\nfunc kept() {}\n"})
	s := apptest.ThreadsScene(t, apptest.Options{WorkDir: r.Dir},
		[4]string{"a.go", "7", "func gone() {}", "gone() leaks the handle"},
		[4]string{"c.go", "3", "func alsoGone() {}", "alsoGone() never returns"},
		[4]string{"a.go", "5", "func kept() {}", "kept() needs a test"},
		[4]string{"c.go", "1", "package p", "the package needs a doc"})
	s.Run("diff.open", registry.Args{"root": r.Dir})
	s.Idle()
	s.Advance(time.Second) // past a loading face's least time, if the status read was slow enough to show it
	strip := s.WaitFor("3 open threads not on the diff's lines")
	for _, want := range []string{"a.go:7", "the code it was on is gone", "was:", "func gone() {}", "c.go:3", "func alsoGone() {}"} {
		if !strings.Contains(strip, want) {
			t.Errorf("the diff lacks %q:\n%s", want, strip)
		}
	}
	// One whose code is still there, in a file with no changes now, says that.
	if !apptest.HasAll(strip, "c.go:1", "the package needs a doc", "no changes to its file now") {
		t.Errorf("the thread on an unchanged file doesn't say so:\n%s", strip)
	}
	if !strings.Contains(strip, "kept() needs a test") {
		t.Errorf("the thread on a changed line isn't between the diff's lines:\n%s", strip)
	}
	s.Quiet()
	s.Golden("diff-threads-off-its-lines")
	s.ClickNode("c.go:3 alsoGone() never returns")
	s.Quiet()
	// Opened, it says its code is gone and shows it as it was, not whatever is at that line now.
	if text := s.Text(); !apptest.HasAll(text, "alsoGone() never returns", "the code it was on is gone", "func alsoGone() {}") {
		t.Errorf("the opened thread doesn't say its code is gone:\n%s", text)
	}
}
