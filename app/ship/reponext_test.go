package ship_test

import (
	"strings"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/render"
)

// Each repo's node in the navigator carries its next step on the way to a merged PR: Commit… while it has changes,
// which opens its Git panel; Raise PR… once it has commits and no PR, which opens its PR tab; Push once its open PR
// lacks a commit. A repo with nothing to do has none.
func TestARepoNodeCarriesItsNextStep(t *testing.T) {
	s, _, hub, se, _ := shipScene(t)
	x := shipOf(s)
	dir := shipDir(se, "search-api")
	shipSettle(s, t, "the projects read", func() bool { _, ok := x.ShipOf(se.ID, "web-dashboard"); return ok })
	if a, b := nextOn(s, "search-api"), nextOn(s, "web-dashboard"); a != "" || b != "" {
		t.Errorf("next steps %q and %q with nothing done yet", a, b)
	}

	writeFiles(t, dir, map[string]string{"internal/api/usage/handler.go": "package usage\n\nfunc Handle() { _ = 1 }\n"})
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "Commit… on search-api's node", func() bool { return nextOn(s, "search-api") == "Commit…" })
	if got := nextOn(s, "web-dashboard"); got != "" {
		t.Errorf("web-dashboard's node offers %q with nothing changed", got)
	}
	s.ClickOn("Commit…")
	shipSettle(s, t, "search-api's Git panel", func() bool { return strings.Contains(s.Text(), "CHANGES · 1") })
	s.TypeInto("Commit message", "feat: one")
	s.ClickOn("Commit")
	shipSettle(s, t, "the commit", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.Commits == 1 })

	s.Run("navigator.tool.close", nil)
	shipSettle(s, t, "Raise PR… on its node", func() bool { return nextOn(s, "search-api") == "Raise PR…" })
	s.ClickOn("Raise PR…")
	s.Until("the Raise PR tab", func() bool { return strings.Contains(s.Text(), "RAISE PR") })
	s.ClickOn("Push + raise PR")
	shipSettle(s, t, "the PR raised, and no next step", func() bool {
		sh, _ := x.ShipOf(se.ID, "search-api")
		return sh.PR != nil && nextOn(s, "search-api") == ""
	})
	if prs := hub.PRs("acme/search-api"); len(prs) != 1 {
		t.Fatalf("the PRs on GitHub: %+v", prs)
	}

	writeFiles(t, dir, map[string]string{"internal/api/usage/routes.go": "package usage\n\nvar Routes = 2\n"})
	git(t, dir, "commit", "-qam", "fix: two")
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "Push on its node", func() bool { return nextOn(s, "search-api") == "Push" })
	s.ClickOn("Push")
	shipSettle(s, t, "the commit pushed", func() bool {
		sh, _ := x.ShipOf(se.ID, "search-api")
		return len(sh.Unpushed) == 0 && nextOn(s, "search-api") == ""
	})
	head, branch := strings.TrimSpace(git(t, dir, "rev-parse", "HEAD")), strings.TrimSpace(git(t, dir, "rev-parse", "--abbrev-ref", "HEAD"))
	if !strings.HasPrefix(git(t, dir, "ls-remote", "origin", branch), head) {
		t.Errorf("origin's %s hasn't got %s", branch, head)
	}
}

// nextOn is the next step a repo's node in the navigator offers: the button between its node and its ⋯, or "".
func nextOn(s *apptest.Scene, project string) string {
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
