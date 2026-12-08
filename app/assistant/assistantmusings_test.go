package assistant_test

import (
	"github.com/liamg/oriel/agent/agenttest"
	"github.com/liamg/oriel/app/assistant"
	"github.com/liamg/oriel/core"
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/apptest/rig"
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
		if n == 2 { // thought up, about itself
			return 0
		}
		return k % n
	})
	s.Advance(2 * time.Hour)
	back()
	odd := lw.Fake.WaitStarted(t)
	if odd.Spec.Model == "" || !strings.Contains(odd.Spec.Pack.Text, "musing") || !strings.HasPrefix(odd.Spec.Prompt, "Think about yourself: ") {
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

// Tell me a thought, on Ori's right-click menu, says a musing at once, with musings off for the day too; either kind.
func TestOriTellsAThoughtWhenAsked(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	s.Run("session.start", registry.Args{"kind": "work", "name": "api", "provider": "fake", "repos": []string{lw.Repo}})
	lw.Fake.WaitStarted(t)
	asst := assistantOf(s)
	ask := func() {
		t.Helper()
		if menu := s.RightClick(apptest.Centre(buddyNode(s).Bounds)); !strings.Contains(menu, "Tell me a thought") {
			t.Fatalf("Ori's menu: %s", menu)
		}
		s.ClickText("Tell me a thought")
	}
	asst.SetMuseRoll(func(n int) int { return n - 1 }) // one written from the day
	s.Quiet()
	ask()
	s.Until("a musing", func() bool { s.Frame(); return asst.Musing() })
	if len(lw.Fake.Started) != 0 {
		t.Error("a musing written from the day started an agent")
	}
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: apptest.Centre(s.Node(asst.Bubble()).Bounds)})
	s.Frame()
	s.ClickNode("Dismiss")
	s.Until("it gone", func() bool { s.Frame(); return asst.Bubble() == "" })

	asst.SetMuseRoll(func(n int) int { return 0 }) // one thought up
	ask()
	ua := lw.Fake.WaitStarted(t)
	ua.WaitSent(t)
	say := "When the window closes, I don't go anywhere I could notice."
	ua.Emit(agent.Message{Text: say})
	ua.Emit(agent.TurnEnd{})
	s.Until("the thought", func() bool { s.Frame(); return asst.Bubble() == say })
}

// A session long waiting on you holds no musing back; one that's just come to need you does, for a few minutes.
func TestOriHoldsBackOnlyForWhatJustNeedsYou(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	s.Run("session.start", registry.Args{"kind": "work", "name": "api", "provider": "fake", "repos": []string{lw.Repo}})
	lw.Fake.WaitStarted(t).Ask(agent.Permission{ID: "p1", Tool: "Bash", Summary: "make e2e"})
	if err := s.Registry().Options().Set(apptest.MusingsOption, registry.LayerUser, registry.At{}, 4); err != nil {
		t.Fatal(err)
	}
	asst := assistantOf(s)
	asst.SetMuseRoll(func(n int) int { return n - 1 }) // never a thought-up one
	s.Until("api needing you", func() bool { s.Frame(); return asst.Face().Alert })
	y := float32(400)
	back := func() { // time passes, and you're back at Oriel: the pointer moves
		y++
		s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: render.Point{X: 400, Y: y}})
		s.Frame()
	}
	s.Advance(21 * time.Minute)
	back()
	s.Until("a musing, with api long waiting on you", func() bool { s.Frame(); return asst.Musing() })
	s.Advance(2 * time.Hour) // it goes by itself
	s.Run("session.start", registry.Args{"kind": "work", "name": "web", "provider": "fake", "repos": []string{lw.Repo}})
	lw.Fake.WaitStarted(t).Ask(agent.Permission{ID: "p2", Tool: "Bash", Summary: "rm -rf build"})
	s.UntilState("web asking", func(st core.State) bool {
		se, ok := st.Session(apptest.Named(st, "web"))
		return ok && se.Snapshot().Status == core.StatusPermission
	})
	asst.SetMuseRoll(func(n int) int { // a thought-up one this time, so it shows by the small model starting
		if n == 2 {
			return 0
		}
		return n - 1
	})
	var ua *agenttest.FakeSession
	musing := func() bool {
		select {
		case ua = <-lw.Fake.Started:
			return true
		default:
			return asst.Musing()
		}
	}
	for range 2 {
		s.Advance(time.Minute)
		back()
		s.Frame()
		if musing() {
			t.Fatalf("a musing %v after web asked", s.Now())
		}
	}
	s.Advance(assistant.BlockedFor)
	back()
	s.Until("a musing once web has waited a while", func() bool { s.Frame(); return musing() })
	if ua == nil || !strings.HasPrefix(ua.Spec.Prompt, "Think about yourself: ") {
		t.Fatalf("not a musing's turn: %+v", ua)
	}
	ua.WaitSent(t)
	ua.Emit(agent.Message{Text: "Nobody asked me anything for a while. That's fine."})
	ua.Emit(agent.TurnEnd{})
	s.Until("its bubble", func() bool { s.Frame(); return asst.Bubble() == "Nobody asked me anything for a while. That's fine." })
}

// A thought about Ori itself starts from an angle it hasn't used lately, and what it's used is kept across restarts,
// so the same thought doesn't keep coming back.
func TestOriThinksAboutItselfFromAFreshAngle(t *testing.T) {
	state := t.TempDir()
	think := func(s *apptest.Scene, lw *rig.Host, said string) string {
		t.Helper()
		assistantOf(s).SetMuseRoll(func(int) int { return 0 }) // thought up, about itself, the first angle that's fresh
		s.Quiet()
		s.RightClick(apptest.Centre(buddyNode(s).Bounds))
		s.ClickText("Tell me a thought")
		ua := lw.Fake.WaitStarted(t)
		ua.WaitSent(t)
		ua.Emit(agent.Message{Text: said})
		ua.Emit(agent.TurnEnd{})
		s.Until("the thought", func() bool { s.Frame(); return assistantOf(s).Bubble() == said })
		s.ClickNode("Dismiss")
		s.Until("it gone", func() bool { s.Frame(); return assistantOf(s).Bubble() == "" })
		return ua.Spec.Prompt
	}
	s, lw, _ := assistantSceneWith(t, nil, nil, nil, func(cfg *apptest.Config) { cfg.StateDir = state })
	first := think(s, lw, "When the window closes, I don't go anywhere I could notice.")
	second := think(s, lw, "My hands float beside me and never touch anything.")
	if !strings.HasPrefix(first, "Think about yourself: ") || first == second {
		t.Fatalf("two thoughts in a row: %q, then %q", first, second)
	}
	s.Quiet() // what it used is written

	s, lw, _ = assistantSceneWith(t, nil, nil, nil, func(cfg *apptest.Config) { cfg.StateDir = state })
	if third := think(s, lw, "Nobody told me what I look like. I was just described."); third == first || third == second {
		t.Errorf("after a restart, an angle used before: %q", third)
	}
}
