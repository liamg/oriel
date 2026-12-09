package app_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/apptest/rig"
	appsessions "github.com/liamg/oriel/app/sessions"

	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
)

// A kind from Lua is a kind like the built-ins: the launcher offers it after them, the host starts it, its prepare
// fills in the spec first, and its label, chips and capabilities are what the app asks of it.
func TestLuaSessionKind(t *testing.T) {
	lw := rig.NewHost(t)
	s := apptest.New(t, apptest.Options{Config: apptest.Connect(lw.W)})
	s.SetNow(time.Now())
	s.Lua(`L.session.kind{ name = "incident", title = "Incident", launcher = true, order = 70, can = { "ships" },
		label = function(se) return "incident · " .. se.name end,
		chips = function(se) return { "P1", { text = "pager", help = "agent/sessions" } } end,
		prepare = function(spec) return { title = "pager: " .. spec.prompt } end }`)
	var got []string
	for _, k := range appsessions.LauncherKinds(registry.Kinds(s.Registry()), "") {
		got = append(got, string(k.Kind))
	}
	if strings.Join(got, " ") != "work plan review incident" {
		t.Errorf("the launcher's kinds = %v", got)
	}
	if !registry.Can(s.Registry(), "incident", core.Ships) || registry.Can(s.Registry(), "incident", core.AddProjects) {
		t.Error("the kind's capabilities")
	}
	done := make(chan error, 1)
	var id core.SessionID
	go func() {
		var err error
		ss, _ := registry.SessionsOf(s.Registry())
		id, err = ss.Start(context.Background(), registry.Args{"kind": "incident", "prompt": "api down", "repos": []string{lw.Repo},
			"background": true})
		done <- err
	}()
	s.Until("the incident session", func() bool {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
			return true
		default:
			return false
		}
	})
	sess, ok := s.Store().Session(id)
	if !ok {
		t.Fatal("no session")
	}
	se := sess.Snapshot()
	if se.Kind != "incident" || se.Name != "pager: api down" || len(se.Projects) != 1 {
		t.Errorf("session = %+v", se)
	}
	if l := registry.Label(s.Registry(), se); l != "incident · pager: api down" {
		t.Errorf("label = %q", l)
	}
	if c := registry.Chips(s.Registry(), se); len(c) != 2 || c[0].Text != "P1" || c[1].Text != "pager" || c[1].Help != "agent/sessions" {
		t.Errorf("chips = %+v", c)
	}
}

// A kind's layout from Lua may be a function of the session: it lays out by the session's state.
func TestLuaSessionKindLayoutFunction(t *testing.T) {
	s := apptest.New(t, apptest.Options{})
	s.Lua(`L.session.kind{ name = "drill", layout = function(se)
		if se.name == "live" then return { main = { { command = "diff.open" } }, drawer_open = true } end
		return { main = { { command = "view.open", args = { id = "request" } } } } end }`)
	k, ok := registry.KindOf(s.Registry(), "drill")
	if !ok {
		t.Fatal("no drill kind")
	}
	if l := k.LayoutFor(core.SessionState{Kind: "drill", Name: "live"}); len(l.Main) != 1 || l.Main[0].Command != "diff.open" || !l.DrawerOpen {
		t.Errorf("live's layout = %+v", l)
	}
	if l := k.LayoutFor(core.SessionState{Kind: "drill", Name: "practice"}); len(l.Main) != 1 || l.Main[0].Command != "view.open" ||
		l.Main[0].Args["id"] != "request" || l.DrawerOpen {
		t.Errorf("practice's layout = %+v", l)
	}
}

// A direct session can't take more projects or be deleted, and a review's isn't its own to ship: what the window
// offers follows its kind's capabilities.
func TestCapabilitiesGateCommands(t *testing.T) {
	lw := rig.NewHost(t)
	s := apptest.New(t, apptest.Options{Config: apptest.Connect(lw.W)})
	for kind, want := range map[core.Kind]bool{core.KindWork: true, core.KindDirect: false, core.KindReview: true} {
		se := core.SessionState{ID: core.SessionID("s-" + kind), Kind: kind, Status: core.StatusQuiet}
		if err := s.Store().Apply(core.SessionSynced{Session: se}); err != nil {
			t.Fatal(err)
		}
		if err := s.Store().Apply(core.SessionFocused{ID: se.ID}); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		if got := s.Registry().Available("project.add", nil); got != want {
			t.Errorf("project.add on a %s session: %v", kind, got)
		}
		if got := s.Registry().Available("review.ai.fix", nil); got != (kind != core.KindReview) {
			t.Errorf("review.ai.fix on a %s session: %v", kind, got)
		}
	}
}

