package ship_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
)

// Each repo's node in the navigator carries its next step on the way to a merged PR, one at a time: Commit… while it
// has changes, which opens its Git panel; Push while it has commits origin hasn't got; Raise PR… once they're pushed
// and it has no PR, which opens its PR tab. A repo with nothing to do has none. Its ⋯ starts with the same step.
func TestARepoNodeCarriesItsNextStep(t *testing.T) {
	s, _, hub, se, _ := shipScene(t)
	x := shipOf(s)
	dir := shipDir(se, "search-api")
	shipSettle(s, t, "the projects read", func() bool { _, ok := x.ShipOf(se.ID, "web-dashboard"); return ok })
	if a, b := buttonOn(s, "search-api"), buttonOn(s, "web-dashboard"); a != "" || b != "" {
		t.Errorf("next steps %q and %q with nothing done yet", a, b)
	}

	writeFiles(t, dir, map[string]string{"internal/api/usage/handler.go": "package usage\n\nfunc Handle() { _ = 1 }\n"})
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "Commit… on search-api's node", func() bool { return buttonOn(s, "search-api") == "Commit…" })
	if got := buttonOn(s, "web-dashboard"); got != "" {
		t.Errorf("web-dashboard's node offers %q with nothing changed", got)
	}
	if first := menuFirst(s, t, "search-api"); first != "Commit…" {
		t.Errorf("search-api's ⋯ starts with %q, not Commit…", first)
	}
	clickNext(s, t, "search-api", "Commit…")
	shipSettle(s, t, "search-api's Git panel", func() bool { return strings.Contains(s.Text(), "CHANGES · 1") })
	s.TypeInto("Commit message", "feat: one")
	s.ClickOn("Commit")
	shipSettle(s, t, "the commit", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.Commits == 1 })

	s.Run("navigator.tool.close", nil)
	shipSettle(s, t, "Push on search-api's node", func() bool { return buttonOn(s, "search-api") == "Push" })
	clickNext(s, t, "search-api", "Push")
	framesUntil(s, t, "Raise PR… once pushed", func(int) {
		if b := buttonOn(s, "search-api"); b != "Pushing…" && b != "Raise PR…" {
			t.Fatalf("search-api's node shows %q while pushing", b)
		}
	}, func() bool { return buttonOn(s, "search-api") == "Raise PR…" })
	if sh, _ := x.ShipOf(se.ID, "search-api"); len(sh.Unpushed) != 0 || !sh.Pushed {
		t.Fatalf("Raise PR… offered before the push: %d unpushed", len(sh.Unpushed))
	}

	clickNext(s, t, "search-api", "Raise PR…")
	s.Until("the Raise PR tab", func() bool { return strings.Contains(s.Text(), "RAISE PR") })
	s.ClickOn("Push + raise PR")
	shipSettle(s, t, "the PR raised, and no next step", func() bool {
		sh, _ := x.ShipOf(se.ID, "search-api")
		return sh.PR != nil && buttonOn(s, "search-api") == ""
	})
	if prs := hub.PRs("acme/search-api"); len(prs) != 1 {
		t.Fatalf("the PRs on GitHub: %+v", prs)
	}

	writeFiles(t, dir, map[string]string{"internal/api/usage/routes.go": "package usage\n\nvar Routes = 2\n"})
	git(t, dir, "commit", "-qam", "fix: two")
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "Push on its node", func() bool { return buttonOn(s, "search-api") == "Push" })
	clickNext(s, t, "search-api", "Push")
	shipSettle(s, t, "the commit pushed", func() bool {
		sh, _ := x.ShipOf(se.ID, "search-api")
		return len(sh.Unpushed) == 0 && buttonOn(s, "search-api") == ""
	})
	head, branch := strings.TrimSpace(git(t, dir, "rev-parse", "HEAD")), strings.TrimSpace(git(t, dir, "rev-parse", "--abbrev-ref", "HEAD"))
	if !strings.HasPrefix(git(t, dir, "ls-remote", "origin", branch), head) {
		t.Errorf("origin's %s hasn't got %s", branch, head)
	}
}

