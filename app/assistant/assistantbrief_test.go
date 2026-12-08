package assistant_test

import (
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/agent/agenttest"
	"github.com/liamg/oriel/registry"
)

// Back at the window after the evening away, Ori gives the morning brief: a turn of its own saying how long the user
// was gone, its answer a bubble with rows, in a topic of its own. Once a day.
func TestTheMorningBrief(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	for o, v := range map[string]bool{"assistant.remarks": true, "assistant.retro": false} {
		if err := s.Registry().Options().Set(o, registry.LayerUser, registry.At{}, v); err != nil {
			t.Fatal(err)
		}
	}
	s.UI().SetWindow(false, true)
	s.Frame()
	s.Advance(16 * time.Hour) // 14:05 to 06:05 the next day
	s.UI().SetWindow(true, true)
	var ua *agenttest.FakeSession
	s.Until("the brief", func() bool {
		s.Frame()
		select {
		case ua = <-lw.Fake.Started:
			return true
		default:
			return false
		}
	})
	in := ua.WaitSent(t)
	if !strings.Contains(ua.Spec.Prompt+in.Text, ", brief] Morning brief: the user is back after 16 hours away (since Thu 14:05)") {
		t.Fatalf("the brief's turn: %q %q", ua.Spec.Prompt, in.Text)
	}
	ua.Emit(agent.TurnStart{})
	if _, err := settleCall(t, s, asstCall(ua, "reply", map[string]any{"text": "Morning. Quiet night: nothing merged, nothing waits on you.",
		"items": []map[string]any{{"title": "rounding", "text": "still working"}}})); err != nil {
		t.Fatal(err)
	}
	ua.Emit(agent.TurnEnd{})
	s.Until("its bubble", func() bool { s.Frame(); return s.Has("Quiet night", "rounding") })
	if !strings.Contains(assistantOf(s).Topics(), "Morning brief · Fri 16 Oct") {
		t.Errorf("its topic: %s", assistantOf(s).Topics())
	}

	s.UI().SetWindow(false, true)
	s.Frame()
	s.Advance(7 * time.Hour)
	s.UI().SetWindow(true, true)
	s.Quiet()
	select {
	case again := <-ua.Sent:
		t.Errorf("a second brief that day: %q", again.Text)
	default:
	}
}
