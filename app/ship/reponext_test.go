package ship_test

import (
	"strings"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
)

// Each repo's ⋯ in the navigator starts with its next step on the way to a merged PR: Commit… while it has changes,
// which opens its Git panel; Raise PR… once it has commits and no PR, which opens its PR tab; Push once its open PR
// lacks a commit. A repo with nothing to do has none, and the node itself carries no button for it.
func TestARepoNodesMenuStartsWithItsNextStep(t *testing.T) {
	s, _, hub, se, _ := shipScene(t)
	x := shipOf(s)
	dir := shipDir(se, "search-api")
	next := func(project string) string { return nextFor(s, se, project) }
	shipSettle(s, t, "the projects read", func() bool { _, ok := x.ShipOf(se.ID, "web-dashboard"); return ok })
	if a, b := next("search-api"), next("web-dashboard"); a != "" || b != "" {
		t.Errorf("next steps %q and %q with nothing done yet", a, b)
	}

	writeFiles(t, dir, map[string]string{"internal/api/usage/handler.go": "package usage\n\nfunc Handle() { _ = 1 }\n"})
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "Commit… next for search-api", func() bool { return next("search-api") == "Commit…" })
	if got := next("web-dashboard"); got != "" {
		t.Errorf("web-dashboard's next step is %q with nothing changed", got)
	}
	if b := buttonOn(s, "search-api"); b != "" {
		t.Errorf("search-api's node carries a %q button", b)
	}
	pickNext(s, t, "search-api", "Commit…")
	shipSettle(s, t, "search-api's Git panel", func() bool { return strings.Contains(s.Text(), "CHANGES · 1") })
	s.TypeInto("Commit message", "feat: one")
	s.ClickOn("Commit")
	shipSettle(s, t, "the commit", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.Commits == 1 })

	s.Run("navigator.tool.close", nil)
	shipSettle(s, t, "Raise PR… next", func() bool { return next("search-api") == "Raise PR…" })
	if b := buttonOn(s, "search-api"); b != "" {
		t.Errorf("search-api's node carries a %q button", b)
	}
	pickNext(s, t, "search-api", "Raise PR…")
	s.Until("the Raise PR tab", func() bool { return strings.Contains(s.Text(), "RAISE PR") })
	s.ClickOn("Push + raise PR")
	shipSettle(s, t, "the PR raised, and no next step", func() bool {
		sh, _ := x.ShipOf(se.ID, "search-api")
		return sh.PR != nil && next("search-api") == ""
	})
	if prs := hub.PRs("acme/search-api"); len(prs) != 1 {
		t.Fatalf("the PRs on GitHub: %+v", prs)
	}

	writeFiles(t, dir, map[string]string{"internal/api/usage/routes.go": "package usage\n\nvar Routes = 2\n"})
	git(t, dir, "commit", "-qam", "fix: two")
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "Push next", func() bool { return next("search-api") == "Push" })
	pickNext(s, t, "search-api", "Push")
	shipSettle(s, t, "the commit pushed", func() bool {
		sh, _ := x.ShipOf(se.ID, "search-api")
		return len(sh.Unpushed) == 0 && next("search-api") == ""
	})
	head, branch := strings.TrimSpace(git(t, dir, "rev-parse", "HEAD")), strings.TrimSpace(git(t, dir, "rev-parse", "--abbrev-ref", "HEAD"))
	if !strings.HasPrefix(git(t, dir, "ls-remote", "origin", branch), head) {
		t.Errorf("origin's %s hasn't got %s", branch, head)
	}
}

// nextFor is the next step project's ⋯ in the navigator starts with, or "".
func nextFor(s *apptest.Scene, se core.SessionState, project string) string {
	st, _ := uireg.RepoNext(s.Registry(), project, shipDir(se, project))
	return st.Label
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

// buttonOn is a button between a repo's node in the navigator and its ⋯, or "".
func buttonOn(s *apptest.Scene, project string) string {
	var in func(n *render.AccessNode) (string, bool)
	in = func(n *render.AccessNode) (string, bool) {
		for i, k := range n.Children {
			if k.Name != project {
				continue
			}
			for _, b := range n.Children[i+1:] {
				if b.Name == project+"'s tools" {
					return "", true
				}
				if b.Role == render.RoleButton {
					return b.Name, true
				}
			}
		}
		for _, k := range n.Children {
			if name, ok := in(k); ok {
				return name, true
			}
		}
		return "", false
	}
	name, _ := in(s.UI().AccessTree())
	return name
}
