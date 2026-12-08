package assistant_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/assistant"
	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/integ/github/ghtest"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
)

// With reviews waiting and none from you for an hour, Ori names the one to do first, who asked, and how many wait,
// with no agent turn. A review you send puts the hour back to the start.
func TestOriNudgesAfterAnHourWithNoReview(t *testing.T) {
	hub := ghtest.New(t)
	hub.SetNow(asstNow.Add(-3 * time.Hour))
	first := hub.AddPR("acme/api", gh.PR{Title: "retry transient 502s", Author: "maria", Reviewers: []string{"you"}})
	hub.SetNow(asstNow.Add(-time.Hour))
	hub.AddPR("acme/api", gh.PR{Title: "tidy the request logs", Author: "bob", Reviewers: []string{"you"}})
	s, lw, _ := assistantScene(t, hub, nil, nil)
	for o, v := range map[string]bool{"assistant.remarks": true, "assistant.prep": false, "assistant.retro": false} {
		if err := s.Registry().Options().Set(o, registry.LayerUser, registry.At{}, v); err != nil {
			t.Fatal(err)
		}
	}
	asst := assistantOf(s)
	step := assistant.BubbleFor - time.Second // shorter than a bubble stays: none comes and goes unseen
	// up is the nudge's bubble once it comes up, the clock moving a step at a time up to limit.
	up := func(limit time.Duration) string {
		for d := time.Duration(0); d < limit; d += step {
			if b := asst.Bubble(); strings.Contains(b, "wants your review") {
				return b
			}
			s.Advance(step)
			s.Quiet()
			s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: render.Point{X: 400, Y: 400 + float32(d/step%2)}})
			s.Frame()
		}
		return ""
	}
	dismiss := func(q string) {
		s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: apptest.Centre(s.Node(strings.ReplaceAll(q, "**", "")).Bounds)})
		s.Frame()
		if !s.Has("Review #") {
			t.Errorf("no review button on %q", q)
		}
		s.ClickNode("Dismiss")
	}
	s.Quiet()
	if q := up(55 * time.Minute); q != "" {
		t.Fatalf("a nudge before the hour: %q", q)
	}
	q := up(20 * time.Minute)
	if !strings.Contains(q, "**maria** wants your review of **acme/api#"+strconv.Itoa(first.Number)+"**: retry transient 502s, waiting ") ||
		!strings.Contains(q, "2 reviews wait on you in all.") {
		t.Fatalf("the nudge: %q", q)
	}
	if len(lw.Fake.Started) != 0 {
		t.Error("the nudge ran an agent turn")
	}
	if !strings.Contains(asst.Topics(), fmt.Sprintf("#%d · reviews waiting", first.Number)) {
		t.Errorf("its thread: %q", asst.Topics())
	}
	dismiss(q)

	if q := up(40 * time.Minute); q != "" {
		t.Fatalf("a nudge again within the hour: %q", q)
	}
	hub.AddReview("acme/api", first.Number, gh.Review{User: "you", State: "COMMENTED", Body: "looks fine"})
	if q := up(50 * time.Minute); q != "" {
		t.Fatalf("a nudge within the hour after a review: %q", q)
	}
	q = up(25 * time.Minute)
	if !strings.Contains(q, "**bob** wants your review of **acme/api#") || strings.Contains(q, "in all") {
		t.Errorf("the next nudge: %q", q)
	}
}
