package shell_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/text"
)

func navScene(t *testing.T, dir string) *apptest.Scene {
	t.Helper()
	s := apptest.New(t, apptest.Options{WorkDir: dir, Size: render.Point{X: 1200, Y: 800}})
	for _, id := range []core.SessionID{"pricing", "billing"} {
		if err := s.Store().Apply(core.SessionSynced{Session: core.SessionState{ID: id, Name: string(id), Kind: core.KindWork, Status: core.StatusQuiet}}); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func at(s *apptest.Scene, t *testing.T, what string, session core.SessionID, place string) {
	t.Helper()
	s.Quiet()
	got, _ := uireg.ShownPlace(s.Registry())
	if f := s.Store().Focus(); f != session || got != place {
		t.Errorf("%s: on %q with %q showing, want %q with %q", what, f, got, session, place)
	}
}

// windowDir is the directory the window is open on, as the window service says.
func windowDir(s *apptest.Scene) string {
	w, _ := kit.WindowOf(s.Registry())
	return w.Dir()
}

// The side buttons go back and forward through the sessions and Home's sections the window has shown, like a
// browser's.
func TestSideButtonsGoBackThroughSessionsAndHome(t *testing.T) {
	s := navScene(t, "")
	if err := s.Store().Apply(core.SessionFocused{ID: "pricing"}); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if err := s.Store().Apply(core.SessionFocused{ID: "billing"}); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	s.Run("settings.open", nil)
	at(s, t, "settings opened", "billing", "home/settings")

	s.Press("<X1Mouse>")
	at(s, t, "back once", "billing", "")
	s.Press("<X1Mouse>")
	at(s, t, "back twice", "pricing", "")
	s.Press("<X1Mouse>")
	at(s, t, "back at the start", "pricing", "")
	s.Press("<X2Mouse>")
	s.Press("<X2Mouse>")
	at(s, t, "forward twice", "billing", "home/settings")

	// Somewhere new after going back drops what was forward, and a session that's gone is passed over.
	s.Press("<X1Mouse>")
	s.Press("<X1Mouse>")
	s.Run("stats.open", nil)
	at(s, t, "stats opened", "pricing", "home/stats")
	s.Run("usage.open", nil)
	at(s, t, "usage opened", "pricing", "home/usage")
	s.Press("<X1Mouse>")
	at(s, t, "back to stats", "pricing", "home/stats")
	s.Press("<X2Mouse>")
	s.Press("<X2Mouse>")
	at(s, t, "nothing forward", "pricing", "home/usage")
	if err := s.Store().Apply(core.SessionFocused{ID: "billing"}); err != nil {
		t.Fatal(err)
	}
	at(s, t, "billing in front of Home", "billing", "")
	if err := s.Store().Apply(core.SessionArchived{ID: "billing", Archived: true}); err != nil {
		t.Fatal(err)
	}
	s.Press("<X1Mouse>")
	at(s, t, "past the archived session", "pricing", "home/usage")
}

// In the editor, back goes through the jumplist first, as CTRL-O does, then through the window's history.
func TestSideButtonsInTheEditorJumpFirst(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\ntwo\nthree\nfour\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := navScene(t, dir)
	if err := s.Store().Apply(core.SessionFocused{ID: "pricing"}); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if err := s.Store().Apply(core.SessionFocused{ID: "billing"}); err != nil {
		t.Fatal(err)
	}
	s.Run("editor.open", registry.Args{"path": "a.txt"})
	s.Frame()
	s.Run("editor.keys.send", registry.Args{"keys": "G", "noremap": true})
	s.Press("<X1Mouse>")
	if c := s.EditorWindow().Cursor; c != (text.Pos{}) {
		t.Errorf("back in the editor went to %+v, not the jump before", c)
	}
	at(s, t, "back through the jumplist", "billing", "")
	s.Press("<X1Mouse>")
	at(s, t, "back past the jumplist", "pricing", "")
}

// The side buttons go through the views put in front of the main area and the jumps made in them, in the order they
// were made, as an IDE's do: each file's tab, and each jump in it (G here, go to definition alike). A view focused in a
// dock isn't a stop.
func TestSideButtonsGoBackThroughViewsAndJumps(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"a.txt": "one\ntwo\nthree\nfour\n", "b.txt": "bee\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := navScene(t, dir)
	if err := s.Store().Apply(core.SessionFocused{ID: "pricing"}); err != nil {
		t.Fatal(err)
	}
	s.Run("editor.open", registry.Args{"path": "a.txt"})
	s.Frame()
	s.EditorKeys("G")
	s.Run("editor.open", registry.Args{"path": "b.txt"})
	s.Frame()
	s.Run("view.toggle", registry.Args{"id": kit.ExplorerView, "place": "dock", "edge": "left", "title": "Explorer"})
	s.Frame()

	in := func(what, file string, line int) {
		t.Helper()
		s.Quiet()
		w := s.EditorWindow()
		if filepath.Base(w.Path) != file || w.Cursor.Line != line {
			t.Errorf("%s: in %s at line %d, want %s at line %d", what, filepath.Base(w.Path), w.Cursor.Line, file, line)
		}
		if f := s.Host().Layout().Focus; f == nil || f.ID != kit.EditorView {
			t.Errorf("%s: %v has focus, not the editor", what, f)
		}
	}
	s.Press("<X1Mouse>")
	in("back past the Explorer to a.txt, where G left it", "a.txt", 3)
	s.Press("<X1Mouse>")
	in("back before the jump", "a.txt", 0)
	s.Press("<X2Mouse>")
	in("forward to the jump", "a.txt", 3)
	s.Press("<X2Mouse>")
	in("forward to b.txt", "b.txt", 0)

	// A jump after going back drops what was forward.
	s.Press("<X1Mouse>")
	s.Press("<X1Mouse>")
	s.EditorKeys("2G")
	s.Press("<X2Mouse>")
	in("nothing forward after a jump", "a.txt", 1)
	s.Press("<X1Mouse>")
	in("back from the new jump", "a.txt", 0)
}

// Back to a session in another directory opens the window there again, every plugin starting over, and then Home's
// section it showed.
func TestSideButtonsBackToAnotherDirectory(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	s := apptest.New(t, apptest.Options{WorkDir: a, Size: render.Point{X: 1200, Y: 800}})
	for id, dir := range map[core.SessionID]string{"pricing": a, "billing": b} {
		if err := s.Store().Apply(core.SessionSynced{Session: core.SessionState{ID: id, Name: string(id), Kind: core.KindWork, Status: core.StatusQuiet, Dir: dir}}); err != nil {
			t.Fatal(err)
		}
	}
	settle := func() { s.Moves() }
	if err := s.Store().Apply(core.SessionFocused{ID: "pricing"}); err != nil {
		t.Fatal(err)
	}
	settle()
	s.Run("stats.open", nil)
	at(s, t, "stats in pricing", "pricing", "home/stats")
	if err := s.Store().Apply(core.SessionFocused{ID: "billing"}); err != nil {
		t.Fatal(err)
	}
	settle()
	if windowDir(s) != b {
		t.Fatalf("the window didn't open again on billing's directory: %s", windowDir(s))
	}
	at(s, t, "billing", "billing", "")
	s.Press("<X1Mouse>")
	settle()
	if windowDir(s) != a {
		t.Errorf("back didn't open the window on pricing's directory: %s", windowDir(s))
	}
	at(s, t, "back to pricing", "pricing", "home/stats")
}

// A Lua plugin's Home section is listed in Home's column with its count, draws what its build returns, opens with
// home.open, and replaces a built-in of its name.
func TestLuaHomeSection(t *testing.T) {
	s := apptest.LuaScene(t, `
oriel.home.section{ name = "board", title = "Board", icon = "◆", order = 45, count = function() return 2 end,
  build = function(ctx) return oriel.ui.text("what's on the board") end }
oriel.home.section{ name = "perf", title = "Load", group = "oriel", build = function() return oriel.ui.text("the plugin's load") end }
`)
	s.Press("<D-0>")
	s.Frame()
	s.Click(apptest.Centre(s.HomeSection("Board").Bounds), 0)
	s.Until("the board", func() bool { return s.Has("what's on the board") })
	if !s.Shown("board") {
		t.Error("the board isn't Home's section showing")
	}
	s.Run("perf.open", nil)
	s.Until("the plugin's Performance", func() bool { return s.Has("the plugin's load") })
	if s.Find("Performance") != nil {
		t.Error("the plugin's section didn't replace the built-in of its name")
	}
}

// Home gives way to what's put in front: a view shown from the sidebar or a command, or a file opened, puts Home
// away. A view already open behind Home is revealed, not toggled away.
func TestHomeGivesWayToViews(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := navScene(t, dir)
	shown := func() string { p, _ := uireg.ShownPlace(s.Registry()); return p }
	explorer := registry.Args{"id": kit.ExplorerView, "place": "dock", "edge": "left", "title": "Explorer"}

	s.Run("settings.open", nil)
	s.Frame()
	s.Run("view.toggle", explorer)
	s.Frame()
	if p := shown(); p != "" {
		t.Errorf("%s stayed over the Explorer", p)
	}
	if !kit.Showing(s.Host(), kit.ExplorerView, "") {
		t.Error("the Explorer didn't open")
	}

	s.Run("stats.open", nil)
	s.Frame()
	s.Run("view.toggle", explorer)
	s.Frame()
	if p := shown(); p != "" || !kit.Showing(s.Host(), kit.ExplorerView, "") {
		t.Errorf("the Explorer open behind %q was toggled away, or Home stayed", p)
	}

	s.Run("settings.open", nil)
	s.Frame()
	s.Run("editor.open", registry.Args{"path": "a.txt"})
	s.Frame()
	if p := shown(); p != "" {
		t.Errorf("%s stayed over the file opened", p)
	}
}
