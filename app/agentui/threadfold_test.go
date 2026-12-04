package agentui_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
)

// A thread resolved where its card shows in a presentation's margin (a markdown preview) folds shut, from the card's height down to its
// one line, on the motion spring.
func TestResolvedThreadFoldsShut(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "notes.md"), []byte("# Notes\n\nTwo is here.\n\nThree is here.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := apptest.ThreadsScene(t, apptest.Options{WorkDir: dir}, [4]string{"notes.md", "3", "Two is here.", "Is two right?"})
	o := s.UI().Options()
	o.ReducedMotion = false
	s.UI().SetOptions(o)
	s.Run("editor.open", registry.Args{"path": "notes.md"})
	s.Run("editor.presenter.open", registry.Args{"name": "markdown"})
	s.Quiet()
	steps(s, 300*time.Millisecond)
	if s.Find("Show the thread") != nil || !s.Has("Is two right?") {
		t.Fatalf("the open thread isn't shown whole:\n%s", s.Text())
	}
	se, _ := s.Store().State().Session("notes")
	th := se.Snapshot().Threads[0]
	th.Status = core.ThreadResolved
	s.Apply(core.ThreadUpdated{Session: "notes", Thread: th})
	s.Quiet()
	steps(s, 30*time.Millisecond)
	line := s.Find("Show the thread")
	if line == nil {
		t.Fatal("the resolved thread didn't fold to its line")
	}
	if h := line.Bounds.Dy(); h <= 40 {
		t.Errorf("30ms into the fold its line is %vpx tall, want still most of the card's height", h)
	}
	steps(s, 400*time.Millisecond)
	if h := s.Find("Show the thread").Bounds.Dy(); h != 32 {
		t.Errorf("settled, its line is %vpx tall, want 32", h)
	}
}
