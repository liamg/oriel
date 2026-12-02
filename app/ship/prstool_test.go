package ship_test

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/app/ship"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/host/hostapi"
	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
)

// inside is the first node under n named label, or nil.
func inside(n *render.AccessNode, label string) *render.AccessNode {
	if n == nil {
		return nil
	}
	if n.Name == label {
		return n
	}
	for _, k := range n.Children {
		if f := inside(k, label); f != nil {
			return f
		}
	}
	return nil
}

// toolCount is the figure on a tool's icon in the navigator's head; 0 for none.
func toolCount(s *apptest.Scene, tool string) int {
	n := 0
	var walk func(a *render.AccessNode)
	walk = func(a *render.AccessNode) {
		if v, ok := strings.CutSuffix(a.Name, " waiting on you"); ok {
			n, _ = strconv.Atoi(v)
		}
		for _, k := range a.Children {
			walk(k)
		}
	}
	walk(s.Within("Tools", tool))
	return n
}

// branchOf is a project's branch in se.
func branchOf(se core.SessionState, project string) string {
	for _, p := range se.Projects {
		if p.Name == project {
			return p.Branch
		}
	}
	return ""
}

// The Git tool is an icon in the navigator's head, its figure how many repos have changes. It has every repo of the
// session in one column, each a section with its branch, its changes and its own commit box: one with nothing to do
// folds to its heading, and opens by itself once it has. Folded by hand it stays so until it's asked for again.
func TestTheGitToolHasEveryRepo(t *testing.T) {
	s, _, _, se, _ := shipScene(t)
	x := shipOf(s)
	s.Run("navigator.form.set", registry.Args{"form": "wide"})
	shipSettle(s, t, "the projects read", func() bool { _, ok := x.ShipOf(se.ID, "web-dashboard"); return ok })
	s.Click(apptest.Centre(s.Within("Tools", "Git").Bounds), 0)
	shipSettle(s, t, "the Git tool", func() bool { return s.FindRole(render.RoleTreeItem, "web-dashboard") != nil })
	if s.FindRole(render.RoleRegion, "web-dashboard") != nil {
		t.Errorf("web-dashboard, with nothing to do, is open in the Git tool:\n%s", s.Text())
	}

	writeFiles(t, shipDir(se, "search-api"), map[string]string{"internal/api/usage/handler.go": "package usage\n\nfunc Handle() { _ = 1 }\n"})
	writeFiles(t, shipDir(se, "web-dashboard"), map[string]string{"src/usage.ts": "export const usage = 2\n"})
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "both repos' changes", func() bool {
		a, b := s.FindRole(render.RoleRegion, "search-api"), s.FindRole(render.RoleRegion, "web-dashboard")
		return inside(a, "Commit message") != nil && inside(b, "Commit message") != nil
	})
	if n := toolCount(s, "Git"); n != 2 {
		t.Errorf("the Git tool's figure is %d with changes in both repos", n)
	}
	s.Lint("the Git tool")

	web := s.FindRole(render.RoleRegion, "web-dashboard")
	s.Click(apptest.Centre(inside(web, "Commit message").Bounds), 0)
	s.TypeText("feat: web")
	s.Click(apptest.Centre(inside(web, "Commit").Bounds), 0)
	shipSettle(s, t, "web-dashboard's commit", func() bool {
		sh, _ := x.ShipOf(se.ID, "web-dashboard")
		return sh.Commits == 1 && len(sh.Files) == 0 && inside(s.FindRole(render.RoleRegion, "web-dashboard"), "Raise PR…") != nil
	})
	if sh, _ := x.ShipOf(se.ID, "search-api"); len(sh.Files) != 1 || sh.Commits != 0 {
		t.Errorf("committing web-dashboard touched search-api: %d files, %d commits", len(sh.Files), sh.Commits)
	}
	if n := toolCount(s, "Git"); n != 1 {
		t.Errorf("the Git tool's figure is %d with changes left in one repo", n)
	}

	s.Click(apptest.Centre(s.FindRole(render.RoleTreeItem, "web-dashboard").Bounds), 0)
	s.Until("web-dashboard folded", func() bool { return s.FindRole(render.RoleRegion, "web-dashboard") == nil })
	s.Run("navigator.tool.open", registry.Args{"name": "git", "project": "web-dashboard"})
	s.Until("web-dashboard open, asked for", func() bool { return s.FindRole(render.RoleRegion, "web-dashboard") != nil })
}