// A push made outside Oriel with no upstream set, as the sandbox gateway's is, turns the node's Push into Raise PR…
// once origin's ref for the branch moves, with nothing clicked.
func TestARepoNodeSeesAPushMadeElsewhere(t *testing.T) {
	s, _, _, se, _ := shipScene(t)
	dir := shipDir(se, "search-api")
	writeFiles(t, dir, map[string]string{"internal/api/usage/handler.go": "package usage\n\nfunc Handle() { _ = 1 }\n"})
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-qm", "feat: one")
	branch := strings.TrimSpace(git(t, dir, "rev-parse", "--abbrev-ref", "HEAD"))
	common := strings.TrimSpace(git(t, dir, "rev-parse", "--path-format=absolute", "--git-common-dir"))
	s.FilesChanged(filepath.Join(common, "refs", "heads", filepath.FromSlash(branch)))
	shipSettle(s, t, "Push on search-api's node", func() bool { return buttonOn(s, "search-api") == "Push" })
	shipQuiet(s)

	git(t, dir, "push", "-q", "origin", "HEAD:refs/heads/"+branch)
	s.FilesChanged(filepath.Join(common, "refs", "remotes", "origin", filepath.FromSlash(branch)))
	shipSettle(s, t, "Raise PR… on search-api's node", func() bool { return buttonOn(s, "search-api") == "Raise PR…" })
}

// nextFor is the next step a repo's RepoLines give it, or "".
func nextFor(s *apptest.Scene, se core.SessionState, project string) string {
	st, _ := uireg.RepoNext(s.Registry(), project, shipDir(se, project))
	return st.Label
}

// menuFirst opens project's ⋯ in the navigator, answers its first entry, and closes it again.
func menuFirst(s *apptest.Scene, t *testing.T, project string) string {
	t.Helper()
	s.ClickOn(project + "'s tools")
	s.Until(project+"'s ⋯", func() bool { return s.FindRole(render.RoleMenuItem, "Copy path") != nil })
	first := firstInMenu(s.UI().AccessTree())
	s.Press("<Esc>")
	s.Until(project+"'s ⋯ closed", func() bool { return s.FindRole(render.RoleMenuItem, "Copy path") == nil })
	return first
}

// pickNext opens project's ⋯ in the navigator, checks it starts with label, and picks it.
func pickNext(s *apptest.Scene, t *testing.T, project, label string) {
	t.Helper()
	s.ClickOn(project + "'s tools")
	s.Until(label+" in "+project+"'s ⋯", func() bool { return s.FindRole(render.RoleMenuItem, label) != nil })
	if first := firstInMenu(s.UI().AccessTree()); first != label {
		t.Fatalf("%s's ⋯ starts with %q, not %s", project, first, label)
	}
	s.Click(apptest.Centre(s.FindRole(render.RoleMenuItem, label).Bounds), 0)
	s.Frame()
}

// clickNext clicks the next step button on project's node, once it's label and enabled.
func clickNext(s *apptest.Scene, t *testing.T, project, label string) {
	t.Helper()
	s.Until(label+" on "+project+"'s node", func() bool { n := nextButton(s, project); return n != nil && n.Name == label && !n.Disabled })
	s.Click(apptest.Centre(nextButton(s, project).Bounds), 0)
	s.Frame()
}

// firstInMenu is the first entry of the open menu that has Copy path, a repo's ⋯; "" when none is open.
func firstInMenu(n *render.AccessNode) string {
	for _, k := range n.Children {
		if k.Role != render.RoleMenuItem || k.Name != "Copy path" {
			continue
		}
		for _, m := range n.Children {
			if m.Role == render.RoleMenuItem {
				return m.Name
			}
		}
	}
	for _, k := range n.Children {
		if name := firstInMenu(k); name != "" {
			return name
		}
	}
	return ""
}

// buttonOn is the label of the button between a repo's node in the navigator and its ⋯, or "".
func buttonOn(s *apptest.Scene, project string) string {
	if n := nextButton(s, project); n != nil {
		return n.Name
	}
	return ""
}

// nextButton is the button between a repo's node in the navigator and its ⋯, or nil.
func nextButton(s *apptest.Scene, project string) *render.AccessNode {
	var in func(n *render.AccessNode) (*render.AccessNode, bool)
	in = func(n *render.AccessNode) (*render.AccessNode, bool) {
		for i, k := range n.Children {
			if k.Name != project {
				continue
			}
			for _, b := range n.Children[i+1:] {
				if b.Name == project+"'s tools" {
					return nil, true
				}
				if b.Role == render.RoleButton {
					return b, true
				}
			}
		}
		for _, k := range n.Children {
			if b, ok := in(k); ok {
				return b, true
			}
		}
		return nil, false
	}
	b, _ := in(s.UI().AccessTree())
	return b
}
