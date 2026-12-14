package navigator_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/apptest/rig"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui/layout"
)

// wide is a window wide enough that the navigator starts wide.
var wide = apptest.MockupSize

// headings are the navigator's section headings, top to bottom: the items of its outline that fold.
func headings(s *apptest.Scene) []string {
	var out []string
	var walk func(n *render.AccessNode, in bool)
	walk = func(n *render.AccessNode, in bool) {
		in = in || n.Name == "Sections"
		if in && n.Role == render.RoleTreeItem && n.Expanded != nil && n.Name != "" && !strings.Contains(n.Name, ".") {
			if n.Name == "Requests" || n.Name == "Repos" || n.Name == "Workspace" || n.Name == "Docs" || n.Name == "Saves" {
				out = append(out, n.Name)
			}
		}
		for _, k := range n.Children {
			walk(k, in)
		}
	}
	walk(s.Access(), false)
	return out
}

// A session's navigator is its sections under its tools: a work session's Requests then Repos, and its tools Search,
// Tests, Debug, Git, Pull requests and Workspace; a plan's Docs comes first; a review has Search and Workspace alone of
// the tools.
func TestTheNavigatorIsTheSessionsSectionsAndTools(t *testing.T) {
	s := apptest.SessionScene(t, core.KindWork, apptest.SidebarProjects(t), wide)
	s.Frame()
	if got := headings(s); strings.Join(got, " ") != "Requests Repos" {
		t.Errorf("a work session's sections are %q", got)
	}
	for _, tool := range []string{"Outline", "Search", "Tests", "Debug", "Git", "Pull requests", "Workspace"} {
		if s.Within("Tools", tool) == nil {
			t.Errorf("no %s in the navigator's head", tool)
		}
	}
	se, _ := s.Store().State().Session("eng-2310")
	st := se.Snapshot()
	st.StartWork = true // planning
	if err := s.Store().Apply(core.SessionSynced{Session: st}); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if got := headings(s); len(got) == 0 || got[0] != "Docs" {
		t.Errorf("a plan's sections are %q, Docs not first", got)
	}
	review := core.SessionState{Kind: core.KindReview, ID: "r"}
	for _, tool := range uireg.NavTools(s.Registry(), review) {
		if tool.Name != "search" && tool.Name != "workspace" {
			t.Errorf("%s is a tool in a review", tool.Name)
		}
	}
}

// A section's heading folds it and opens it; a view opened docked on the left unfolds its section (⌘⇧R, Requests),
// and its key again leaves it open.
func TestSectionsFoldAndOpen(t *testing.T) {
	s := apptest.SessionScene(t, core.KindWork, apptest.SidebarProjects(t), wide)
	s.Frame()
	if !s.Showing(kit.RequestsView) {
		t.Fatal("Requests isn't open in the navigator")
	}
	s.Click(apptest.Centre(s.Within("Navigator", "Requests").Bounds), 0)
	s.Frame()
	if s.Showing(kit.RequestsView) || s.Has("search requests…") {
		t.Error("a click on Requests' heading didn't fold it")
	}
	s.Press("<D-R>")
	s.Frame()
	if !s.Showing(kit.RequestsView) || !s.Has("⌕ search requests…") {
		t.Error("⌘⇧R didn't unfold Requests")
	}
	if v := s.Host().Layout().Docks[layout.Left].Leaf.Tabs; len(v) != 0 {
		t.Errorf("the layout docked %v: the navigator shows what opens on the left", v)
	}
	s.Press("<D-R>")
	s.Frame()
	if !s.Showing(kit.RequestsView) {
		t.Error("⌘⇧R again folded Requests: a section's key opens it")
	}
}

// A tool takes the column over, and ‹ goes back to the outline; ⌘⇧F is Search's. A view a plugin opens docked on the
// left is a tool of its own.
func TestAToolTakesTheColumn(t *testing.T) {
	s := apptest.SessionScene(t, core.KindWork, apptest.SidebarProjects(t), wide)
	s.Frame()
	s.Click(apptest.Centre(s.Within("Tools", "Search").Bounds), 0)
	s.Frame()
	if !s.Showing(kit.SearchView) || s.Has("search requests…") {
		t.Fatal("Search didn't take the navigator's column")
	}
	s.Click(apptest.Centre(s.Node("Back to the outline").Bounds), 0)
	s.Frame()
	if s.Showing(kit.SearchView) || !s.Has("⌕ search requests…") {
		t.Error("‹ didn't go back to the outline")
	}
	s.Press("<D-F>")
	s.Frame()
	if !s.Showing(kit.SearchView) {
		t.Error("⌘⇧F didn't show Search")
	}
	s.Run("view.open", registry.Args{"id": "problems", "place": "dock", "edge": "left", "title": "Problems"})
	s.Frame()
	if !s.Showing("problems") || !s.Has("PROBLEMS") {
		t.Errorf("a view docked on the left isn't a tool of the navigator:\n%s", s.Text())
	}
	if v := s.Host().Layout().Docks[layout.Left].Leaf.Tabs; len(v) != 0 {
		t.Errorf("the layout docked %v on the left", v)
	}
}

