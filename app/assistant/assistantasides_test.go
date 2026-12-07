package assistant_test

import (
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/registry"
)

// When the roll allows, a typed turn's stamp allows an aside, and the prompt says how; never two within the hour, and
// never on a fed-up turn.
func TestOriMayTuckInAnAside(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	assistantOf(s).SetAsideRoll(func(int) int { return 0 })
	if err := s.Registry().Options().Set(apptest.AsidesOption, registry.LayerUser, registry.At{}, true); err != nil {
		t.Fatal(err)
	}
	s.Run("assistant.say", registry.Args{"text": "what needs me?"})
	ua := lw.Fake.WaitStarted(t)
	first := ua.WaitSent(t)
	if !strings.Contains(first.Text, ", aside: allowed] what needs me?") {
		t.Errorf("the first turn: %q", first.Text)
	}
	if !strings.Contains(ua.Spec.Pack.Text, "Bleak asides.") {
		t.Error("the prompt doesn't say how")
	}
	turn := func(text string) string {
		t.Helper()
		ua.Emit(agent.TurnStart{})
		if _, err := settleCall(t, s, asstCall(ua, "reply", map[string]any{"text": "ok"})); err != nil {
			t.Fatal(err)
		}
		ua.Emit(agent.TurnEnd{})
		s.Run("assistant.say", registry.Args{"text": text})
		return ua.WaitSent(t).Text
	}
	if in := turn("and my PRs?"); strings.Contains(in, "aside") {
		t.Errorf("a second within the hour: %q", in)
	}
	s.Advance(time.Hour)
	if in := turn("ugh, CI is broken again"); strings.Contains(in, "aside") {
		t.Errorf("a fed-up turn: %q", in)
	}
	if in := turn("what merged?"); !strings.Contains(in, "aside: allowed") {
		t.Errorf("an hour on: %q", in)
	}
}
