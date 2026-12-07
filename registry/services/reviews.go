package services

import (
	"context"

	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
)

// ReviewsService is the review sessions' pull requests, as the review kind keeps them.
const ReviewsService = "reviews"

// Reviews are the review sessions' pull requests.
type Reviews interface {
	// PR is the pull request se reviews; "" for any other session.
	PR(se core.SessionState) string
	// Session is the session reviewing url: a live one before an archived one, then the newest.
	Session(url string) (core.Session, bool)
}

// ReviewedPR is the pull request se reviews, if the window has review sessions; "" for any other session.
func ReviewedPR(r registry.Contributions, se core.SessionState) string {
	if x, ok := registry.ServiceOf[Reviews](r, ReviewsService); ok {
		return x.PR(se)
	}
	return ""
}

// ReviewSession is the session reviewing url, if the window has review sessions.
func ReviewSession(r registry.Contributions, url string) (core.Session, bool) {
	if x, ok := registry.ServiceOf[Reviews](r, ReviewsService); ok {
		return x.Session(url)
	}
	return nil, false
}

// PRReviewsService gives a PR's reviewers' latest verdicts, as the review mirror last read its threads.
const PRReviewsService = "pr.reviews"

// PRReviews is the PRReviewsService.
type PRReviews interface {
	// Reviews are each reviewer of the PR at url in session id, by login: their latest verdict (registry.ReviewChanges,
	// ReviewApproved, ReviewStale or ReviewCommented), and whether the PR has changed since.
	Reviews(id core.SessionID, url string) map[string]registry.PRReviewer
}

// ReviewVerdicts are each reviewer's latest verdict on the PR at url in session id, from whichever plugin keeps them.
func ReviewVerdicts(r registry.Contributions, id core.SessionID, url string) map[string]registry.PRReviewer {
	if s, ok := registry.ServiceOf[PRReviews](r, PRReviewsService); ok {
		var out map[string]registry.PRReviewer
		registry.IgnorePanic(func() { out = s.Reviews(id, url) })
		return out
	}
	return nil
}

// ReviewRequestsService is the pull requests waiting on the user's review, as the Reviews page lists them.
const ReviewRequestsService = "review.requests"

// ReviewRequests is the ReviewRequestsService.
type ReviewRequests interface {
	// Waiting are the requests the Reviews page shows, filtered as it filters them (reviews.max_age, approved ones
	// gone), asked for afresh when its lists are older than it shows; read says every source answered. It blocks.
	Waiting(ctx context.Context) (reqs []registry.ReviewRequest, read bool)
}

// WaitingReviews are the requests the Reviews page shows, if the window has one.
func WaitingReviews(ctx context.Context, r registry.Contributions) ([]registry.ReviewRequest, bool) {
	if x, ok := registry.ServiceOf[ReviewRequests](r, ReviewRequestsService); ok {
		return x.Waiting(ctx)
	}
	return nil, false
}