// Each repo has its node: its name, ⌃n and state line, a plugin's parts on it; the open one's files are under it. A
// click on another node, or ⌃n, opens it; a click on the open one folds its files.
func TestRepoNodes(t *testing.T) {
	s := apptest.SessionScene(t, core.KindWork, apptest.SidebarProjects(t), wide)
	s.Frame()
	for _, want := range []string{"admin-ui", "eng-2310", "↑2", "4 changed", "no PR", "api", "rate-limits", "#790", "CI failing", "web", "clean",
		"⌃1", "⌃2", "⌃3"} {
		if !s.Has(want) {
			t.Errorf("the repos lack %q:\n%s", want, s.Text())
		}
	}
	if !s.Showing(kit.ExplorerView) || apptest.OpenProject(s) != "admin-ui" {
		t.Fatalf("admin-ui's files aren't open under it (open %q)", apptest.OpenProject(s))
	}
	s.Press("<C-2>")
	s.Frame()
	if got := apptest.OpenProject(s); got != "api" {
		t.Errorf("⌃2 opened %q", got)
	}
	s.Click(apptest.Centre(s.Within("Navigator", "api").Bounds), 0)
	s.Frame()
	if se, _ := s.Store().State().Session("eng-2310"); !se.Snapshot().ProjectUI.Folded {
		t.Error("a click on the open repo didn't fold its files")
	}
	s.Click(apptest.Centre(s.Within("Navigator", "web").Bounds), 0)
	s.Frame()
	if got := apptest.OpenProject(s); got != "web" {
		t.Errorf("a click on web opened %q", got)
	}
}

// In a narrow window the navigator is a strip of its icons; resting the pointer on it shows the navigator over the
// content, moving nothing; » widens it, and « folds it again.
func TestTheNavigatorFolds(t *testing.T) {
	s := apptest.SessionScene(t, core.KindWork, apptest.SidebarProjects(t), apptest.SidebarSize)
	s.Frame()
	strip := s.Node("Navigator").Bounds
	if strip.Dx() > 50 || s.Find("Widen the navigator") == nil {
		t.Fatalf("in a %v window the navigator is %v wide, not its strip", apptest.SidebarSize, strip.Dx())
	}
	tab := s.FindRole(render.RoleTab, "ENG-2310 admin filters")
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: apptest.Centre(strip)})
	s.Frame()
	s.Frame()
	if !s.Has("⌕ search requests…") {
		t.Error("resting on the strip didn't show the navigator over the content")
	}
	if now := s.FindRole(render.RoleTab, "ENG-2310 admin filters"); tab == nil || now == nil || now.Bounds != tab.Bounds {
		t.Error("the navigator over the content moved what's under it")
	}
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: render.Point{X: 700, Y: 400}})
	s.Frame()
	s.Frame()
	if s.Has("⌕ search requests…") {
		t.Error("the navigator stayed over the content once the pointer left")
	}
	s.Click(apptest.Centre(s.Node("Widen the navigator").Bounds), 0)
	s.Frame()
	if s.Node("Navigator").Bounds.Dx() < 200 {
		t.Error("» didn't widen the navigator")
	}
	s.Click(apptest.Centre(s.Node("Fold the navigator to its icons").Bounds), 0)
	s.Frame()
	if s.Node("Navigator").Bounds.Dx() > 50 {
		t.Error("« didn't fold the navigator")
	}
}

// Ori is a button in the title bar: it opens and closes Ori's window, over whichever place is in front.
func TestOriInTheTitleBar(t *testing.T) {
	s := apptest.SessionScene(t, core.KindWork, apptest.SidebarProjects(t), wide)
	s.Frame()
	if s.Node("Ori") == nil {
		t.Fatal("no Ori in the title bar")
	}
}

// A plugin adds to the navigator as the built-ins do: a section, a tool showing a view, a tool running a command, and a
// part of each repo's state line.
func TestPluginsAddToTheNavigator(t *testing.T) {
	ps := apptest.SidebarProjects(t)
	s := apptest.SessionScene(t, core.KindWork, ps, wide)
	s.WriteConfig(map[string]string{"init.lua": `
oriel.navigator.section{ name = "saves", title = "Saves", icon = "◆", order = 15, build = function() return oriel.ui.text("a save of mine") end }
oriel.navigator.tool{ name = "board", title = "Board", icon = "◆", view = "problems" }
oriel.navigator.tool{ name = "deploys", title = "Deploys", icon = "◆", command = "view.open", args = { id = "problems", place = "tab", title = "Deploys" } }
oriel.repo.line{ name = "deploys", parts = function(project) return { { text = "deployed", style = "ok", dot = true } } end }
`})
	s.ReloadLua()
	s.Frame()
	s.Frame()
	if got := headings(s); strings.Join(got, " ") != "Requests Saves Repos" || !s.Has("a save of mine") {
		t.Errorf("the plugin's section isn't in the outline: %q\n%s", got, s.Text())
	}
	if s.Within("Tools", "Board") == nil {
		t.Error("the plugin's tool isn't in the head")
	}
	deploys := s.Within("Tools", "Deploys")
	if deploys == nil {
		t.Fatal("the plugin's command tool isn't in the head")
	}
	s.Click(apptest.Centre(deploys.Bounds), 0)
	s.Frame()
	tabbed := slices.ContainsFunc(s.Host().Layout().All(), func(v layout.ViewRef) bool { return v.ID == "problems" })
	if !tabbed || !s.Has("⌕ search requests…") {
		t.Errorf("the command tool didn't open its tab, leaving the outline in the column:\n%s", s.Host().Layout().Dump())
	}
	if !s.Has("deployed") {
		t.Error("the plugin's part isn't on the repos' state lines")
	}
}

