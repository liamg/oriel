package assistant_test

import (
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/agent/agenttest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
)

// A plan window crossing 80% is a remark, and 95% another, at once; each mark is raised once a window.
func TestOriWatchesUsage(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	if err := s.Registry().Options().Set("assistant.remarks", registry.LayerUser, registry.At{}, true); err != nil {
		t.Fatal(err)
	}
	resets := s.Now().Add(2 * time.Hour)
	sample := func(used float64) {
		s.Apply(core.UsageSampled{Usage: core.ProviderUsage{Provider: "claude", Account: "acme", Sampled: s.Now(),
			Windows: []core.UsageWindow{{Name: "5h", Used: used, Resets: resets, Length: 5 * time.Hour}}}})
		s.Frame()
	}
	sample(.5)
	sample(.82)
	var ua *agenttest.FakeSession
	s.Until("the remark", func() bool {
		s.Frame()
		select {
		case ua = <-lw.Fake.Started:
			return true
		default:
			return false
		}
	})
	if in := ua.WaitSent(t); !strings.Contains(ua.Spec.Prompt+in.Text, "usage: claude 5h window at 82%") {
		t.Fatalf("the 80%% remark: %q %q", ua.Spec.Prompt, in.Text)
	}
	skip := func() {
		ua.Emit(agent.TurnStart{})
		if _, err := settleCall(t, s, asstCall(ua, "reply", map[string]any{"skip": true})); err != nil {
			t.Fatal(err)
		}
		ua.Emit(agent.TurnEnd{})
	}
	skip()
	sample(.85)
	sample(.96)
	var in agent.Input
	s.Until("the 95% remark", func() bool {
		s.Frame()
		select {
		case in = <-ua.Sent:
			return true
		default:
			return false
		}
	})
	if !strings.Contains(in.Text, "usage: claude 5h window at 96%") || strings.Contains(in.Text, "85%") {
		t.Fatalf("the 95%% remark: %q", in.Text)
	}
	skip()
	sample(.97)
	s.Quiet()
	select {
	case again := <-ua.Sent:
		t.Errorf("raised again: %q", again.Text)
	default:
	}
}
