package review_test

import (
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/core"
	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
)

// Closing the tab of a review you've approved and sent deletes it, its local branch with it, without asking.
func TestClosingAnApprovedReviewDeletesIt(t *testing.T) {
	s, lw, hub, pr, id, _ := prReviewScene(t, false)
	a := lw.Fake.WaitStarted(t)
	for a.Spec.Pack.Name != "review" {
		a = lw.Fake.WaitStarted(t)
	}
	s.Until("the Brief", func() bool { return s.Showing(prui.PRView) && s.Has("Start reading") })
	s.Run("review.pr.preview", registry.Args{"id": string(id), "verdict": "approve"})
	s.Until("Send, on an approval", func() bool { return s.Has("Post: Approve") })
	s.ClickText("Post: Approve")
	s.Until("the approval on GitHub", func() bool {
		rs := hub.Reviews("acme/api", pr.Number)
		return len(rs) == 1 && rs[0].State == gh.ReviewApproved
	})
	s.UntilState("the approval kept", func(st core.State) bool {
		sess, _ := st.Session(id)
		d, _ := core.DataOf[core.ReviewData](sess.Snapshot())
		return d.Draft != nil && len(d.Draft.Sent) == 1
	})

	sess, _ := s.Store().State().Session(id)
	s.Until("its tab", func() bool { return s.FindRole(render.RoleTab, sess.Name()) != nil })
	s.RightClick(apptest.Centre(s.NodeRole(render.RoleTab, sess.Name()).Bounds))
	s.ClickText("Delete session")
	s.UntilState("the review deleted", func(st core.State) bool { _, ok := st.Session(id); return !ok })
	if s.Has("END SESSION") {
		t.Error("closing a sent review asked first")
	}
}

// closeReview closes the review's tab from its menu.
func closeReview(s *apptest.Scene, id core.SessionID) {
	s.T.Helper()
	sess, _ := s.Store().State().Session(id)
	s.Until("its tab", func() bool { return s.FindRole(render.RoleTab, sess.Name()) != nil })
	s.RightClick(apptest.Centre(s.NodeRole(render.RoleTab, sess.Name()).Bounds))
	s.ClickText("Delete session")
}

// A review with nothing unsent is done with once it's closed: closing its tab deletes it without asking.
func TestClosingAReviewDeletesIt(t *testing.T) {
	s, _, _, _, id, _ := prReviewScene(t, false)
	s.Quiet()
	closeReview(s, id)
	s.UntilState("the review deleted", func(st core.State) bool { _, ok := st.Session(id); return !ok })
	if s.Has("END SESSION") {
		t.Error("closing a review with nothing unsent asked first")
	}
}

// A review with comments kept but not sent asks first, starting on Delete; Cancel keeps it, and ⌘↵ deletes it.
func TestClosingAReviewWithAnUnsentReviewAsks(t *testing.T) {
	s, lw, _, _, id, _ := prReviewScene(t, false)
	a := lw.Fake.WaitStarted(t)
	for a.Spec.Pack.Name != "review" {
		a = lw.Fake.WaitStarted(t)
	}
	a.Call(t, "comment", map[string]any{"file": "bucket.go", "line": 3, "severity": "high", "category": "correctness", "body": "Take ignores n: checked every caller.", "outgoing": "Takes one whatever the cost."})
	s.Quiet()
	closeReview(s, id)
	s.Until("the End session dialog", func() bool { return s.Has("END SESSION", "Your review isn't sent: 1 comment, lost.") })
	s.WantFrame("Its worktrees, local branches, workspace and log go")
	s.ClickText("Cancel")
	s.Until("the dialog closed", func() bool { return !s.Has("END SESSION") })
	if _, ok := s.Store().State().Session(id); !ok {
		t.Fatal("cancelling deleted it")
	}
	closeReview(s, id)
	s.Until("the End session dialog", func() bool { return s.Has("END SESSION") })
	s.Press("<D-CR>")
	s.UntilState("the review deleted", func(st core.State) bool { _, ok := st.Session(id); return !ok })
}

