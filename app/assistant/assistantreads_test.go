package assistant_test

import (
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/registry"
)

// A link that comes up in a conversation is remembered with what was said around it, however it's written next
// time; and once nothing has happened for a while, Ori reads by itself, told to check each link with seen_link
// before raising it.
func TestOriRemembersLinksAndReadsWhileIdle(t *testing.T) {
	state := t.TempDir()
	s, lw, _ := assistantSceneWith(t, nil, nil, nil, func(cfg *apptest.Config) { cfg.StateDir = state })
	s.Run("assistant.say", registry.Args{"text": "did you see https://www.example.com/acme-raises?utm_source=hn#top"})
	ua := lw.Fake.WaitStarted(t)
	ua.WaitSent(t) // its first turn
	ua.Emit(agent.TurnStart{})
	out, err := settleCall(t, s, asstCall(ua, "seen_link", map[string]any{"url": "https://example.com/acme-raises/"}))
	if err != nil || !strings.Contains(out, `"seen": true`) || !strings.Contains(out, "the user said: did you see") {
		t.Fatalf("seen_link of what the user just sent: %v\n%s", err, out)
	}
	if out, _ := settleCall(t, s, asstCall(ua, "seen_link", map[string]any{"url": "https://example.com/other"})); !strings.Contains(out, `"seen": false`) {
		t.Fatalf("seen_link of a new one: %s", out)
	}
	if _, err := settleCall(t, s, asstCall(ua, "reply", map[string]any{"text": "Not yet: reading it now."})); err != nil {
		t.Fatal(err)
	}
	ua.Emit(agent.TurnEnd{})
	s.Until("the turn to end", func() bool { s.Frame(); return !assistantOf(s).Busy() })

	for _, o := range []string{apptest.RemarksOption, apptest.ReadsOption} {
		if err := s.Registry().Options().Set(o, registry.LayerUser, registry.At{}, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Registry().Options().Set("assistant.web", registry.LayerUser, registry.At{}, true); err != nil {
		t.Fatal(err)
	}
	s.Advance(3 * time.Hour)
	s.Frame()
	select {
	case in := <-ua.Sent:
		t.Fatalf("a read before its hours: %q", in.Text)
	default:
	}
	s.Advance(2 * time.Hour)
	var in agent.Input
	s.Until("the read", func() bool {
		s.Frame()
		select {
		case in = <-ua.Sent:
			return true
		default:
			return false
		}
	})
	if !strings.Contains(in.Text, ", read] ") || !strings.Contains(in.Text, "Call seen_link on each candidate first") {
		t.Fatalf("the read's turn: %q", in.Text)
	}
}
