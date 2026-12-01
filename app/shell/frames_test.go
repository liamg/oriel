package shell_test

import (
	"strings"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/apptest/rig"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/registry/uireg"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/host"
	"github.com/liamg/oriel/internal/isolate"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui"
)

// navigatorShown says whether the session's navigator is in the window, wide or folded to its strip.
func navigatorShown(s *apptest.Scene) bool { return s.Find("Navigator") != nil }

// Each start-screen button opens what it opens on Home, which has no slot for the navigator.
func TestHomeHasNoNavigator(t *testing.T) {
	scene := func(t *testing.T) *apptest.Scene {
		w, err := host.New(host.Options{Home: t.TempDir(), Providers: &agent.Providers{}, Exec: rig.NopExec{}, Load: rig.SteadyLoad, HTTP: isolate.Net(t)})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = w.Close() })
		s := apptest.New(t, apptest.Options{Config: func(cfg *apptest.Config) { cfg.Host, cfg.Store = w, w.Store() }})
		s.Frame()
		return s
	}
	entries := uireg.StartEntries(scene(t).Registry())
	if len(entries) < 4 {
		t.Fatalf("only %d start entries", len(entries))
	}
	for _, e := range entries {
		t.Run(e.Name, func(t *testing.T) {
			s := scene(t)
			if e.Unlisted {
				s.Run(e.Command, e.Args)
			} else {
				s.Click(apptest.Centre(s.StartCard(e.Title).Bounds), 0)
			}
			for range 4 {
				s.Frame()
			}
			if navigatorShown(s) {
				t.Errorf("%s opened from the start view shows the navigator", e.Title)
			}
		})
	}
}

// A window on a directory is a workspace: it has the navigator and the status line.
func TestWorkspaceHasNavigator(t *testing.T) {
	s := apptest.New(t, apptest.Options{WorkDir: t.TempDir()})
	s.Frame()
	s.Frame()
	if !navigatorShown(s) {
		t.Error("no navigator on a directory")
	}
	s.Run("settings.open", nil)
	s.Frame()
	s.Frame()
	if navigatorShown(s) {
		t.Error("Home in front of the workspace has the session's navigator")
	}
	s.Run("home.close", nil)
	s.Frame()
	s.Frame()
	if !navigatorShown(s) {
		t.Error("putting Home away didn't bring the navigator back")
	}
}