// oriel.session.done says when a session looks finished: why, or nil for not.
func TestLuaSessionDone(t *testing.T) {
	s := apptest.New(t, apptest.Options{})
	s.Lua(`L.session.done("incident", function(se) if se.name == "pager" then return "The page is resolved." end end)`)
	if why := registry.DoneReason(s.Registry(), core.SessionState{Name: "pager"}); why != "The page is resolved." {
		t.Errorf("done = %q", why)
	}
	if why := registry.DoneReason(s.Registry(), core.SessionState{Name: "other"}); why != "" {
		t.Errorf("another session's done = %q", why)
	}
}

// A contribution's spec table, { name, run = fn }, is its canonical shape (docs/api.md), so the bindings that take
// (name, fn) take one too; a call that gives neither a name nor a function raises.
func TestLuaPositionalContributionsTakeASpecTable(t *testing.T) {
	s := apptest.New(t, apptest.Options{})
	for _, line := range []string{
		`L.session.done{ name = "incident", run = function(se) return "The page is resolved." end }`,
		`L.session.unsaved{ name = "notes", run = function(se) return "Your notes aren't saved." end }`,
		`L.session.chips{ name = "pager", run = function(se) return { "P1" } end }`,
		`L.status.rule{ name = "red", run = function(sess) return "error" end }`,
		`L.decorations.provider{ name = "todo", run = function() return {} end }`,
		`L.view.override{ id = "my.panel", run = function() return L.ui.text("mine") end }`,
	} {
		s.Lua(line)
	}
	se := core.SessionState{Name: "pager"}
	if why := registry.DoneReason(s.Registry(), se); why != "The page is resolved." {
		t.Errorf("done = %q", why)
	}
	if what := registry.UnsavedReasons(s.Registry(), se); len(what) != 1 || what[0] != "Your notes aren't saved." {
		t.Errorf("unsaved = %q", what)
	}
	if chips := registry.Chips(s.Registry(), se); len(chips) != 1 || chips[0].Text != "P1" {
		t.Errorf("chips = %+v", chips)
	}
	if rules := s.Registry().Contributions("status.rule"); len(rules) != 1 || rules[0].(registry.StatusRule).Name != "red" {
		t.Errorf("status rules = %+v", rules)
	}
	for _, line := range []string{
		`L.session.done{ name = "x" }`,
		`L.session.done{ run = function() end }`,
		`L.status.rule(7, function() end)`,
		`L.decorations.provider("todo")`,
		`L.view.override{ id = "x" }`,
	} {
		if err := s.LuaErr(line); err == "" {
			t.Errorf("%s: no error", line)
		}
	}
}

// oriel.session.keep keeps a value for a session, which oriel.session.kept reads back after the Lua's reloaded;
// nil forgets it.
func TestLuaSessionKeep(t *testing.T) {
	s := apptest.New(t, apptest.Options{})
	s.Lua(`L.session.keep("s1", "myplugin.view", { tab = "notes", n = 2 })`)
	s.ReloadLua()
	if out := s.Lua(`L.session.kept("s1", "myplugin.view").tab .. L.session.kept("s1", "myplugin.view").n`); len(out) != 1 || out[0] != "notes2" {
		t.Errorf("kept = %v", out)
	}
	if out := s.Lua(`L.session.kept("s2", "myplugin.view")`); len(out) != 1 || out[0] != nil {
		t.Errorf("another session's = %v", out)
	}
	s.Lua(`L.session.keep("s1", "myplugin.view", nil)`)
	if out := s.Lua(`L.session.kept("s1", "myplugin.view")`); len(out) != 1 || out[0] != nil {
		t.Errorf("forgotten = %v", out)
	}
}

// oriel.session.current is the session in front, with its projects; nil with none in front.
func TestLuaSessionCurrent(t *testing.T) {
	s := apptest.New(t, apptest.Options{})
	if out := s.Lua(`L.session.current()`); len(out) != 1 || out[0] != nil {
		t.Errorf("with none in front = %v", out)
	}
	se := core.SessionState{ID: "w", Name: "tilt", Kind: core.KindWork, Dir: "/ws", Projects: []core.Project{
		{Name: "api", Dir: "/ws/repos/api", Branch: "b", Primary: true}, {Name: "web", Dir: "/ws/repos/web", Branch: "b"}}}
	s.Apply(core.SessionSynced{Session: se}, core.SessionFocused{ID: se.ID})
	out := s.Lua(`(function() local se = L.session.current()
		local ps = {}
		for _, p in ipairs(se.projects) do ps[#ps+1] = p.name .. "=" .. p.dir .. (p.primary and "*" or "") end
		return se.id .. " " .. se.dir .. " " .. table.concat(ps, ",") end)()`)
	if want := "w /ws api=/ws/repos/api*,web=/ws/repos/web"; len(out) != 1 || out[0] != want {
		t.Errorf("current = %v, want %q", out, want)
	}
}
