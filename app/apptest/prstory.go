package apptest

import (
	"strings"
	"testing"
	"time"

	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/integ/github/ghtest"
)

// PRStory plays a pull request's life on the fake GitHub from base: liam pushes three commits, CI
// fails on them (two checks), priya asks for changes, bob pushes a fix, CI passes and priya approves, over 80 minutes.
func PRStory(hub *ghtest.Server, repo string, n int, base time.Time) {
	at := func(m int) time.Time { return base.Add(time.Duration(m) * time.Minute) }
	hub.SetNow(at(0))
	for _, sha := range []string{"a1a1a1a", "a2a2a2a", "a3a3a3a"} {
		hub.PushCommit(repo, n, gh.PRCommit{SHA: sha, Author: "liam", Message: "feat: back off on 429"})
	}
	hub.SetChecks(repo, "a3a3a3a", gh.Check{ID: 1, Name: "test", Status: "completed", Conclusion: "failure", Completed: at(9)},
		gh.Check{ID: 2, Name: "lint", Status: "completed", Conclusion: "failure", Completed: at(8)})
	hub.SetNow(at(30))
	hub.AddReview(repo, n, gh.Review{User: "priya", State: gh.ReviewChangesRequested})
	hub.SetNow(at(50))
	hub.PushCommit(repo, n, gh.PRCommit{SHA: "b1b1b1b", Author: "bob", Message: "fix: cap the wait"})
	hub.SetChecks(repo, "b1b1b1b", gh.Check{ID: 3, Name: "test", Status: "completed", Conclusion: "success", Completed: at(58)})
	hub.SetNow(at(80))
	hub.AddReview(repo, n, gh.Review{User: "priya", State: gh.ReviewApproved})
}

// PRStoryLines are what a pull request's timeline says of PRStory, in order, after its opening.
var PRStoryLines = []string{"liam", "pushed 3 commits", "CI failed · 2 checks", "priya", "requested changes", "bob", "pushed a commit",
	"CI passed", "priya", "approved"}

// WantInOrder fails unless each of lines is in text, each after the one before.
func WantInOrder(t testing.TB, text string, lines []string) {
	t.Helper()
	from := 0
	for _, l := range lines {
		i := strings.Index(text[from:], l)
		if i < 0 {
			t.Fatalf("%q isn't after what comes before it:\n%s", l, text)
		}
		from += i + len(l)
	}
}

// TimelineText is the frame's text from a pull request's timeline's caption on.
func (s *Scene) TimelineText() string {
	text := s.Text()
	return text[max(strings.Index(text, "TIMELINE"), 0):]
}
