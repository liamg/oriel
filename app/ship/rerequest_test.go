package ship_test

import (
	"slices"
	"testing"

	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/registry"
)

// A reviewer who has reviewed the open PR has a button in the Reviews box that asks them to review it again, on the
// code host; one only asked, who hasn't reviewed yet, has none. Asked again, they're re-requested.
//
// ref:   github-rest/reviewers.json
// quote: "Requests reviews for a pull request from a given set of users and/or teams."
func TestReRequestAReviewFromAReviewer(t *testing.T) {
	s, _, hub, se, pr := raisedScene(t)
	hub.AddReview("acme/search-api", pr.Number, gh.Review{User: "priya-k", State: gh.ReviewChangesRequested})
	s.Run("ship.raise", registry.Args{"project": "search-api", "reviewers": []any{"jkowalski"}})
	shipSettle(s, t, "jkowalski asked", func() bool { return slices.Contains(hub.PRs("acme/search-api")[0].Reviewers, "jkowalski") })
	s.Run("ship.refresh", nil)
	s.Run("review.threads.sync", registry.Args{"id": string(se.ID)})
	s.Run("project.open", registry.Args{"project": "search-api"})
	s.Run("project.panel.toggle", registry.Args{"name": "pull-request"})
	s.Until("priya-k's changes and jkowalski waiting in the Reviews box", func() bool {
		return s.Find("priya-k changes") != nil && s.Find("jkowalski waiting") != nil
	})
	if s.Find("Re-request review from jkowalski") != nil {
		t.Error("a reviewer who hasn't reviewed yet can be re-requested")
	}

	s.ClickNode("Re-request review from priya-k")
	shipSettle(s, t, "priya-k asked again", func() bool { return slices.Contains(hub.PRs("acme/search-api")[0].Reviewers, "priya-k") })
	s.Run("review.threads.sync", registry.Args{"id": string(se.ID)})
	s.Until("priya-k re-requested", func() bool { return s.Find("priya-k re-requested") != nil })
	if s.Find("Re-request review from priya-k") != nil {
		t.Error("a reviewer already asked again is offered it again")
	}
}
