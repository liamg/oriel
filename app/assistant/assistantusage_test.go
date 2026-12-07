package assistant_test

import (
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/agent/agenttest"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/apptest/rig"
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

// usageRemarks drives remarks through the usage watch: sample puts a window at used, sent waits for Ori's next turn,
// reply answers it.
func usageRemarks(t *testing.T, s *apptest.Scene, lw *rig.Host) (sample func(float64), sent func(string), reply func(string)) {
	if err := s.Registry().Options().Set("assistant.remarks", registry.LayerUser, registry.At{}, true); err != nil {
		t.Fatal(err)
	}
	resets := s.Now().Add(2 * time.Hour)
	sample = func(used float64) {
		s.Apply(core.UsageSampled{Usage: core.ProviderUsage{Provider: "claude", Account: "acme", Sampled: s.Now(),
			Windows: []core.UsageWindow{{Name: "5h", Used: used, Resets: resets, Length: 5 * time.Hour}}}})
		s.Frame()
	}
	var ua *agenttest.FakeSession
	sent = func(what string) {
		s.Until(what, func() bool {
			s.Frame()
			if ua == nil {
				select {
				case ua = <-lw.Fake.Started:
				default:
					return false
				}
			}
			select {
			case <-ua.Sent:
				return true
			default:
				return false
			}
		})
	}
	reply = func(text string) {
		ua.Emit(agent.TurnStart{})
		if _, err := settleCall(t, s, asstCall(ua, "reply", map[string]any{"text": text})); err != nil {
			t.Fatal(err)
		}
		ua.Emit(agent.TurnEnd{})
	}
	return sample, sent, reply
}

// The bubble stack is urgent first, then oldest first: the 95% remark goes on top of the 80% one already showing.
func TestUrgentRemarksTopTheStack(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	sample, sent, reply := usageRemarks(t, s, lw)
	sample(.82)
	sent("the 80% remark")
	reply("Eighty percent used.")
	s.Until("its bubble", func() bool { s.Frame(); return s.Has("Eighty percent used.") })
	sample(.96)
	sent("the 95% remark")
	reply("Ninety-six percent used.")
	s.Until("the urgent bubble on top", func() bool { s.Frame(); return s.Has("Ninety-six percent used.") && s.Has("1 of 2") })
	if s.Has("Eighty percent used.") {
		t.Error("the older bubble still shows over the urgent one")
	}
	s.ClickText("Next ›")
	s.Until("the older bubble next", func() bool { s.Frame(); return s.Has("Eighty percent used.") })
}
