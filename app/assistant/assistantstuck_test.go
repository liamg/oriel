package assistant_test

import (
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/agent/agenttest"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
)

// A session working 20 minutes without changing a file is asked what blocks it, and its answer is a remark; one
// failing the same test three times running is too.
func TestOriNoticesAStuckAgent(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	s.Run("session.start", registry.Args{"kind": "work", "name": "rounding", "provider": "fake", "repos": []string{lw.Repo}})
	work := lw.Fake.WaitStarted(t)
	id := apptest.Named(s.Store().State(), "rounding")
	for o, v := range map[string]bool{"assistant.remarks": true, "assistant.retro": false} {
		if err := s.Registry().Options().Set(o, registry.LayerUser, registry.At{}, v); err != nil {
			t.Fatal(err)
		}
	}
	work.Emit(agent.TurnStart{})
	s.Until("Ori to see it working", func() bool { s.Frame(); return assistantOf(s).SeesWorking(id) })
	s.Advance(20 * time.Minute)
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
	in := ua.WaitSent(t)
	if text := ua.Spec.Prompt + in.Text; !strings.Contains(text, "rounding looks stuck: working 20 minutes with no file changed") ||
		!strings.Contains(text, "Asked, it says: fork says:") {
		t.Fatalf("the stuck remark: %q", text)
	}
	if !strings.Contains(assistantOf(s).Topics(), "rounding · stuck") {
		t.Errorf("its topic: %s", assistantOf(s).Topics())
	}
}

func TestOriNoticesTheSameTestFailing(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	s.Run("session.start", registry.Args{"kind": "work", "name": "rounding", "provider": "fake", "repos": []string{lw.Repo}})
	lw.Fake.WaitStarted(t)
	id := apptest.Named(s.Store().State(), "rounding")
	for o, v := range map[string]bool{"assistant.remarks": true, "assistant.retro": false} {
		if err := s.Registry().Options().Set(o, registry.LayerUser, registry.At{}, v); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 3 {
		at := s.Now()
		s.Apply(core.TestRunRecorded{Session: id, Run: core.TestRun{ID: string(rune('a' + i)), Command: "go test ./pricing", By: "agent",
			Failed: 1, Failing: []string{"TestRoundHalfEven"}, Started: at, Ended: at}})
		s.Frame()
	}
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
	if in := ua.WaitSent(t); !strings.Contains(ua.Spec.Prompt+in.Text, "rounding looks stuck: TestRoundHalfEven has failed 3 times running") {
		t.Fatalf("the stuck remark: %q %q", ua.Spec.Prompt, in.Text)
	}
}
