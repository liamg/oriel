package mirror

import (
	"testing"

	"github.com/liamg/oriel/registry"
)

// A reviewer's approval or changes stands over a later comment of theirs; a thread with no reviewer counts for none.
func TestReviewStatesKeepAVerdictOverAComment(t *testing.T) {
	got := verdicts([]registry.ReviewThread{
		{Reviewer: "ana", State: registry.ReviewApproved}, {Reviewer: "ana", State: registry.ReviewCommented},
		{Reviewer: "bo", State: registry.ReviewCommented}, {Reviewer: "bo", State: registry.ReviewChanges},
		{Reviewer: "cy", State: registry.ReviewCommented}, {Reviewer: "", State: registry.ReviewApproved},
	})
	want := map[string]registry.ReviewState{"ana": registry.ReviewApproved, "bo": registry.ReviewChanges, "cy": registry.ReviewCommented}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k].State != v {
			t.Errorf("%s: got %q, want %q", k, got[k].State, v)
		}
	}
}

// The conversation's reviewers say whose latest review the PR has changed since: that stands over a thread of theirs
// that doesn't say.
func TestReviewStatesSayWhoseReviewIsBehind(t *testing.T) {
	got := verdicts([]registry.ReviewThread{
		{Reviewer: "ana", State: registry.ReviewChanges},
		{Reviewers: []registry.PRReviewer{{Login: "ana", State: registry.ReviewChanges, Behind: true}, {Login: "bo", State: registry.ReviewApproved}}},
	})
	if r := got["ana"]; r.State != registry.ReviewChanges || !r.Behind {
		t.Errorf("ana: got %+v, want changes, behind", r)
	}
	if r := got["bo"]; r.State != registry.ReviewApproved || r.Behind {
		t.Errorf("bo: got %+v, want approved, not behind", r)
	}
}
