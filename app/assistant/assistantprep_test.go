package assistant_test

import (
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/agent/agenttest"
	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/integ/github/ghtest"
	"github.com/liamg/oriel/registry"
)

// A review asked of the user gets a read from Ori, in a topic of its own, with a link to review it; once.
func TestOriPreparesAReview(t *testing.T) {
	hub := ghtest.New(t)
	hub.SetNow(asstNow.Add(-900 * 24 * time.Hour)) // past reviews.max_age: the Reviews page leaves it out, so Ori does
	hub.AddPR("acme/api", gh.PR{Title: "bump the ancient vendor tree", Author: "old", Reviewers: []string{"you"}})
	hub.SetNow(asstNow.Add(-time.Hour))
	hub.AddPR("acme/api", gh.PR{Title: "retry transient 502s", Author: "maria", Reviewers: []string{"you"}})
	s, lw, _ := assistantScene(t, hub, nil, nil)
	for o, v := range map[string]bool{"assistant.remarks": true, "assistant.retro": false} {
		if err := s.Registry().Options().Set(o, registry.LayerUser, registry.At{}, v); err != nil {
			t.Fatal(err)
		}
	}
	var ua *agenttest.FakeSession
	s.Until("the prep", func() bool {
		s.Frame()
		select {
		case ua = <-lw.Fake.Started:
			return true
		default:
			return false
		}
	})
	in := ua.WaitSent(t)
	if text := ua.Spec.Prompt + in.Text; !strings.Contains(text, "review prep: acme/api#") || !strings.Contains(text, "retry transient 502s, by maria, asks for the user's review") ||
		!strings.Contains(text, `"Review #`) {
		t.Fatalf("the prep's turn: %q", text)
	}
	if strings.Contains(ua.Spec.Prompt+in.Text, "ancient vendor tree") {
		t.Errorf("Ori raised a request the Reviews page filters out: %q", in.Text)
	}
	if !strings.Contains(assistantOf(s).Topics(), "· review prep") {
		t.Errorf("its topic: %s", assistantOf(s).Topics())
	}
}
