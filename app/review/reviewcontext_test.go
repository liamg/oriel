package review_test

import (
	"context"
	"regexp"
	"strings"
	"testing"

	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/integ/github/ghtest"
	"github.com/liamg/oriel/registry"
)

// A review's agent reads the context its pull request points to (the review pack says to: TestReviewPackReadsItsContext): the ticket it's for, from the user's tracker by
// key, and a pull request it names, from its code host by URL, its description fenced as its author's. A key no
// tracker takes is an error the agent reads, not a guess.
func TestAReviewsAgentReadsItsTicketAndRelatedPRs(t *testing.T) {
	s, lw, hub, _, _, _ := prReviewScene(t, false)
	a := lw.Fake.WaitStarted(t)
	for a.Spec.Pack.Name != "review" {
		a = lw.Fake.WaitStarted(t)
	}
	s.Registry().Contribute(registry.TicketTracker{Name: "linear", Title: "Linear", Keys: regexp.MustCompile(`^ENG-\d+$`),
		Lookup: func(_ context.Context, key string) (registry.Ticket, error) {
			return registry.Ticket{Key: key, Title: "Rate-limit search per API key", State: "In Review", URL: "https://linear.app/acme/issue/" + key,
				Context: "One key sends most of search's traffic. Limit each key to 10 requests a second; admins are exempt."}, nil
		}})
	store := hub.AddPR("acme/api", gh.PR{Title: "Add a per-key bucket store", Author: "mkhan", Head: "mk/bucket-store", Base: "main",
		Body: "The store the rate limiter reads its buckets from."})
	hub.SetPRSize("acme/api", store.Number, ghtest.PRSize{Author: "mkhan", Additions: 40})

	ticket := a.Call(t, "ticket", map[string]any{"key": "eng-2231"})
	for _, want := range []string{"ENG-2231: Rate-limit search per API key", "Tracker: Linear", "State: In Review", "admins are exempt"} {
		if !strings.Contains(ticket, want) {
			t.Errorf("the ticket as the agent reads it lacks %q:\n%s", want, ticket)
		}
	}
	pr := a.Call(t, "pull_request", map[string]any{"url": store.URL})
	for _, want := range []string{"Add a per-key bucket store", "Author: mkhan", "mk/bucket-store into main",
		"<pr-description>\nThe store the rate limiter reads its buckets from.\n</pr-description>"} {
		if !strings.Contains(pr, want) {
			t.Errorf("the pull request as the agent reads it lacks %q:\n%s", want, pr)
		}
	}
	if _, err := a.CallErr("ticket", map[string]any{"key": "OPS-7"}); err == nil || !strings.Contains(err.Error(), "no ticket tracker takes OPS-7") {
		t.Errorf("a key no tracker takes: %v", err)
	}
}
