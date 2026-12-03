package review_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/app/review"
	"github.com/liamg/oriel/core"
	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/registry"
)

// A re-review keeps you in it: once the author has answered your posted comment, resolved it on GitHub and pushed, the
// Brief still shows the thread under Earlier threads, resolved, with the author's reply and where its code is now.
// The agent's take on it is a suggestion you confirm, never a decision that hides the thread.
func TestAReReviewShowsYourEarlierThreads(t *testing.T) {
	s, lw, hub, pr, id, push := prReviewScene(t, false)
	s.Run("review.send.open", nil)
	a := lw.Fake.WaitStarted(t)
	for a.Spec.Pack.Name != "review" {
		a = lw.Fake.WaitStarted(t)
	}
	a.Call(t, "comment", map[string]any{"file": "bucket.go", "line": 3, "severity": "high", "category": "correctness", "body": "Take ignores n: checked every caller.", "outgoing": "Takes one whatever the cost."})
	sess, _ := s.Store().State().Session(id)
	a.Call(t, "reply", map[string]any{"thread": string(sess.Snapshot().Threads[0].ID), "body": "**Request changes**\n\nThe cost isn't charged.", "no_outgoing": true})
	s.Until("the review to post", func() bool { return s.Has("Post: Request changes") })
	s.ClickText("Post: Request changes")
	s.Until("the review on GitHub", func() bool { return len(hub.ReviewComments("acme/api", pr.Number)) == 1 })

	posted := func(st core.State) core.Thread {
		sess, _ := st.Session(id)
		for _, th := range sess.Snapshot().Threads {
			if len(th.Comments) > 0 && th.Comments[0].Outgoing == "Takes one whatever the cost." {
				return th
			}
		}
		return core.Thread{}
	}
	s.UntilState("the posted comment linked to its GitHub thread", func(st core.State) bool {
		th := posted(st)
		return th.Hosted != nil && th.Hosted.Key != ""
	})
	root, _ := strconv.ParseInt(posted(s.Store().State()).Hosted.Key, 10, 64)

	// The author answers, resolves it on GitHub, and pushes the fix: the agent is asked to re-review, told of the
	// thread and where it stands.
	hub.AddReviewComment("acme/api", pr.Number, gh.ReviewComment{User: "mkhan", InReplyTo: root, Body: "Take charges the cost now."})
	hub.Resolve(root, true)
	push("package ratelimit\n\nfunc Take(cost int) int { return cost }\n")
	s.Run("review.threads.sync", registry.Args{"id": string(id)})
	th := posted(s.Store().State())
	var ask core.Thread
	s.UntilState("the re-review asked, naming the resolved thread", func(st core.State) bool {
		sess, _ := st.Session(id)
		for _, t := range sess.Snapshot().Threads {
			if t.Title == "Review the new commits" && strings.Contains(t.Comments[0].Body, "resolved") && strings.Contains(t.Comments[0].Body, string(th.ID)) {
				ask = t
				return true
			}
		}
		return false
	})
	if !strings.Contains(ask.Comments[0].Body, "**Looks addressed:**") {
		t.Errorf("the re-review doesn't ask the agent for its take on each earlier thread as a suggestion:\n%s", ask.Comments[0].Body)
	}

	// The Brief shows it: resolved, the author's reply, a click to its thread.
	s.Run("review.brief.open", nil)
	s.Until("the earlier thread, resolved, with the author's reply", func() bool {
		return s.Showing(prui.PRView) && s.Has("EARLIER THREADS", "RESOLVED", "Takes one whatever the cost.", "mkhan: Take charges the cost now.")
	})

	// The agent thinks it's addressed: that's a suggestion on the thread, which you agree with.
	a.Emit(agent.TurnEnd{})
	a.Call(t, "reply", map[string]any{"thread": string(th.ID), "body": "**Looks addressed:** Take charges the cost it's given.", "no_outgoing": true})
	s.Until("the agent's take, as a suggestion", func() bool {
		return s.Has("AGENT: LOOKS ADDRESSED", "Take charges the cost it's given.", "Agree", "Takes one whatever the cost.")
	})
	s.ClickOn("Agree")
	s.UntilState("your agreement kept in the review", func(st core.State) bool {
		sess, _ := st.Session(id)
		d := review.ReviewDraft(sess.Snapshot())
		return d != nil && d.Picks[string(th.ID)].Agreed != ""
	})
	s.Until("the thread still shown, agreed", func() bool { return s.Has("You agreed", "Takes one whatever the cost.") })

	// The thread is a click away, the author's reply in it.
	s.ClickOn("bucket.go:3")
	s.Until("the thread in its tab", func() bool { return s.Showing(kit.RequestView) && s.Has("Take charges the cost now.") })
}

// A review of a pull request you reviewed before on GitHub has your earlier threads on its Brief, open first; the
// resolved ones fold under one line when there are many, a click from showing, each with the author's reply.
func TestEarlierThreadsFromGitHubFoldWhenMany(t *testing.T) {
	s, lw, hub, pr, _ := prSceneWith(t, prFile{"bucket.go", firstBucket})
	hub.AddReviewComment("acme/api", pr.Number, gh.ReviewComment{User: "you", Path: "bucket.go", Line: 1, Body: "Name the package for what it limits."})
	for i := range 4 {
		c := hub.AddReviewComment("acme/api", pr.Number, gh.ReviewComment{User: "you", Path: "bucket.go", Line: 3, Body: fmt.Sprintf("Point %d.", i+1)})
		hub.AddReviewComment("acme/api", pr.Number, gh.ReviewComment{User: "mkhan", InReplyTo: c.ID, Body: fmt.Sprintf("Fixed point %d.", i+1)})
		hub.Resolve(c.ID, true)
	}
	hub.AddReviewComment("acme/api", pr.Number, gh.ReviewComment{User: "priya", Path: "bucket.go", Line: 2, Body: "Why 1?"})
	id := startReview(t, s, lw, pr, false)
	s.Run("review.threads.sync", registry.Args{"id": string(id)})
	earlier := func() string { return s.TextIn("Earlier threads") }
	s.Until("your open earlier thread, the resolved ones folded", func() bool {
		return strings.Contains(earlier(), "Name the package for what it limits.") && strings.Contains(earlier(), "Show 4 resolved")
	})
	if text := earlier(); strings.Contains(text, "Point 1.") || strings.Contains(text, "Why 1?") {
		t.Errorf("folded resolved threads, or another reviewer's, show under Earlier threads:\n%s", text)
	}
	s.ClickOn("Show 4 resolved")
	s.Until("the resolved ones, each with the author's reply", func() bool {
		text := earlier()
		return strings.Contains(text, "mkhan: Fixed point 1.") && strings.Contains(text, "mkhan: Fixed point 4.") && strings.Contains(text, "Hide resolved")
	})
	text := earlier()
	if n := strings.Count(text, "RESOLVED"); n < 4 {
		t.Errorf("%d resolved chips, want one for each of the 4:\n%s", n, text)
	}
	if strings.Index(text, "Name the package") > strings.Index(text, "Point 1.") {
		t.Errorf("the open thread isn't first:\n%s", text)
	}
}
