package shell_test

import (
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui"
)

// tabSelected says the title bar's tab named name is the one in front.
func tabSelected(s *apptest.Scene, name string) bool {
	n := s.FindRole(render.RoleTab, name)
	return n != nil && n.Selected
}

// Home is a place, first in the title bar: ⌘0 or its tab brings it to the front of the sessions, where its column
// lists its sections and the one chosen fills the rest, and the session's tab takes you back to it as you left it.
func TestHomeIsAPlaceInFrontOfTheSessions(t *testing.T) {
	s := apptest.New(t, apptest.Options{})
	s.Registry().Contribute(uireg.HomeSection{Name: "reviews", Title: "Reviews", Icon: "pullrequest", Order: 10,
		Count: func() (int, string) { return 3, "" },
		Build: func(c *ui.Ctx, _ uireg.ViewCtx) { c.Text("t", "the reviews section", ui.TextStyle{}) }})
	for _, ev := range []core.Event{
		core.SessionSynced{Session: core.SessionState{ID: "w", Name: "pricing-rounding", Kind: core.KindWork}},
		core.SessionFocused{ID: "w"},
	} {
		if err := s.Store().Apply(ev); err != nil {
			t.Fatal(err)
		}
	}
	s.Frame()
	s.Frame()
	if !tabSelected(s, "pricing-rounding") || tabSelected(s, "Home") {
		t.Fatal("the session isn't in front")
	}

	s.Press("<D-0>")
	s.Frame()
	if !tabSelected(s, "Home") || tabSelected(s, "pricing-rounding") || !s.Store().State().Home {
		t.Fatal("⌘0 didn't bring Home to the front")
	}
	if s.Find("Now") == nil || s.Find("Reviews") == nil {
		t.Errorf("Home's column lacks its sections:\n%s", s.Text())
	}
	if s.Store().State().Focus != "w" {
		t.Error("Home in front lost the session in front behind it")
	}

	s.ClickNode("Reviews")
	s.Until("the reviews section", func() bool { return s.Has("the reviews section") })
	s.Run("home.open", registry.Args{"section": "now"})
	s.Frame()
	if s.Has("the reviews section") {
		t.Error("home.open {section = now} left Reviews showing")
	}

	s.Click(apptest.Centre(s.NodeRole(render.RoleTab, "pricing-rounding").Bounds), 0)
	s.Frame()
	if !tabSelected(s, "pricing-rounding") || s.Store().State().Home {
		t.Error("the session's tab didn't take the window back to it")
	}
	s.Click(apptest.Centre(s.NodeRole(render.RoleTab, "Home").Bounds), 0)
	s.Frame()
	if !s.Store().State().Home {
		t.Error("Home's tab didn't bring it to the front")
	}
	s.Run("nav.back", nil)
	s.Frame()
	if s.Store().State().Home {
		t.Error("back from Home didn't go to the session")
	}
}

// With no session in front, Home is all the window shows: its tab is the one in front, on Now.
func TestHomeIsTheWindowWithNoSession(t *testing.T) {
	s := apptest.New(t, apptest.Options{})
	s.Frame()
	if !tabSelected(s, "Home") || s.Find("Now") == nil {
		t.Fatalf("the window doesn't open on Home's Now:\n%s", s.Text())
	}
}

// A view opened in the session's layout while Home is in front puts Home away: what's opened is to be seen.
func TestOpeningAViewLeavesHome(t *testing.T) {
	s := apptest.New(t, apptest.Options{WorkDir: t.TempDir()})
	s.Frame()
	s.Run("home.open", nil)
	s.Frame()
	if !s.Store().State().Home {
		t.Fatal("Home didn't come to the front")
	}
	s.Run("log.open", nil)
	s.Frame()
	if s.Store().State().Home || !s.Showing("log") {
		t.Error("the log opened behind Home")
	}
}

// Escape on Home, that nothing in its section takes, goes back to the session behind it.
func TestEscapeOnHomeGoesBack(t *testing.T) {
	s := apptest.New(t, apptest.Options{WorkDir: t.TempDir()})
	s.Frame()
	s.Run("home.open", nil)
	s.Frame()
	s.Frame()
	s.Press("<Esc>")
	s.Frame()
	if s.Store().State().Home {
		t.Error("Escape left Home in front")
	}
}
