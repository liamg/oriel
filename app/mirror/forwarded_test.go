package mirror_test

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/apptest/rig"
	"github.com/liamg/oriel/core"
	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/integ/github/ghtest"
	"github.com/liamg/oriel/registry"
)

// draftedThread is a ShipScene whose search-api PR has a reviewer's thread, mirrored, with the agent's draft replies
// in it, one for each body.
type draftedThread struct {
	s      *apptest.Scene
	hub    *ghtest.Server
	se     core.SessionState
	pr     gh.PR
	root   gh.ReviewComment
	tid    core.ThreadID
	apiDir string
}

func newDraftedThread(t *testing.T, bodies ...string) draftedThread {
	t.Helper()
	var replies []map[string]any
	for _, b := range bodies {
		replies = append(replies, map[string]any{"outgoing": b})
	}
	return newRepliedThread(t, replies...)
}

// newRepliedThread is newDraftedThread with the agent's replies as the reply tool takes them, less their thread.
func newRepliedThread(t *testing.T, replies ...map[string]any) draftedThread {
	t.Helper()
	s, lw, hub, se, _ := apptest.ShipScene(t)
	x := mirrorOf(s)
	ag := lw.Fake.WaitStarted(t)
	ag.WaitSent(t)
	ag.Emit(agent.TurnStart{})
	rig.Answered(t, s.Store(), ag)
	ag.Emit(agent.TurnEnd{})
	apiDir := apptest.ProjectDir(se, "search-api")
	rig.WriteFiles(t, apiDir, map[string]string{"internal/api/usage/handler.go": "package usage\n\nfunc Handle() int { return 2 }\n"})
	var branch string
	for _, p := range se.Projects {
		if p.Name == "search-api" {
			branch = p.Branch
		}
	}
	pr := hub.AddPR("acme/search-api", gh.PR{Title: "feat(api): usage", Head: branch, Base: "main"})
	root := hub.AddReviewComment("acme/search-api", pr.Number, gh.ReviewComment{User: "priya-k", Association: "MEMBER",
		Path: "internal/api/usage/handler.go", Line: 3, Body: "Can this return an error instead?"})
	s.Run("review.threads.sync", nil)
	var tid core.ThreadID
	s.Until("the mirrored thread", func() bool {
		x.Wait()
		sess, _ := s.Store().State().Session(se.ID)
		for _, th := range sess.Snapshot().Threads {
			if th.Origin == core.OriginCodeHost && th.Hosted.Key == strconv.FormatInt(root.ID, 10) {
				tid = th.ID
			}
		}
		return tid != ""
	})
	ag.WaitSent(t)
	for _, r := range replies {
		r["thread"] = string(tid)
		ag.Call(t, "reply", r)
	}
	rig.Answered(t, s.Store(), ag)
	ag.Emit(agent.TurnEnd{})
	return draftedThread{s: s, hub: hub, se: se, pr: pr, root: root, tid: tid, apiDir: apiDir}
}

// prTab opens the PR's tab in Ship and answers its text once it shows the review.
func (d draftedThread) prTab() string {
	d.s.T.Helper()
	d.s.Run("ship.refresh", nil)
	d.s.Run("ship.pr.open", registry.Args{"project": "search-api"})
	d.s.Until("the PR tab's review", func() bool { d.s.Quiet(); return strings.Contains(d.s.Text(), "REVIEW · 1 THREAD") })
	return d.s.Text()
}

// threadInDiff opens the thread's file, where the thread shows between its lines.
func (d draftedThread) threadInDiff() {
	d.s.T.Helper()
	d.s.Run("diff.open", registry.Args{"root": d.apiDir, "file": "internal/api/usage/handler.go"})
	d.s.Until("the thread in the diff", func() bool { d.s.Quiet(); return strings.Contains(d.s.Text(), "Can this return an error instead?") })
}

// A thread with the agent's draft and no reply sent yet has it to forward: the PR tab counts it, and the thread offers
// ↗ Forward.
func TestADraftWithNoReplyIsToForward(t *testing.T) {
	d := newDraftedThread(t, "Agreed: `Handle` now returns an error.")
	if f := d.prTab(); !strings.Contains(f, "1 draft reply to forward") {
		t.Errorf("the PR tab doesn't count the draft:\n%s", f)
	}
	d.threadInDiff()
	d.s.WantFrame("draft · not sent", "↗ Forward to GitHub")
}

