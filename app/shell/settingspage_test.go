package shell_test

import (
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
)

func TestOmniboxOverSettings(t *testing.T) {
	s := settingsAt(t, "")
	s.Run("omnibox.open", nil)
	s.Frame()
	s.Frame()
	if m := s.UI().KeyMode(); m != "input" {
		t.Fatalf("with the omnibox over settings, keys go to %q, not the omnibox's input", m)
	}
	if !omniOpen(s) {
		t.Fatal("the omnibox isn't on screen")
	}
	s.Type("Esc")
	if omniOpen(s) {
		t.Error("Escape didn't close the omnibox")
	}
	s.Run("omnibox.open", nil)
	s.Frame()
	s.Click(render.Point{X: 8, Y: s.Size().Y - 8}, 0)
	if omniOpen(s) {
		t.Error("a click outside didn't close the omnibox")
	}
}

// settingsAt is the settings page searched for query, drawn.
func settingsAt(t *testing.T, query string) *apptest.Scene {
	s := apptest.New(t, apptest.Options{WorkDir: t.TempDir()})
	s.Run("settings.open", registry.Args{"query": query})
	s.Frame()
	s.Frame()
	return s
}

// omniOpen says the omnibox is open: its region is on screen once a frame is drawn.
func omniOpen(s *apptest.Scene) bool { s.Frame(); return s.Find("Search everything") != nil }
