package ship_test

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/integ/github/ghtest"
	"github.com/liamg/oriel/registry"
)

// A checkout of a fork pushes its branch to the fork and raises the PR on origin's repo.
// spec/git-docs/remote.txt: "remote.pushDefault:: The remote to push to by default."
// spec/github-rest/pulls.json, create's head: "For cross-repository pull requests in the same network, namespace
// `head` with a user like this: `username:branch`."
func TestShipRaisesAPRFromAFork(t *testing.T) {
	s, hub, se, fork := forkRaised(t, "origin")
	x := shipOf(s)
	if got := git(t, fork, "log", "-1", "--format=%s", se.Branch); strings.TrimSpace(got) != "feat(api): more routes" {
		t.Errorf("the fork's branch is at %q", got)
	}
	if got := git(t, shipDir(se, "search-api"), "ls-remote", "--heads", "origin", se.Branch); got != "" {
		t.Errorf("the branch was pushed to origin: %q", got)
	}
	prs := hub.PRs("acme/search-api")
	if len(prs) != 1 || prs[0].Head != se.Branch || prs[0].HeadOwner != "you" {
		t.Fatalf("the PR on acme/search-api: %+v", prs)
	}
	if sh, _ := x.ShipOf(se.ID, "search-api"); sh.PR.Number != prs[0].Number || !sh.Pushed {
		t.Errorf("the Ship page's PR is %+v, pushed %v", sh.PR, sh.Pushed)
	}
}

// A branch whose PR is picked to go on the fork itself has it raised there, from the fork's own branch.
// spec/github-rest/pulls.json, create's head: "The name of the branch where your changes are implemented."
func TestShipRaisesAPROnTheForkItself(t *testing.T) {
	s, hub, se, _ := forkRaised(t, "fork")
	x := shipOf(s)
	if prs := hub.PRs("acme/search-api"); len(prs) != 0 {
		t.Fatalf("PRs on acme/search-api: %+v", prs)
	}
	prs := hub.PRs("you/search-api")
	if len(prs) != 1 || prs[0].Head != se.Branch || prs[0].HeadOwner != "you" {
		t.Fatalf("the PR on you/search-api: %+v", prs)
	}
	if sh, _ := x.ShipOf(se.ID, "search-api"); sh.PR.Number != prs[0].Number || sh.Repo != "you/search-api" {
		t.Errorf("the Ship page's PR is %+v on %q", sh.PR, sh.Repo)
	}
}

// Merging a fork's PR with its branch deleted deletes it on the fork: upstream's branch of that name, if any, isn't
// the PR's.
func TestShipMergeDeletesAForksBranchOnTheFork(t *testing.T) {
	s, hub, se, _ := forkRaised(t, "origin")
	x := shipOf(s)
	pr := hub.PRs("acme/search-api")[0]
	hub.SetMergeable("acme/search-api", pr.Number, "MERGEABLE", "CLEAN")
	s.Run("ship.merge", registry.Args{"project": "search-api"})
	s.Until("the confirm", func() bool { shipIdle(s); return strings.Contains(s.Text(), "Method") })
	s.ClickOn("Delete " + se.Branch + " after merging")
	s.Run("ship.merge.confirm", nil)
	shipSettle(s, t, "the merge", func() bool {
		return hub.PRs("acme/search-api")[0].Merged && x.Doing(se.ID, "search-api") == ""
	})
	if got := hub.Deleted(); !slices.Equal(got, []string{"you/search-api:" + se.Branch}) {
		t.Errorf("deleted %q; want the fork's branch", got)
	}
}

// A fork's PR has its checks read at its head commit: its branch isn't on origin's repo, and a branch there of the
// same name is another's.
func TestShipReadsAForkPRsChecksAtItsHead(t *testing.T) {
	s, hub, se, _ := forkRaised(t, "origin")
	pr := hub.PRs("acme/search-api")[0]
	head := strings.Repeat("ab", 20)
	hub.AddCommit("acme/search-api", pr.Number, head)
	hub.SetChecks("acme/search-api", se.Branch, gh.Check{ID: 1, Name: "upstream's own", Status: "completed", Conclusion: "failure", Actions: true})
	hub.SetChecks("acme/search-api", head, gh.Check{ID: 2, Name: "fork-lint", Status: "completed", Conclusion: "success", Actions: true})
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "the fork PR's checks", func() bool { return strings.Contains(s.Text(), "fork-lint") })
	if strings.Contains(s.Text(), "upstream's own") {
		t.Error("the checks of upstream's branch of the same name show as the PR's")
	}
}