// Once one of the agent's drafts in a thread is forwarded, the thread has nothing left to forward: the other draft
// stays to read, marked superseded, with no ↗ Forward, and the PR tab counts no drafts. The forward is busy until it
// shows that.
func TestForwardingOneDraftSettlesTheThread(t *testing.T) {
	d := newDraftedThread(t, "Agreed: `Handle` now returns an error.", "Also: the handler logs the bad config.")
	if f := d.prTab(); !strings.Contains(f, "2 draft replies to forward") {
		t.Fatalf("the PR tab before the forward:\n%s", f)
	}
	d.threadInDiff()
	s := d.s
	s.Submits("the forward", func() { s.ClickOn("↗ Forward to GitHub") },
		func() bool {
			return strings.Contains(s.Text(), "↗ Forward to GitHub") && !strings.Contains(s.Text(), "Forwarding")
		},
		func() bool { mirrorOf(s).Wait(); return strings.Contains(s.Text(), "✓ sent to GitHub") })
	s.WantFrame("✓ sent to GitHub", "not sent · superseded: a reply has gone to GitHub since")
	if n := len(ghPosts(d.hub)); n != 1 {
		t.Errorf("%d posts to GitHub, want 1", n)
	}
	if f := d.prTab(); strings.Contains(f, "to forward") {
		t.Errorf("the PR tab still counts a draft:\n%s", f)
	}
	if err := s.Host().Run(context.Background(), "review.draft.forward", registry.Args{"thread": string(d.tid)}); err == nil {
		t.Error("the superseded draft was forwarded too")
	}
}

// When you reply in the thread on GitHub yourself, the agent's draft is superseded once the reply's read: nothing to
// forward, in the thread or on the PR tab.
func TestYourReplyOnGitHubSettlesTheThread(t *testing.T) {
	d := newDraftedThread(t, "Agreed: `Handle` now returns an error.")
	if f := d.prTab(); !strings.Contains(f, "1 draft reply to forward") {
		t.Fatalf("the PR tab before your reply:\n%s", f)
	}
	d.hub.AddReviewComment("acme/search-api", d.pr.Number, gh.ReviewComment{User: "you", Association: "OWNER", InReplyTo: d.root.ID,
		Body: "Fixed: it returns an error now."})
	d.s.Run("review.threads.sync", nil)
	d.s.Until("your reply read", func() bool {
		mirrorOf(d.s).Wait()
		return strings.Contains(d.s.Text(), "Fixed: it returns an error now.")
	})
	if f := d.s.Text(); strings.Contains(f, "to forward") {
		t.Errorf("the PR tab still counts a draft:\n%s", f)
	}
	d.threadInDiff()
	d.s.WantFrame("not sent · superseded: a reply has gone to GitHub since")
	if strings.Contains(d.s.Text(), "↗ Forward to GitHub") {
		t.Error("the thread still offers Forward")
	}
}

// A reply on a reviewer's thread with nothing for them is a note to you: not a draft, with no Forward, and the PR tab
// neither counts it nor shows it among what's on GitHub.
func TestANoteOnAReviewersThreadIsNotForwarded(t *testing.T) {
	d := newRepliedThread(t, map[string]any{"body": "Handle can't fail today: nothing to change.", "no_outgoing": true})
	f := d.prTab()
	if strings.Contains(f, "to forward") || strings.Contains(f, "nothing to change") {
		t.Errorf("the PR tab shows the note as a draft or as posted:\n%s", f)
	}
	d.threadInDiff()
	d.s.WantFrame("Handle can't fail today: nothing to change.")
	if f := d.s.Text(); strings.Contains(f, "Forward to GitHub") || strings.Contains(f, "draft · not sent") || strings.Contains(f, "FOR @PRIYA-K") {
		t.Errorf("the note offers a forward:\n%s", f)
	}
}

// Forward and resolve posts the draft, then resolves the thread, in Oriel and on GitHub.
func TestForwardAndResolve(t *testing.T) {
	d := newDraftedThread(t, "Agreed: `Handle` now returns an error.")
	d.threadInDiff()
	s := d.s
	s.WantFrame("↗ Forward to GitHub", "Forward and resolve")
	s.ClickOn("Forward and resolve")
	s.Until("the forward and the resolve", func() bool {
		mirrorOf(s).Wait()
		sess, _ := s.Store().State().Session(d.se.ID)
		th, _ := sess.Snapshot().Thread(d.tid)
		return th.Status == core.ThreadResolved && d.hub.Resolved(d.root.ID)
	})
	if n := len(ghPosts(d.hub)); n != 1 {
		t.Errorf("%d posts to GitHub, want 1", n)
	}
	cs := d.hub.ReviewComments("acme/search-api", d.pr.Number)
	if last := cs[len(cs)-1]; last.Body != "Agreed: `Handle` now returns an error." || last.User != "you" {
		t.Errorf("on GitHub: %+v", last)
	}
}
