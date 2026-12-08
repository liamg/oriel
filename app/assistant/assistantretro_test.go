package assistant_test

import (
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/agent/agenttest"
	"github.com/liamg/oriel/registry"
)

// Friday at noon Ori looks back on the week, in a topic of its own, and keeps it as a note; once a week.
func TestTheFridayRetro(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil) // Thursday 15 Oct, 14:05
	if err := s.Registry().Options().Set("assistant.remarks", registry.LayerUser, registry.At{}, true); err != nil {
		t.Fatal(err)
	}
	s.Advance(21*time.Hour + 55*time.Minute) // Friday 12:00
	var ua *agenttest.FakeSession
	s.Until("the retro", func() bool {
		s.Frame()
		select {
		case ua = <-lw.Fake.Started:
			return true
		default:
			return false
		}
	})
	in := ua.WaitSent(t)
	if text := ua.Spec.Prompt + in.Text; !strings.Contains(text, ", retro] Friday retro:") || !strings.Contains(text, "named retro-2026-w42") {
		t.Fatalf("the retro's turn: %q", text)
	}
	if !strings.Contains(assistantOf(s).Topics(), "Friday retro · week 42") {
		t.Errorf("its topic: %s", assistantOf(s).Topics())
	}
	ua.Emit(agent.TurnStart{})
	if _, err := settleCall(t, s, asstCall(ua, "reply", map[string]any{"text": "Friday retro: three things shipped."})); err != nil {
		t.Fatal(err)
	}
	ua.Emit(agent.TurnEnd{})
	s.Until("its bubble", func() bool { s.Frame(); return s.Has("three things shipped.") })

	s.Advance(3 * time.Hour)
	s.Quiet()
	select {
	case again := <-ua.Sent:
		t.Errorf("a second retro that week: %q", again.Text)
	default:
	}
}
