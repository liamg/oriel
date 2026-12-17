package gitui_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/gitx/gittest"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/layout"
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

// Many threads off the diff's lines start folded to one line, so the diff stays in view; a click unfolds them into a
// list of its own that scrolls, and a second click folds it again.
func TestDiffFoldsManyThreadsNotOnItsLines(t *testing.T) {
	r := gittest.New(t)
	r.Write(map[string]string{"a.go": "package p\n\nfunc keep() {}\n", "c.go": "package p\n"})
	r.Commit("Ada", "base")
	r.Write(map[string]string{"a.go": "package p\n\nfunc keep() {}\n\nfunc kept() {}\n"})
	var threads [][4]string
	for i := 2; i <= 21; i++ {
		threads = append(threads, [4]string{"c.go", fmt.Sprint(i), fmt.Sprintf("func gone%d() {}", i), fmt.Sprintf("gone%d() leaks", i)})
	}
	s := apptest.ThreadsScene(t, apptest.Options{WorkDir: r.Dir}, threads...)
	s.Run("diff.open", registry.Args{"root": r.Dir})
	s.Idle()
	s.Advance(time.Second) // past a loading face's least time, if the status read was slow enough to show it
	s.WaitFor("20 open threads not on the diff's lines")
	s.Quiet()
	if _, ok := s.Shows("gone2() leaks"); ok {
		t.Errorf("20 threads off the diff's lines aren't folded:\n%s", s.Text())
	}
	if _, ok := s.Shows("@@ -1,3 +1,5 @@"); !ok {
		t.Errorf("the diff isn't in view under the folded threads:\n%s", s.Text())
	}
	s.ClickText("20 open threads not on the diff's lines")
	s.Quiet()
	if _, ok := s.Shows("gone2() leaks"); !ok {
		t.Errorf("a click doesn't unfold the threads:\n%s", s.Text())
	}
	// The list scrolls in a box of its own: its last thread is past its edge, and the diff stays in view under it.
	if _, ok := s.Shows("gone21() leaks"); ok {
		t.Errorf("the unfolded threads don't scroll in a box of their own:\n%s", s.Text())
	}
	if _, ok := s.Shows("@@ -1,3 +1,5 @@"); !ok {
		t.Errorf("the unfolded threads push the diff out of view:\n%s", s.Text())
	}
	s.ClickText("20 open threads not on the diff's lines")
	s.Quiet()
	if _, ok := s.Shows("gone2() leaks"); ok {
		t.Errorf("a second click doesn't fold the threads:\n%s", s.Text())
	}
}

// The unfolded threads off the diff's lines, scrolled, come back where they were after another tab was in front.
func TestDiffKeepsTheScrollOfThreadsNotOnItsLines(t *testing.T) {
	r := gittest.New(t)
	r.Write(map[string]string{"a.go": "package p\n\nfunc keep() {}\n", "c.go": "package p\n"})
	r.Commit("Ada", "base")
	r.Write(map[string]string{"a.go": "package p\n\nfunc keep() {}\n\nfunc kept() {}\n"})
	var threads [][4]string
	for i := 2; i <= 21; i++ {
		threads = append(threads, [4]string{"c.go", fmt.Sprint(i), fmt.Sprintf("func gone%d() {}", i), fmt.Sprintf("gone%d() leaks", i)})
	}
	s := apptest.ThreadsScene(t, apptest.Options{WorkDir: r.Dir}, threads...)
	s.Run("diff.open", registry.Args{"root": r.Dir})
	s.Idle()
	s.Advance(time.Second) // past a loading face's least time, if the status read was slow enough to show it
	s.WaitFor("20 open threads not on the diff's lines")
	s.ClickText("20 open threads not on the diff's lines")
	s.Quiet()
	list := s.FindRole(render.RoleList, "Threads not on the diff's lines")
	if list == nil {
		t.Fatalf("no list of threads off the diff's lines:\n%s", s.Text())
	}
	at := apptest.Centre(list.Bounds)
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: at})
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerScroll, Pos: at, Scroll: render.Point{Y: 200}})
	s.Frames(3)
	scrolled := s.UI().Scroll(ui.ID(list.ID)).Y
	if scrolled <= 0 {
		t.Fatal("the wheel didn't scroll the threads")
	}

	s.Run("editor.open", registry.Args{"path": "c.go"})
	s.Frames(3)
	if s.FindRole(render.RoleList, "Threads not on the diff's lines") != nil {
		t.Fatal("the threads still show with the file's tab in front")
	}
	var diff layout.ViewRef
	for _, v := range s.Host().Layout().All() {
		if v.ID == kit.DiffView {
			diff = v
		}
	}
	s.Host().Layout().Show(diff)
	s.Frames(3)
	list = s.FindRole(render.RoleList, "Threads not on the diff's lines")
	if list == nil {
		t.Fatalf("the diff's tab didn't come back:\n%s", s.Text())
	}
	if got := s.UI().Scroll(ui.ID(list.ID)).Y; got != scrolled {
		t.Errorf("back in front, the threads are scrolled to %v, want %v where they were", got, scrolled)
	}
}
