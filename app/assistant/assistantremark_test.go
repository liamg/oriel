package assistant_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/apptest/rig"
	"github.com/liamg/oriel/app/assistant"
	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/registry"
)

// A session comes to need you, then its PR merges, then another: the face turns to it and goes amber, but Ori says
// nothing about what needs you (its dialog already does); it speaks up about the merge, in a bubble beside the buddy
// that says what the merge means for the plan, and about the next merge only once the remark gap has passed.
const typingPause = 3 * time.Second

func TestOriRemarksOnAMerge(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	if err := s.Registry().Options().Set("assistant.remarks", registry.LayerUser, registry.At{}, true); err != nil {
		t.Fatal(err)
	}
	s.Run("session.start", registry.Args{"kind": "work", "name": "rate-limit", "provider": "fake", "repos": []string{lw.Repo}})
	work := lw.Fake.WaitStarted(t)
	id := apptest.Named(s.Store().State(), "rate-limit")
	assistantOf(s).SetClock(s.NowClock())
	s.Frame()

	work.Ask(agent.Permission{ID: "p1", Tool: "Bash", Summary: "make e2e", Input: rig.ToolInput(map[string]string{"command": "make e2e"})})
	s.Until("the face to turn and go amber", func() bool {
		s.Frame()
		f := assistantOf(s).Face()
		return f.Alert && f.Look == string(id)
	})
	s.Quiet()
	if n := len(lw.Fake.Started); n != 0 {
		t.Fatalf("a permission started %d turns of Ori's: its dialog already says so", n)
	}

	merge := func(n int, title string) {
		url := fmt.Sprintf("https://github.com/acme/api/pull/%d", n)
		s.Registry().Fire(context.Background(), "PrMerged", url, &prui.PrMerged{Session: string(id), Project: "api", Ticket: "ENG-212",
			Number: n, URL: url, Title: title})
	}
	merge(4410, "Rate-limit the search endpoint")
	s.Frame()
	if f := assistantOf(s).Face(); !f.Happy || f.Look != string(id) {
		t.Errorf("after the merge the face is %+v", f)
	}
	ua := lw.Fake.WaitStarted(t)
	in := ua.WaitSent(t)
	if !strings.Contains(in.Text, ", remark] ") || !strings.Contains(in.Text, "merged") || !strings.Contains(in.Text, "ENG-212") ||
		strings.Contains(in.Text, "needs you") {
		t.Fatalf("the merge's remark: %q", in.Text)
	}
	// It comes while the user types: it waits for a lull.
	s.Type("j")
	ua.Emit(agent.TurnStart{})
	if _, err := settleCall(t, s, asstCall(ua, "reply", map[string]any{
		"text": "**#4410 merged**: that was the last open piece of the rate-limit plan. The api session can ship once its CI is green."})); err != nil {
		t.Fatal(err)
	}
	ua.Emit(agent.TurnEnd{})
	s.Quiet()
	if assistantOf(s).Bubble() != "" {
		t.Fatal("a bubble while the user types")
	}
	s.Advance(assistant.LullIdle)
	if assistantOf(s).Bubble() != "" {
		t.Fatal("a merge's bubble while a session waits on you")
	}
	s.ClickText("Allow once") // nothing waits on you now: a lull
	// A second at a time: a bubble is up for only 12s.
	s.Until("the remark", func() bool {
		s.Advance(time.Second)
		s.Frame()
		return strings.Contains(assistantOf(s).Bubble(), "rate-limit plan")
	})
	s.WantFrame("#4410 merged", "rate-limit plan")
	if assistantOf(s).Open() {
		t.Error("the remark opened Ori's window")
	}

	// The next merge waits for the gap since the last remark.
	merge(4411, "Document the limits")
	s.Advance(time.Minute)
	for range 3 {
		s.Frame()
		select {
		case in := <-ua.Sent:
			t.Fatalf("a remark before the gap: %q", in.Text)
		default:
		}
	}
	s.Advance(5 * time.Minute)
	s.Quiet()
	if in := ua.WaitSent(t); !strings.Contains(in.Text, "#4411") {
		t.Fatalf("the next merge's remark: %q", in.Text)
	}
}
