package assistant_test

import (
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
)

// In a lull, now and then, Ori says a musing: a bubble with no thread and nothing to do but read it or answer it.
// Most are written from the day, with no agent; a few come from a small model. Answering one opens a thread
// that starts from it, and Ori's told what it's answering.
func TestOriMuses(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	s.Run("session.start", registry.Args{"kind": "work", "name": "api", "provider": "fake", "repos": []string{lw.Repo}})
	lw.Fake.WaitStarted(t)
	if err := s.Registry().Options().Set(apptest.MusingsOption, registry.LayerUser, registry.At{}, 4); err != nil {
		t.Fatal(err)
	}
	asst := assistantOf(s)
	asst.SetMuseRoll(func(n int) int { return n - 1 }) // never a thought-up one
	back := func() {                                   // time passes, and you're back at Oriel
		s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: render.Point{X: 400, Y: 400}})
		s.Frame()
	}
	s.Quiet()
	back()
	if asst.Bubble() != "" {
		t.Fatalf("a musing straight away: %q", asst.Bubble())
	}
	s.Advance(21 * time.Minute)
	back()
	s.Until("a musing", func() bool { s.Frame(); return asst.Musing() })
	said := asst.Bubble()
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: apptest.Centre(s.Node(said).Bounds)})
	s.Frame()
	if s.Has("Discuss") || asst.Topics() != "" {
		t.Errorf("a musing with a thread: Discuss %v, threads %q", s.Has("Discuss"), asst.Topics())
	}
	if lw.Fake.Started != nil && len(lw.Fake.Started) != 0 {
		t.Error("a grounded musing started an agent")
	}
	s.ClickNode("Dismiss")
	s.Until("it gone", func() bool { s.Frame(); return asst.Bubble() == "" })
	if q := asst.Queued(); len(q) != 0 {
		t.Errorf("a dismissed musing stays queued: %q", q)
	}

	k := 0
	asst.SetMuseRoll(func(n int) int { // a thought-up one this time
		k++
		if n == 2 || n == 4 { // thought up, about itself
			return 0
		}
		return k % n
	})
	s.Advance(2 * time.Hour)
	back()
	odd := lw.Fake.WaitStarted(t)
	if odd.Spec.Model == "" || !strings.Contains(odd.Spec.Pack.Text, "musing") || !strings.HasPrefix(odd.Spec.Prompt, "Think about yourself.") {
		t.Errorf("the thought-up musing's agent: model %q, told %q, asked %q", odd.Spec.Model, odd.Spec.Pack.Text, odd.Spec.Prompt)
	}
	odd.WaitSent(t)
	odd.Emit(agent.Message{Text: "Honey never goes off, which is a bit rude to everything else in the cupboard."})
	odd.Emit(agent.TurnEnd{})
	s.Until("the thought-up musing", func() bool {
		s.Frame()
		return asst.Bubble() == "Honey never goes off, which is a bit rude to everything else in the cupboard."
	})
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: apptest.Centre(s.Node(asst.Bubble()).Bounds)})
	s.Frame()
	s.ClickNode("Honey never goes off, which is a bit rude to everything else in the cupboard.")
	s.Until("Ori's window on it", func() bool { s.Frame(); return asst.Open() && strings.Contains(asst.Topics(), "Honey never") })
	s.TypeInto("Ask the assistant", "why moths?")
	s.Run("assistant.send", nil)
	ua := lw.Fake.WaitStarted(t)
	if !strings.Contains(ua.Spec.Prompt, `answering your musing "Honey never goes off, which is a bit rude to everything else in the cupboard."`) {
		t.Errorf("the answer's turn: %q", ua.Spec.Prompt)
	}
}
