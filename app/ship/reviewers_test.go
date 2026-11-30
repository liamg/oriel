package ship_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
)

// The reviewer field offers who the repo's org can ask as it's typed into, from its code host's list: ⏎ picks the
// first, a click picks one, each added to the reviewers and asked once the PR is raised, and those added aren't
// offered again.
//
// ref:   github-rest/people.json
// quote: "List all users who are members of an organization."
func TestReviewersAutocompleteFromTheOrg(t *testing.T) {
	s, _, hub, se, _ := shipScene(t)
	hub.AddMember("acme", "jkowalski")
	hub.AddMember("acme", "jia-li")
	hub.AddMember("acme", "priya-k")
	hub.AddTeam("acme/platform", "priya-k")
	x := shipOf(s)
	writeFiles(t, shipDir(se, "search-api"), map[string]string{"x.go": "package x\n"})
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "the file", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return len(sh.Files) == 1 })
	s.Run("ship.commit", registry.Args{"project": "search-api", "message": "feat: x"})
	shipSettle(s, t, "the commit", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.Commits == 1 })
	s.Run("ship.pr.open", registry.Args{"project": "search-api"})
	s.Until("the Raise PR tab", func() bool { return strings.Contains(s.Text(), "RAISE PR") })
	shipSettle(s, t, "the org's people read", func() bool { return slices.Contains(hub.Calls(), "GET /orgs/acme/members") })

	s.TypeInto("Add a reviewer", "j")
	s.Until("j offers jkowalski and jia-li", func() bool {
		return s.FindRole(render.RoleListItem, "jkowalski") != nil && s.FindRole(render.RoleListItem, "jia-li") != nil
	})
	if s.FindRole(render.RoleListItem, "priya-k") != nil {
		t.Error("j offers priya-k")
	}
	s.Type("CR")
	s.Until("jkowalski added", func() bool { return s.FindRole(render.RoleButton, "Remove jkowalski") != nil })
	s.TypeText("p")
	s.Until("p offers the team", func() bool { return s.FindRole(render.RoleListItem, "@acme/platform") != nil })
	s.ClickNode("@acme/platform")
	s.Until("the team added", func() bool { return s.FindRole(render.RoleButton, "Remove acme/platform") != nil })
	s.TypeText("j")
	s.Until("j offers jia-li", func() bool { return s.FindRole(render.RoleListItem, "jia-li") != nil })
	if s.FindRole(render.RoleListItem, "jkowalski") != nil {
		t.Error("jkowalski, added, is offered again")
	}
	s.Type("Esc")

	s.ClickOn("Push + raise PR")
	shipSettle(s, t, "the PR", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.PR != nil })
	prs := hub.PRs("acme/search-api")
	if len(prs) != 1 || !slices.Contains(prs[0].Reviewers, "jkowalski") || !slices.Contains(prs[0].Reviewers, "acme/platform") {
		t.Errorf("raised asking %+v, want jkowalski and acme/platform", prs)
	}
}