// Once you've approved, the session's work is done: the review's own comments, mirrored back from GitHub, aren't the
// agent's to answer, so its tab shows ✓, not a spinner.
func TestApprovedReviewIsQuiet(t *testing.T) {
	s, lw, hub, pr, id, _ := prReviewScene(t, false)
	a := lw.Fake.WaitStarted(t)
	for a.Spec.Pack.Name != "review" {
		a = lw.Fake.WaitStarted(t)
	}
	a.Call(t, "comment", map[string]any{"file": "bucket.go", "line": 3, "severity": "high", "category": "correctness", "body": "Take ignores n: checked every caller.", "outgoing": "Takes one whatever the cost."})
	sess, _ := s.Store().State().Session(id)
	a.Call(t, "reply", map[string]any{"thread": string(sess.Snapshot().Threads[0].ID), "body": "Looks fine bar the cost.", "no_outgoing": true})
	s.Run("ship.pr.open", nil)
	s.Until("the Brief", func() bool { return s.Has("Start reading") })
	s.Run("review.pr.preview", registry.Args{"id": string(id), "verdict": "approve"})
	s.Until("Send, on an approval", func() bool { return s.Has("Post: Approve") })
	s.ClickText("Post: Approve")
	s.Until("the approval on GitHub", func() bool {
		rs := hub.Reviews("acme/api", pr.Number)
		return len(rs) == 1 && rs[0].State == gh.ReviewApproved
	})
	s.UntilState("the posted comment mirrored back, and the session quiet", func(st core.State) bool {
		sess, _ := st.Session(id)
		se := sess.Snapshot()
		mirrored := false
		for _, th := range se.Threads {
			mirrored = mirrored || th.Origin == core.OriginCodeHost && len(th.Comments) > 0
		}
		return mirrored && sess.Status() == core.StatusQuiet
	})
}

// The agent's verdict on its request (review.md: "a first line **Approve**, **Request changes** or **Comment**, then a
// short paragraph") has its own line in the navigator, spinning while the agent reviews and then marked with the
// verdict and its gist, and its own page on the review tab, apart from the Brief; Reply… opens the request's thread.
func TestTheAgentsVerdictHasItsOwnPage(t *testing.T) {
	s, lw, _, _, id, _ := prReviewScene(t, false)
	a := lw.Fake.WaitStarted(t)
	for a.Spec.Pack.Name != "review" {
		a = lw.Fake.WaitStarted(t)
	}
	s.Until("the navigator's verdict spinning", func() bool { return s.Has("VERDICT", "The agent is reviewing") })
	sess, _ := s.Store().State().Session(id)
	req := sess.Snapshot().Threads[0].ID
	a.Call(t, "reply", map[string]any{"thread": string(req), "body": "**Request changes**\n\nThe bucket takes a token whatever the cost.", "no_outgoing": true})
	s.Until("its line marked, with its gist", func() bool {
		return !s.Has("The agent is reviewing") && s.Has("Request changes", "The bucket takes a token")
	})
	s.Run("review.brief.open", nil)
	s.Until("the Brief", func() bool { return s.Showing(prui.PRView) && s.Has("Adds a token bucket") })
	if s.Has("THE AGENT'S VERDICT") {
		t.Error("the verdict is still on the Brief")
	}
	s.Click(apptest.Centre(s.Node("Open the agent's verdict").Bounds), 0)
	s.Until("its page on the review tab", func() bool {
		return s.Has("THE AGENT'S VERDICT", "Verdict · ") && !s.Has("Adds a token bucket")
	})
	s.ClickText("Reply…")
	s.Until("the request's thread", func() bool {
		return s.Has("The bucket takes a token whatever the cost.") && s.Has("Reply, or ask more")
	})
}
