package ship_test

import (
	"github.com/liamg/oriel/agent"
	"strings"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/render"
)

// Closing the tab of a session whose PRs are all merged, with nothing uncommitted or unpushed, offers to end it,
// starting on Delete, its local branches ticked to go; ⌘↵ deletes it and them. While its PR is open, closing it warns
// that the PR stays open, starting on Delete too: nothing pushed is lost with it.
func TestClosingAShippedSessionOffersToEndIt(t *testing.T) {
	s, lw, hub, se, pr := raisedScene(t)
	x := shipOf(s)
	// The agent mid-turn, so the merge doesn't start the next PR by itself (TestMergedOnGitHubStartsTheNextPR) and the
	// session stays on this one.
	a := lw.Fake.WaitStarted(t)
	a.Emit(agent.TurnStart{})
	s.UntilState("the agent working", func(st core.State) bool {
		sess, ok := st.Session(se.ID)
		return ok && sess.Snapshot().Agent.Working
	})
	closeTab := func() {
		t.Helper()
		s.Until("its tab", func() bool { return s.FindRole(render.RoleTab, se.Name) != nil })
		s.RightClick(apptest.Centre(s.NodeRole(render.RoleTab, se.Name).Bounds))
		s.ClickText("Close tab")
	}

	closeTab()
	s.Until("the End session dialog", func() bool { return s.Has("END SESSION", "stays open on GitHub") })
	if s.Has("Every pull request is merged") {
		t.Fatal("a session with an open PR is called done")
	}
	startsOn := func(how string) {
		t.Helper()
		s.Quiet()
		if !s.Within("How to end it", how).Selected {
			t.Fatalf("the End session dialog doesn't start on %s", how)
		}
	}
	startsOn("Delete")
	s.ClickText("Cancel")
	s.Until("the dialog closed", func() bool { return !s.Has("END SESSION") })

	hub.Merge("acme/search-api", pr.Number)
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "the PR merged", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.PR != nil && sh.PR.Merged })
	branch, _ := x.ShipOf(se.ID, "search-api")
	closeTab()
	s.Until("the End session dialog", func() bool { return s.Has("END SESSION", "Every pull request is merged") })
	if b := s.Node("Delete the local branches too (remote branches stay)"); b.Checked == nil || !*b.Checked {
		t.Error("deleting the local branches isn't ticked")
	}
	startsOn("Delete")
	s.Press("<D-CR>")
	s.UntilState("the session deleted", func(st core.State) bool { _, ok := st.Session(se.ID); return !ok })
	repo := ""
	for _, p := range se.Projects {
		if p.Name == "search-api" {
			repo = p.Repo
		}
	}
	s.Until("the branch gone", func() bool { return !strings.Contains(git(t, repo, "branch", "--list"), branch.Branch) })
}