// The Raise PR tab picks where the branch is pushed and where its PR is raised, from the checkout's remotes; once
// the PR is raised, they stay as they are.
// spec/git-docs/branch.txt: "branch.<name>.pushRemote:: When on branch <name>, it overrides `branch.<name>.remote`
// for pushing."
func TestShipPicksTheRemotesOnTheRaiseTab(t *testing.T) {
	s, hub, se, _ := forkCommitted(t, false)
	x := shipOf(s)
	s.Run("ship.pr.open", registry.Args{"project": "search-api"})
	s.Until("the pickers", func() bool { shipIdle(s); return s.Has("PUSH TO", "OPEN PR ON") })
	s.Lint("the Raise PR tab's remote pickers")
	s.Click(apptest.Centre(s.Within("Push to", "fork").Bounds), 0)
	shipSettle(s, t, "the push remote", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.PushRemote == "fork" })
	s.Click(apptest.Centre(s.Within("Open PR on", "fork").Bounds), 0)
	shipSettle(s, t, "the PR remote", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.PRRemote == "fork" })
	dir := shipDir(se, "search-api")
	if got := strings.TrimSpace(git(t, dir, "config", "branch."+se.Branch+".pushRemote")); got != "fork" {
		t.Errorf("branch.%s.pushRemote = %q", se.Branch, got)
	}

	s.ClickOn("Push + raise PR")
	shipSettle(s, t, "the PR", func() bool {
		sh, _ := x.ShipOf(se.ID, "search-api")
		return sh.PR != nil && x.Doing(se.ID, "search-api") == ""
	})
	if prs := hub.PRs("you/search-api"); len(prs) != 1 || prs[0].Head != se.Branch {
		t.Fatalf("the PR on you/search-api: %+v", prs)
	}
	err := s.Registry().Run(context.Background(), "ship.remotes.set", registry.Args{"project": "search-api", "push": "origin"})
	if err == nil || !strings.Contains(err.Error(), "raised") {
		t.Errorf("picked a remote for a raised PR: %v", err)
	}
	if got := strings.TrimSpace(git(t, dir, "config", "branch."+se.Branch+".pushRemote")); got != "fork" {
		t.Errorf("after the PR is raised, branch.%s.pushRemote = %q", se.Branch, got)
	}
}

// forkRaised is forkCommitted pushing to the fork, with its PR raised on the remote pr names.
func forkRaised(t *testing.T, pr string) (s *apptest.Scene, hub *ghtest.Server, se core.SessionState, fork string) {
	t.Helper()
	s, hub, se, fork = forkCommitted(t, true)
	x := shipOf(s)
	if pr != "origin" {
		git(t, shipDir(se, "search-api"), "config", "branch."+se.Branch+".orielPrRemote", pr)
		s.Run("ship.refresh", nil)
		shipSettle(s, t, "the PR remote", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.PRRemote == pr })
	}
	s.ClickOn("Push + raise PR")
	shipSettle(s, t, "the PR", func() bool {
		sh, _ := x.ShipOf(se.ID, "search-api")
		return sh.PR != nil && x.Doing(se.ID, "search-api") == ""
	})
	return s, hub, se, fork
}

// forkCommitted is shipScene with a fork of search-api, you/search-api, beside origin, and one commit on its branch;
// pushDefault pushes to the fork by default. fork is the fork's bare repo.
func forkCommitted(t *testing.T, pushDefault bool) (s *apptest.Scene, hub *ghtest.Server, se core.SessionState, fork string) {
	t.Helper()
	s, lw, hub, se, _ := shipScene(t)
	x := shipOf(s)
	dir := shipDir(se, "search-api")
	agent := lw.Fake.WaitStarted(t)
	forks := t.TempDir()
	fork = filepath.Join(forks, "search-api.git")
	git(t, forks, "init", "-q", "--bare", "-b", "main", fork)
	git(t, dir, "remote", "add", "fork", "https://github.com/you/search-api.git")
	git(t, dir, "config", "url."+forks+"/.insteadOf", "https://github.com/you/")
	if pushDefault {
		git(t, dir, "config", "remote.pushDefault", "fork")
	}

	writeFiles(t, dir, map[string]string{"internal/api/usage/routes.go": "package usage\n\nvar Routes = 2\n"})
	agent.Call(t, "commit_draft", map[string]any{"project": "search-api", "message": "feat(api): more routes"})
	agent.Call(t, "pr_draft", map[string]any{"project": "search-api", "title": "feat(api): more routes", "body": "## What\nRoutes.\n"})
	s.Run("ship.open", nil)
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "the drafts", func() bool {
		sh, _ := x.ShipOf(se.ID, "search-api")
		return !sh.CommitDraft.Empty() && !sh.PRDraft.Empty()
	})
	s.ClickOn("Commit all")
	shipSettle(s, t, "the commit", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.Commits == 1 && len(sh.Files) == 0 })
	return s, hub, se, fork
}