// The window is Home until a session is running, a workspace while one is, and Home again once the last one ends.
func TestFrameFollowsSessions(t *testing.T) {
	s := apptest.New(t, apptest.Options{})
	s.Frame()
	if navigatorShown(s) || s.Find("Start") == nil {
		t.Fatal("the window doesn't start on Home")
	}
	if err := s.Store().Apply(core.SessionSynced{Session: core.SessionState{ID: "w", Name: "w", Kind: core.KindWork}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Store().Apply(core.SessionFocused{ID: "w"}); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	s.Frame()
	if !navigatorShown(s) {
		t.Error("a running session has no navigator")
	}
	if err := s.Store().Apply(core.SessionArchived{ID: "w", Archived: true}); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	s.Frame()
	if navigatorShown(s) {
		t.Error("the navigator outlived the last session")
	}
	if s.Find("Start") == nil {
		t.Error("the window isn't back on Home")
	}
}

// A frame is a contribution: a plugin's frame whose When holds comes before the built-ins.
func TestFrameContribution(t *testing.T) {
	s := apptest.New(t, apptest.Options{})
	s.Registry().View("test.bare", uireg.ViewFunc(func(uireg.ViewCtx) ui.Node { return ui.TextNode("bare frame") }))
	d := s.Registry().Contribute(uireg.Frame{ID: "test.bare", Order: -1, When: func(uireg.Window) bool { return true },
		Regions: []uireg.Region{{View: "test.bare", Area: uireg.AreaMain}}})
	s.Frame()
	if !strings.Contains(s.Text(), "bare frame") || s.Find("Start") != nil {
		t.Errorf("the plugin's frame isn't the window:\n%s", s.Text())
	}
	d.Dispose()
	s.Frame()
	if s.Find("Start") == nil {
		t.Error("Home didn't come back when the frame went")
	}
}

// Home has the status line's global segments (the update chip, the error counts, any segment marked
// uireg.GlobalView) and none of a session's; a workspace has both.
func TestHomeShowsGlobalStatus(t *testing.T) {
	r := rig.NewReleases(t)
	s := apptest.New(t, apptest.Options{Config: apptest.Releasing(r)})
	s.Registry().View(kit.StatusLeft+"98-bound", uireg.ViewFunc(func(uireg.ViewCtx) ui.Node { return ui.TextNode("SESSION ONLY") }))
	s.Registry().View(kit.StatusLeft+"99-global", uireg.GlobalView{View: uireg.ViewFunc(func(uireg.ViewCtx) ui.Node { return ui.TextNode("EVERYWHERE") })})
	if err := s.Registry().Options().Set("updates.mode", registry.LayerUser, registry.At{}, "automatic"); err != nil {
		t.Fatal(err)
	}
	r.Publish("1.1.0", "")
	s.CheckUpdates()
	s.Until("the install", func() bool { return s.Registry().Available("update.restart", nil) })
	s.Host().Notify(core.Notice{ID: "test.broke", Severity: core.SevError, Text: "it broke"})
	s.Frame()
	s.Frame()
	if navigatorShown(s) {
		t.Fatal("Home has the navigator")
	}
	text := s.Text()
	for _, want := range []string{"update ready · restart", "EVERYWHERE"} {
		if !strings.Contains(text, want) {
			t.Errorf("Home's status line lacks %q:\n%s", want, text)
		}
	}
	if s.Find("1 errors") == nil {
		t.Errorf("Home's status line has no error count:\n%s", text)
	}
	if strings.Contains(text, "SESSION ONLY") {
		t.Error("a session's segment shows on Home")
	}
	if err := s.Store().Apply(core.SessionSynced{Session: core.SessionState{ID: "w", Name: "w", Kind: core.KindWork}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Store().Apply(core.SessionFocused{ID: "w"}); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	s.Frame()
	if text := s.Text(); !strings.Contains(text, "SESSION ONLY") || !strings.Contains(text, "EVERYWHERE") {
		t.Errorf("the workspace's status line:\n%s", text)
	}
}

// :Log, a docked view in a workspace, opens over Home in a floating window, and closes with the window's ✕ or Escape.
func TestDockedViewsFloatOverHome(t *testing.T) {
	for _, tt := range []struct{ command, id, page, close string }{
		{"log.open", "log", "Log", "click"}, {"log.open", "log", "Log", "Escape"},
	} {
		t.Run(tt.id+" "+tt.close, func(t *testing.T) {
			s := apptest.New(t, apptest.Options{})
			s.Frame()
			s.Run(tt.command, nil)
			s.Frame()
			s.Frame()
			if s.Find(tt.page+" window") == nil || !s.Showing(tt.id) {
				t.Fatalf("%s didn't open in a window over Home:\n%s", tt.command, s.Text())
			}
			if navigatorShown(s) {
				t.Error("the window brought the navigator")
			}
			if tt.close == "Escape" {
				s.Press("<Esc>") // as the window takes it: the view's keymaps, then what has focus
			} else {
				s.Click(apptest.Centre(s.Within(tt.page+" window", "Close").Bounds), 0)
			}
			s.Frame()
			s.Frame()
			if s.Find(tt.page+" window") != nil || s.Showing(tt.id) {
				t.Errorf("%s left %s open", tt.close, tt.id)
			}
			if s.Find("Start") == nil {
				t.Error("the start view didn't come back")
			}
		})
	}
}

// Nothing covers the title bar: each of Home's sections opens under it, beside Home's column, over a session as on
// a window with none, and the session tabs and Home's tab stay in view.
func TestHomeSectionsSitUnderTheTitleBar(t *testing.T) {
	for _, dir := range []string{"", t.TempDir()} {
		s := apptest.New(t, apptest.Options{WorkDir: dir})
		s.Frame()
		sections := uireg.HomeSections(s.Registry())
		if len(sections) < 10 {
			t.Fatalf("only %d sections", len(sections))
		}
		for _, sec := range sections {
			s.Run("home.open", registry.Args{"section": sec.Name})
			for range 3 {
				s.Frame()
			}
			if !s.Shown(sec.Name) {
				t.Fatalf("home.open didn't show %s", sec.Name)
			}
			body := s.Find(sec.Title + " section")
			if body == nil {
				t.Fatalf("no %s section drawn", sec.Name)
			}
			if body.Bounds.Min.Y < kit.TitleH || body.Bounds.Min.X < 200 {
				t.Errorf("%s's section at %v is over the title bar or Home's column", sec.Name, body.Bounds)
			}
			if n := s.FindRole(render.RoleTab, "Home"); n == nil || !n.Selected {
				t.Errorf("%s: Home's tab isn't in view and in front", sec.Name)
			}
		}
	}
}
