package shell_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
)

// A view's companion sits beside it in a window with room and folds into its group as a tab without; ⌘\ flips it and
// keeps it flipped as the window changes; layout.companion pins where it goes.
func TestTheCompanionFitsTheRoom(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"a.go", "b.go"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("package a\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := apptest.New(t, apptest.Options{WorkDir: dir, Size: render.Point{X: 1600, Y: 900}})
	s.Run("editor.open", registry.Args{"path": filepath.Join(dir, "a.go")})
	s.Run("view.open", registry.Args{"id": kit.TerminalView, "place": "companion", "title": "Terminal"})
	s.Frame()
	beside := func() bool { return strings.Contains(s.Host().Layout().Dump(), "split h") }
	if !beside() {
		t.Fatalf("with room, the companion isn't beside the editor:\n%s", s.Host().Layout().Dump())
	}
	s.Resize(render.Point{X: 1000, Y: 900})
	s.Frame()
	if beside() {
		t.Errorf("without room, the companion is still beside the editor:\n%s", s.Host().Layout().Dump())
	}
	s.Press("<D-Bslash>")
	s.Frame()
	if !beside() {
		t.Errorf("⌘\\ didn't put it beside:\n%s", s.Host().Layout().Dump())
	}
	s.Resize(render.Point{X: 980, Y: 900})
	s.Frame()
	if !beside() {
		t.Errorf("flipped by hand, the room folded it again:\n%s", s.Host().Layout().Dump())
	}
	s.Press("<D-Bslash>")
	s.Frame()
	if beside() {
		t.Errorf("⌘\\ again didn't fold it:\n%s", s.Host().Layout().Dump())
	}

	p := apptest.New(t, apptest.Options{WorkDir: dir, Size: render.Point{X: 1600, Y: 900}})
	if err := p.Registry().Options().Set("layout.companion", registry.LayerUser, registry.At{}, "tabs"); err != nil {
		t.Fatal(err)
	}
	p.Run("editor.open", registry.Args{"path": filepath.Join(dir, "b.go")})
	p.Run("view.open", registry.Args{"id": kit.TerminalView, "place": "companion", "title": "Terminal"})
	p.Frame()
	if strings.Contains(p.Host().Layout().Dump(), "split h") {
		t.Errorf("layout.companion = tabs, with room, put it beside:\n%s", p.Host().Layout().Dump())
	}
}