// The Pull requests tool lists the session's PRs by repo: an open one with where it stands and its checks, a click
// opening its tab; a repo with commits and no PR with Raise PR…; merged ones folded under Done. Its icon counts the
// open PRs, red while one's checks fail. Each open PR is a chip in the strip, opening its tab, until it merges.
func TestThePullRequestsTool(t *testing.T) {
	s, _, hub, se, _ := shipScene(t)
	x := shipOf(s)
	s.Run("navigator.form.set", registry.Args{"form": "wide"})
	branch := branchOf(se, "search-api")
	pr := hub.AddPR("acme/search-api", gh.PR{Title: "feat(api): usage", Head: branch, Base: "main"})
	hub.SetChecks("acme/search-api", branch, gh.Check{ID: 1, Name: "unit", Status: "completed", Conclusion: "failure"})
	web := shipDir(se, "web-dashboard")
	writeFiles(t, web, map[string]string{"src/usage.ts": "export const usage = 2\n"})
	git(t, web, "commit", "-qam", "feat: web")
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "the PR and the commit", func() bool {
		a, _ := x.ShipOf(se.ID, "search-api")
		b, _ := x.ShipOf(se.ID, "web-dashboard")
		return a.PR != nil && len(a.Checks) == 1 && b.Commits == 1
	})
	if n, tone := countOf(s, se.ID, "pull-requests"); n != 1 || tone != "error" {
		t.Errorf("the Pull requests tool counts %d in %q; want the open PR, in error while its checks fail", n, tone)
	}

	number := "#" + strconv.Itoa(pr.Number)
	chip := "search-api " + number + " ✗ CI"
	s.ClickOn(chip)
	s.Until("the PR's tab, from its chip", func() bool { return s.Showing(prui.PRView) })
	s.Run("view.close", registry.Args{"id": prui.PRView})
	s.Until("the PR's tab closed", func() bool { return !s.Showing(prui.PRView) })

	s.Click(apptest.Centre(s.Within("Tools", "Pull requests").Bounds), 0)
	shipSettle(s, t, "the Pull requests tool", func() bool {
		return s.Has("SEARCH-API", number+" feat(api): usage", "OPEN", "1 of 1 failing", "WEB-DASHBOARD", "1 commit, no PR yet", "Ship page ⇉")
	})
	if toolCount(s, "Pull requests") != 1 {
		t.Errorf("the Pull requests icon doesn't count the open PR")
	}
	s.Lint("the Pull requests tool")
	s.ClickOn(number + " feat(api): usage")
	s.Until("the PR's tab, from its title", func() bool { return s.Showing(prui.PRView) })

	hub.Merge("acme/search-api", pr.Number)
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "the merged PR under Done", func() bool { return s.Has("DONE · 1") && !s.Has(chip) })
	if n, _ := countOf(s, se.ID, "pull-requests"); n != 0 {
		t.Errorf("the Pull requests tool counts %d with no PR open", n)
	}
	s.ClickOn("Done")
	s.Until("the merged PR", func() bool { return s.Has("MERGED", "search-api "+number+" feat(api): usage") })
	s.Lint("the Pull requests tool's Done")

	s.ClickOn("Raise PR…")
	s.Until("web-dashboard's Raise PR tab", func() bool { return s.Has("RAISE PR") })
	s.ClickOn("Ship page ⇉")
	s.Until("the Ship page", func() bool { return s.Showing(prui.ShipView) })
}

// countOf is a navigator tool's figure for a session, and its tone.
func countOf(s *apptest.Scene, id core.SessionID, tool string) (int, string) {
	for _, t := range registry.ContributionsOf[uireg.NavTool](s.Registry()) {
		if t.Name == tool && t.Count != nil {
			return t.Count(id)
		}
	}
	return 0, ""
}

