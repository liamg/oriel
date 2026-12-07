package review_test

import (
	"context"
	"testing"

	"github.com/liamg/oriel/app/kit/prui"
	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/registry"
)

// A reviewed PR's page says where it stands at a glance: Open, Approved once a reviewer approves, then Merged, which
// outranks the approval.
func TestAReviewedPRsBadgeSaysWhereItStands(t *testing.T) {
	s, _, hub, pr, id, _ := prReviewScene(t, false)
	s.Run("ship.pr.open", nil)
	s.Until("the PR open", func() bool { return s.Find("Pull request: Open") != nil })
	if s.Find("Pull request open") != nil {
		t.Error("an open PR's view is framed")
	}

	hub.AddReview("acme/api", pr.Number, gh.Review{User: "priya-k", State: gh.ReviewApproved})
	s.Run("review.threads.sync", registry.Args{"id": string(id)})
	s.Run("ship.pr.open", nil)
	s.Until("approved, the view framed so", func() bool {
		return s.Find("Pull request: Approved") != nil && s.Find("Pull request approved") != nil
	})

	hub.Merge("acme/api", pr.Number)
	s.Run("review.threads.sync", registry.Args{"id": string(id)})
	s.Run("ship.pr.open", nil)
	s.Until("merged, over the approval, the view framed so", func() bool {
		return s.Find("Pull request: Merged") != nil && s.Find("Pull request merged") != nil
	})
}

// An approval shows as Approved from the post on: a read of the PR begun before it, answering after, doesn't take it
// back to Needs re-review, the request it answered still on the PR as that read saw it.
func TestAnApprovalStaysApprovedThroughAReadBegunBeforeIt(t *testing.T) {
	s, _, hub, pr, id, _ := prReviewScene(t, false)
	s.Until("the Brief", func() bool { return s.Showing(prui.PRView) && s.Has("Start reading") })
	s.Run("review.send.open", registry.Args{"id": string(id)})
	s.Until("Submit review", func() bool { return s.Has("AS THE AUTHOR WILL SEE IT", "Post: Approve") })

	before, release := hub.HoldNextPRRead(t)
	s.Registry().Fire(context.Background(), "PrPushed", string(id), &prui.PrPushed{Session: string(id)}) // a sync: the PR is read again
	s.Midway(func() {
		s.Until("a read of the PR under way", func() bool { return closed(before) })
		s.ClickOn("Post: Approve ⌘↵")
		s.Until("approved", func() bool {
			return len(hub.Reviews("acme/api", pr.Number)) == 1 && s.Find("Pull request: Approved") != nil
		})
	})
	after, reread := hub.HoldNextPRRead(t)
	release()
	s.Midway(func() {
		s.Until("the earlier read answered, and the PR read again", func() bool { return closed(after) })
		s.Until("still approved", func() bool { return s.Find("Pull request: Approved") != nil })
		if s.Find("Pull request: Needs re-review") != nil {
			t.Error("the read begun before the approval took it back to Needs re-review")
		}
	})
	reread()
	s.Until("approved, as GitHub says", func() bool { return s.Find("Pull request: Approved") != nil })
}

func closed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}
