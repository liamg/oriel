package github_test

import (
	"context"
	"testing"

	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/integ/github/ghtest"
)

// A PR's review read as Oriel mirrors it (line comments and their replies, reviews and their states, the
// conversation, resolved threads, org membership), and the user's replies posted, over the REST API and through gh.
func TestReviewMirrorReads(t *testing.T) {
	for _, transport := range []string{"http", "cli"} {
		t.Run(transport, func(t *testing.T) {
			s := ghtest.New(t)
			c := client(t, transport, s)
			ctx := context.Background()
			pr := s.AddPR("acme/api", gh.PR{Title: "feat: round", Head: "pricing-rounding", Base: "main"})
			root := s.AddReviewComment("acme/api", pr.Number, gh.ReviewComment{User: "priya-k", Association: "MEMBER", Path: "round.go", Line: 80,
				Body: "Can this return an error instead?"})
			s.AddReviewComment("acme/api", pr.Number, gh.ReviewComment{User: "jkowalski", InReplyTo: root.ID, Body: "+1"})
			s.AddReview("acme/api", pr.Number, gh.Review{User: "priya-k", State: gh.ReviewChangesRequested, Body: "A few things."})
			s.AddReview("acme/api", pr.Number, gh.Review{User: "jkowalski", State: gh.ReviewApproved})
			s.AddReview("acme/api", pr.Number, gh.Review{User: "priya-k", State: gh.ReviewCommented, Body: "and a nit"})
			s.AddIssueComment("acme/api", pr.Number, gh.IssueComment{User: "bo", Body: "When does this ship?"})
			s.Resolve(root.ID, true)
			s.AddMember("acme", "priya-k")

			rc, err := c.ReviewComments(ctx, acme, pr.Number)
			if err != nil {
				t.Fatal(err)
			}
			if len(rc) != 2 || rc[0].User != "priya-k" || rc[0].Path != "round.go" || rc[0].Line != 80 || rc[0].Side != "RIGHT" ||
				rc[0].Association != "MEMBER" || rc[1].InReplyTo != root.ID || rc[1].Line != 80 {
				t.Fatalf("review comments %+v", rc)
			}
			rs, err := c.Reviews(ctx, acme, pr.Number)
			if err != nil || len(rs) != 3 {
				t.Fatalf("reviews %+v, %v", rs, err)
			}
			states := gh.ReviewStates(rs)
			if states["priya-k"] != gh.ReviewChangesRequested || states["jkowalski"] != gh.ReviewApproved {
				t.Errorf("a comment after changes requested leaves them requested: %v", states)
			}
			ic, err := c.IssueComments(ctx, acme, pr.Number)
			if err != nil || len(ic) != 1 || ic[0].Body != "When does this ship?" {
				t.Fatalf("conversation %+v, %v", ic, err)
			}
			res, err := c.ResolvedThreads(ctx, acme, pr.Number)
			if err != nil || !res[root.ID] {
				t.Fatalf("resolved %v, %v", res, err)
			}
			if ok, err := c.OrgMember(ctx, "acme", "priya-k"); !ok || err != nil {
				t.Errorf("priya-k in acme: %v, %v", ok, err)
			}
			if ok, err := c.OrgMember(ctx, "acme", "bo"); ok || err != nil {
				t.Errorf("bo in acme: %v, %v", ok, err)
			}

			if err := c.ResolveThread(ctx, acme, pr.Number, root.ID, false); err != nil || s.Resolved(root.ID) {
				t.Fatalf("reopening the thread: %v, resolved %v", err, s.Resolved(root.ID))
			}
			if err := c.ResolveThread(ctx, acme, pr.Number, root.ID, true); err != nil || !s.Resolved(root.ID) {
				t.Fatalf("resolving the thread: %v, resolved %v", err, s.Resolved(root.ID))
			}
			if err := c.ResolveThread(ctx, acme, pr.Number, 999999, true); err == nil {
				t.Error("resolved a thread that isn't there")
			}

			r, err := c.ReplyReview(ctx, acme, pr.Number, root.ID, "Agreed.")
			if err != nil || r.ID == 0 || r.InReplyTo != root.ID || r.User != "you" {
				t.Fatalf("reply %+v, %v", r, err)
			}
			ic2, err := c.Comment(ctx, acme, pr.Number, "Next week.")
			if err != nil || ic2.ID == 0 || ic2.User != "you" {
				t.Fatalf("comment %+v, %v", ic2, err)
			}
			if n := len(s.ReviewComments("acme/api", pr.Number)); n != 3 {
				t.Errorf("%d review comments after the reply", n)
			}
		})
	}
}

func TestReviewStatesDismissed(t *testing.T) {
	got := gh.ReviewStates([]gh.Review{{User: "a", State: gh.ReviewChangesRequested}, {User: "a", State: gh.ReviewDismissed}, {User: "b", State: gh.ReviewCommented}})
	if _, ok := got["a"]; ok || got["b"] != gh.ReviewCommented {
		t.Errorf("states %v", got)
	}
}

// A reviewer's latest review, whatever it said, is behind once it's of a commit other than the PR's head: Oriel's rule,
// as Stale is. A dismissed one or one still pending doesn't count, and one whose commit the host didn't give is taken
// as current.
func TestReviewedBehind(t *testing.T) {
	old, head := "1111111", "2222222"
	got := gh.ReviewedBehind([]gh.Review{
		{User: "a", State: gh.ReviewChangesRequested, Commit: old},
		{User: "b", State: gh.ReviewApproved, Commit: old}, {User: "b", State: gh.ReviewCommented, Commit: head},
		{User: "c", State: gh.ReviewCommented, Commit: old}, {User: "c", State: gh.ReviewPending, Commit: head},
		{User: "d", State: gh.ReviewApproved},
	}, head)
	want := map[string]bool{"a": true, "b": false, "c": true, "d": false}
	for who, behind := range want {
		if got[who] != behind {
			t.Errorf("%s: behind %v, want %v (%v)", who, got[who], behind, got)
		}
	}
}