// Past three open PRs, a session's chips fold the rest into one, which opens the Pull requests tool; a PR that's merged
// or closed has none. Each says its repo, its number and its checks, and opens its tab.
func TestPRChipsFoldPastThree(t *testing.T) {
	s, _, _, se, _ := shipScene(t)
	x := shipOf(s)
	var many core.SessionState
	many.ID, many.Kind = se.ID, se.Kind
	x.Fixture(se.ID, false, func([]ship.Read) []ship.Read {
		var reads []ship.Read
		for i, state := range []core.PRState{core.PROpen, core.PROpen, core.PRClosed, core.PROpen, core.PROpen, core.PROpen} {
			p := fmt.Sprintf("repo%d", i)
			many.Projects = append(many.Projects, core.Project{Name: p})
			r := ship.Read{Ship: hostapi.Ship{Project: p}, PR: &registry.PR{Number: 10 + i, State: state, URL: fmt.Sprintf("https://github.com/acme/%s/pull/%d", p, 10+i)}}
			if i == 0 {
				r.Checks = []registry.Check{{Name: "unit", State: registry.CheckOK}}
			}
			reads = append(reads, r)
		}
		return reads
	})
	chips := registry.Chips(s.Registry(), many)
	var texts []string
	for _, c := range chips {
		texts = append(texts, c.Text)
	}
	if want := []string{"repo0 #10 ✓", "repo1 #11", "repo3 #13", "+2 more"}; !slices.Equal(texts, want) {
		t.Fatalf("the chips read %q; want %q", texts, want)
	}
	if c := chips[0]; c.Command != "ship.pr.open" || c.Args.String("project") != "repo0" || c.Link != "https://github.com/acme/repo0/pull/10" {
		t.Errorf("an open PR's chip is %+v", c)
	}
	if c := chips[3]; c.Command != "navigator.tool.open" || c.Args.String("name") != "pull-requests" {
		t.Errorf("the folded chip is %+v", c)
	}
	if chips := registry.Chips(s.Registry(), core.SessionState{ID: "nope", Kind: core.KindWork}); len(chips) != 0 {
		t.Errorf("a session that raised nothing has chips %+v", chips)
	}
}

// A repo whose PR merged while Oriel wasn't looking stays on its branch; once it has new commits, its next step is
// Raise PR…, which moves them to a fresh branch from the base and opens the PR tab to raise the next PR from it.
func TestRaisePRAfterAMergeStartsAFreshBranch(t *testing.T) {
	s, _, hub, se, _ := shipScene(t)
	x := shipOf(s)
	s.Run("navigator.form.set", registry.Args{"form": "wide"})
	dir, branch := shipDir(se, "search-api"), branchOf(se, "search-api")
	writeFiles(t, dir, map[string]string{"internal/api/usage/handler.go": "package usage\n\nfunc Handle() { _ = 1 }\n"})
	git(t, dir, "commit", "-qam", "feat: one")
	s.Run("ship.push", registry.Args{"project": "search-api"})
	shipSettle(s, t, "the branch pushed", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.Pushed && len(sh.Unpushed) == 0 })
	head := strings.TrimSpace(git(t, dir, "rev-parse", "HEAD"))
	pr := hub.AddPR("acme/search-api", gh.PR{Title: "feat: one", Head: branch, Base: "main", State: "closed", Merged: true, SHA: head})
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "the merged PR", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.PR != nil && sh.PR.Merged })
	if got := nextFor(s, se, "search-api"); got != "" {
		t.Errorf("search-api offers %q with nothing new since its PR merged", got)
	}

	writeFiles(t, dir, map[string]string{"internal/api/usage/limits.go": "package usage\n\nvar Limit = 2\n"})
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "feat: two")
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "Raise PR… next", func() bool { return nextFor(s, se, "search-api") == "Raise PR…" })
	pickNext(s, t, "search-api", "Raise PR…")
	shipSettle(s, t, "a fresh branch, and its Raise PR tab", func() bool {
		sh, _ := x.ShipOf(se.ID, "search-api")
		return sh.Branch != branch && sh.PR == nil && sh.Commits == 1 && s.Has("RAISE PR")
	})
	if subject := strings.TrimSpace(git(t, dir, "log", "-1", "--format=%s")); subject != "feat: two" {
		t.Errorf("the fresh branch's commit is %q", subject)
	}
	if past := pastPRs(s, se.ID); len(past) != 1 || past[0].Number != pr.Number || past[0].State != core.PRMerged {
		t.Errorf("past = %+v", past)
	}
}
