package ship_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/integ/github/ghtest"
	"github.com/liamg/oriel/registry"
)

// reviewedAndPushed is a raised PR that priya-k asked changes of, sam approved and jsato commented on, then a push
// of fixes: GitHub has taken each off the PR's requested reviewers as they reviewed.
func reviewedAndPushed(t *testing.T) (*apptest.Scene, *ghtest.Server, core.SessionState) {
	s, _, hub, se, pr := raisedScene(t)
	first, fixes := strings.Repeat("1", 40), strings.Repeat("2", 40)
	hub.AddCommit("acme/search-api", pr.Number, first)
	hub.AddReview("acme/search-api", pr.Number, gh.Review{User: "priya-k", State: gh.ReviewChangesRequested, Commit: first})
	hub.AddReview("acme/search-api", pr.Number, gh.Review{User: "sam", State: gh.ReviewApproved, Commit: first})
	hub.AddReview("acme/search-api", pr.Number, gh.Review{User: "jsato", State: gh.ReviewCommented, Commit: first})
	hub.AddCommit("acme/search-api", pr.Number, fixes)
	s.Run("ship.refresh", nil)
	s.Run("review.threads.sync", registry.Args{"id": string(se.ID)})
	return s, hub, se
}

// offersAgain says each of who has Re-request review beside their name.
func offersAgain(s *apptest.Scene, who ...string) bool {
	for _, w := range who {
		if s.Find("Re-request review from "+w) == nil {
			return false
		}
	}
	return true
}

// Every view that lists a PR's reviewers puts Re-request review beside each who has reviewed and isn't asked now,
// whatever they said and whether or not the PR has changed since, as GitHub's sidebar does: the PR tab's reviewers
// and the Ship page's.
//
// ref:   github-rest/reviewers.json
// quote: "Requests reviews for a pull request from a given set of users and/or teams."
func TestReRequestBesideEachReviewerWhoReviewed(t *testing.T) {
	s, _, _ := reviewedAndPushed(t)
	s.Run("ship.pr.open", registry.Args{"project": "search-api"})
	s.Until("Re-request review beside each reviewer in the PR tab", func() bool {
		return s.Find("Copy link") != nil && offersAgain(s, "priya-k", "sam", "jsato") && s.Find("priya-k changes · changed since") != nil
	})
	s.Run("ship.open", nil)
	s.Until("Re-request review beside each reviewer on the Ship page", func() bool {
		return s.Find("Copy link") == nil && offersAgain(s, "priya-k", "sam", "jsato")
	})
}

// Asked again from beside their name, a reviewer's row says it's asking until the PR's read shows them asked, then
// re-review (an approval no longer stands once its reviewer is asked again), with nothing left to ask: never the button again, nor their old verdict, on the way. The code host
// has them among the PR's requested reviewers.
//
// ref:   github-rest/reviewers.json
// quote: "Requests reviews for a pull request from a given set of users and/or teams."
func TestReRequestFromBesideAReviewerShowsBusyUntilAsked(t *testing.T) {
	s, hub, se := reviewedAndPushed(t)
	x := shipOf(s)
	s.Run("ship.pr.open", registry.Args{"project": "search-api"})
	s.Until("sam's Re-request review", func() bool { return offersAgain(s, "sam") })
	s.Submits("asking sam again", func() { s.ClickNode("Re-request review from sam") },
		func() bool { return offersAgain(s, "sam") || s.Find("sam re-review · changed since") != nil },
		func() bool { return x.Doing(se.ID, "search-api") == "" && s.Find("sam re-review") != nil })
	if asked := hub.PRs("acme/search-api")[0].Reviewers; !slices.Contains(asked, "sam") || slices.Contains(asked, "priya-k") {
		t.Errorf("asked %v, want sam alone", asked)
	}
	if !offersAgain(s, "priya-k", "jsato") {
		t.Errorf("asking sam took the others' Re-request review away:\n%s", s.FullText())
	}
}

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
	s.Run("navigator.tool.open", registry.Args{"name": "pull-request"})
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

// Once the PR has changed since a reviewer looked, whatever they said, the Ship page says so on its reviewers' line and
// offers Re-request review, which asks each of them again; so does the session's strip, as its next step. One who
// reviewed the PR as it is now isn't asked, nor is its author, whose replies in its review threads GitHub keeps as
// reviews.
//
// ref:   github-rest/reviewers.json
// quote: "Requests reviews for a pull request from a given set of users and/or teams."
func TestReRequestReviewOnceThePRHasChanged(t *testing.T) {
	s, _, hub, se, pr := raisedScene(t)
	first, fixes := strings.Repeat("1", 40), strings.Repeat("2", 40)
	hub.AddCommit("acme/search-api", pr.Number, first)
	hub.AddReview("acme/search-api", pr.Number, gh.Review{User: "priya-k", State: gh.ReviewChangesRequested, Commit: first})
	hub.AddReview("acme/search-api", pr.Number, gh.Review{User: "sam", State: gh.ReviewApproved, Commit: first})
	hub.AddReview("acme/search-api", pr.Number, gh.Review{User: "you", State: gh.ReviewCommented, Commit: first}) // a reply of yours
	hub.AddCommit("acme/search-api", pr.Number, fixes)
	hub.AddReview("acme/search-api", pr.Number, gh.Review{User: "jsato", State: gh.ReviewCommented, Commit: fixes})
	s.Run("ship.refresh", nil)
	s.Run("review.threads.sync", registry.Args{"id": string(se.ID)})
	s.Run("ship.open", nil)
	s.Until("the reviewers whose review is behind, on the Ship page", func() bool {
		return s.Find("priya-k changes · changed since") != nil && s.Find("sam re-review · changed since") != nil && s.Find("jsato commented") != nil
	})
	strip := "Re-request review · search-api ⌘↵" // the session has two projects
	if s.Find("Re-request review") == nil || s.Find(strip) == nil {
		t.Fatalf("no Re-request review on the Ship page and in the strip:\n%s", s.FullText())
	}

	s.ClickNode(strip)
	shipSettle(s, t, "priya-k and sam asked again", func() bool {
		asked := hub.PRs("acme/search-api")[0].Reviewers
		return slices.Contains(asked, "priya-k") && slices.Contains(asked, "sam")
	})
	if asked := hub.PRs("acme/search-api")[0].Reviewers; slices.Contains(asked, "jsato") || slices.Contains(asked, "you") {
		t.Errorf("asked %v: jsato reviewed the PR as it is, and you wrote it", asked)
	}
	if s.Find("you commented · changed since") != nil || s.Find("you commented") != nil {
		t.Error("the PR's author is listed among its reviewers")
	}
	s.Run("ship.refresh", nil)
	s.Run("review.threads.sync", registry.Args{"id": string(se.ID)})
	s.Until("both re-requested, and nothing left to ask", func() bool {
		return s.Find("priya-k re-requested") != nil && s.Find(strip) == nil && s.Find("Re-request review") == nil
	})
}
