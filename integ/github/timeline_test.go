package github_test

import (
	"context"
	"testing"
	"time"

	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/integ/github/ghtest"
)

// A PR's timeline is one GraphQL read: its opening, then its commits (each with its checks rolled up: how many failed,
// when the last finished), reviews, comments and what happened to it, oldest first.
func TestPRTimeline(t *testing.T) {
	for _, transport := range []string{"http", "cli"} {
		t.Run(transport, func(t *testing.T) {
			s := ghtest.New(t)
			c := client(t, transport, s)
			repo := gh.Repo{Owner: "acme", Name: "api"}
			pr := s.AddPR("acme/api", gh.PR{Title: "back off on 429", Author: "liam", Head: "eng-2231", Base: "main"})
			s.PushCommit("acme/api", pr.Number, gh.PRCommit{SHA: "c1", Author: "liam", Message: "back off"})
			done := time.Date(2026, 10, 14, 9, 30, 0, 0, time.UTC)
			s.SetChecks("acme/api", "c1", gh.Check{ID: 1, Name: "test", Status: "completed", Conclusion: "failure", Completed: done},
				gh.Check{ID: 2, Name: "lint", Status: "completed", Conclusion: "success", Completed: done.Add(-time.Minute)})
			s.AddReview("acme/api", pr.Number, gh.Review{User: "priya-k", State: gh.ReviewChangesRequested})
			s.Merge("acme/api", pr.Number)

			got, err := c.PRTimeline(context.Background(), repo, pr.Number)
			if err != nil {
				t.Fatal(err)
			}
			var types []string
			for _, e := range got {
				types = append(types, e.Type)
			}
			if len(got) != 4 || got[0].Type != gh.EventOpened || got[0].Actor != "liam" || got[1].Type != gh.EventCommit ||
				got[2].Type != gh.EventReview || got[3].Type != gh.EventMerged {
				t.Fatalf("the timeline's events: %v\n%+v", types, got)
			}
			if cm := got[1]; cm.SHA != "c1" || cm.Actor != "liam" || cm.Text != "back off" || cm.CI != "FAILURE" || cm.Failed != 1 || !cm.CIAt.Equal(done) {
				t.Errorf("the commit: %+v", cm)
			}
			if rv := got[2]; rv.Actor != "priya-k" || rv.State != gh.ReviewChangesRequested || rv.At.IsZero() || rv.URL == "" {
				t.Errorf("the review: %+v", rv)
			}
			if m := got[3]; m.Text != "main" || m.At.IsZero() {
				t.Errorf("the merge: %+v", m)
			}
		})
	}
}
