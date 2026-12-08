package assistant_test

import (
	"context"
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

// A session comes to need you, then its PR merges: the face turns to it, goes amber and counts it; Ori speaks up at
// once about what needs you, and about the merge once the remark gap has passed, in a bubble beside the buddy that
// says what the merge means for the plan.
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

	// Urgent, so Ori speaks up at once, in a turn of its own the user didn't type.
	ua := lw.Fake.WaitStarted(t)
	ua.WaitSent(t) // its first turn
	if !strings.Contains(ua.Spec.Prompt, ", remark] ") || !strings.Contains(ua.Spec.Prompt, "needs you: ") {
		t.Fatalf("the remark's turn: %q", ua.Spec.Prompt)
	}
	ua.Emit(agent.TurnStart{})
	if _, err := settleCall(t, s, asstCall(ua, "reply", map[string]any{"skip": true})); err != nil {
		t.Fatal(err)
	}
	ua.Emit(agent.TurnEnd{})
	s.Quiet()
	if b := assistantOf(s).Bubble(); b != "" {
		t.Errorf("a skipped remark showed %q", b)
	}
	if q := assistantOf(s).Queued(); len(q) != 0 {
		t.Errorf("a skipped remark queued %q", q)
	}
	if strings.Contains(s.Text(), "make e2e") && strings.Contains(s.Text(), "what needs me") {
		t.Error("the remark showed as the user's turn")
	}

	// A merge isn't urgent: it waits for the gap since the last remark.
	url := "https://github.com/acme/api/pull/4410"
	s.Registry().Fire(context.Background(), "PrMerged", url, &prui.PrMerged{Session: string(id), Project: "api", Ticket: "ENG-212",
		Number: 4410, URL: url, Title: "Rate-limit the search endpoint"})
	s.Frame()
	if f := assistantOf(s).Face(); !f.Happy || f.Look != string(id) {
		t.Errorf("after the merge the face is %+v", f)
	}
	// Others urgent may come meanwhile (the fixture's init.lua errors on a permission): they're skipped.
	next := func() (agent.Input, bool) {
		select {
		case in := <-ua.Sent:
			if strings.Contains(in.Text, "merged") {
				return in, true
			}
			ua.Emit(agent.TurnStart{})
			if _, err := settleCall(t, s, asstCall(ua, "reply", map[string]any{"skip": true})); err != nil {
				t.Fatal(err)
			}
			ua.Emit(agent.TurnEnd{})
		default:
		}
		return agent.Input{}, false
	}
	s.Advance(time.Minute)
	for range 3 {
		s.Frame()
		if in, ok := next(); ok {
			t.Fatalf("a remark on the merge before the gap: %q", in.Text)
		}
	}
	s.Advance(5 * time.Minute)
	var in agent.Input
	s.Until("the merge's remark", func() bool {
		s.Frame()
		var ok bool
		in, ok = next()
		return ok
	})
	if !strings.Contains(in.Text, ", remark] ") || !strings.Contains(in.Text, "merged") || !strings.Contains(in.Text, "ENG-212") {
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
	s.Advance(assistant.LullIdle)
	s.Until("the remark", func() bool { s.Frame(); return strings.Contains(assistantOf(s).Bubble(), "rate-limit plan") })
	s.WantFrame("#4410 merged", "rate-limit plan")
	if assistantOf(s).Open() {
		t.Error("the remark opened Ori's window")
	}
}