// A file opened from the navigator's tree goes beside what's in front: with a work session's Changes, in its group.
func TestAFileFromTheNavigatorOpensBeside(t *testing.T) {
	s := apptest.SessionScene(t, core.KindWork, apptest.SidebarProjects(t), wide)
	s.Run("explorer.scope.set", registry.Args{"scope": "all"})
	s.SettleGit()
	s.ClickText("package.json")
	s.Frame()
	root := s.Host().Layout()
	var editor layout.ViewRef
	for _, v := range root.All() {
		if v.ID == kit.EditorView {
			editor = v
		}
	}
	if editor.ID == "" {
		t.Fatalf("package.json didn't open:\n%s", root.Dump())
	}
	w := root.Find(editor)
	if w == nil || !slices.ContainsFunc(w.Leaf.Tabs, func(v layout.ViewRef) bool { return v.ID == kit.DiffView }) {
		t.Errorf("package.json isn't beside the conversation, in Changes' group:\n%s", root.Dump())
	}
}

// The next repo's node sits right under the open one's last row of files, however few rows it shows: the open repo is
// no taller than what it draws.
func TestTheNextRepoFollowsTheOpenOnesFiles(t *testing.T) {
	s := apptest.SessionScene(t, core.KindWork, apptest.SidebarProjects(t), wide)
	s.SettleGit()
	s.Quiet()
	gap := func(when string) {
		t.Helper()
		var last *render.AccessNode
		for _, n := range s.Within("Navigator", "Files").Children {
			if n.Role == render.RoleTreeItem {
				last = n
			}
		}
		next := s.FindRole(render.RoleButton, "api")
		if last == nil || next == nil {
			t.Fatalf("%s: no rows of files, or no api node", when)
		}
		if d := next.Bounds.Min.Y - last.Bounds.Max.Y; d < 0 || d > 1 {
			t.Errorf("%s: api's node is %.1f px under admin-ui's last row of files (%q)", when, d, last.Name)
		}
	}
	gap("all the folders open")
	s.Click(apptest.Centre(s.Within("Files", "src ● 4").Bounds), 0)
	s.Quiet()
	if s.FindRole(render.RoleTreeItem, "FilterBar.tsx M") != nil {
		t.Fatal("a click on src didn't fold it")
	}
	gap("src folded")
}

// A session with no repos has its Workspace in place of Repos: the files of its own directory, which is no repo. Once a
// repo is added, Repos is back and Workspace is gone.
func TestASessionWithNoReposShowsItsWorkspace(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "eng-2310")
	rig.WriteFiles(t, dir, map[string]string{"notes.md": "# notes\n"})
	s := apptest.New(t, apptest.Options{WorkDir: dir, Size: wide})
	for _, ev := range []core.Event{
		core.SessionSynced{Session: core.SessionState{ID: "eng-2310", Name: "ENG-2310 admin filters", Kind: core.KindWork, Status: core.StatusWorking, Dir: dir}},
		core.SessionFocused{ID: "eng-2310"},
	} {
		if err := s.Store().Apply(ev); err != nil {
			t.Fatal(err)
		}
	}
	s.Quiet()
	if got := headings(s); strings.Join(got, " ") != "Requests Workspace" {
		t.Errorf("a session with no repos has the sections %q", got)
	}
	if s.FindRole(render.RoleButton, "eng-2310") != nil {
		t.Error("the session's own directory is a repo's node")
	}
	if !s.Has("notes.md") {
		t.Fatalf("the Workspace doesn't show the session's files:\n%s", s.Text())
	}
	s.ClickText("notes.md")
	s.Quiet()
	if !slices.ContainsFunc(s.Host().Layout().All(), func(v layout.ViewRef) bool { return v.ID == kit.EditorView }) {
		t.Errorf("a click on notes.md didn't open it:\n%s", s.Host().Layout().Dump())
	}

	ps := apptest.SidebarProjects(t)
	if err := s.Store().Apply(core.ProjectsChanged{ID: "eng-2310", Branch: "eng-2310", Projects: ps}); err != nil {
		t.Fatal(err)
	}
	s.SettleGit()
	s.Quiet()
	if got := headings(s); strings.Join(got, " ") != "Requests Repos" {
		t.Errorf("with repos added, the sections are %q", got)
	}
}
