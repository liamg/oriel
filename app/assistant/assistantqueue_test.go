package assistant_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/agent/agenttest"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/assistant"
	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
)

// What Ori says by itself waits in a queue and comes one bubble at a time, in a lull: never straight after another,
// never while you type. There's no count. Clicking Ori brings the next one now, and the threads' Unread list holds
// what waits, each row opening its thread.
func TestBubblesComeOneAtATimeInALull(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	s.Run("session.start", registry.Args{"kind": "work", "name": "rate-limit", "provider": "fake", "repos": []string{lw.Repo}})
	lw.Fake.WaitStarted(t)
	id := apptest.Named(s.Store().State(), "rate-limit")
	for name, v := range map[string]any{"assistant.remarks": true, "assistant.remarks.gap": 1} {
		if err := s.Registry().Options().Set(name, registry.LayerUser, registry.At{}, v); err != nil {
			t.Fatal(err)
		}
	}
	var ua *agenttest.FakeSession
	remark := func(n int, title, says string) {
		url := "https://github.com/acme/api/pull/" + string(rune('0'+n))
		s.Registry().Fire(context.Background(), "PrMerged", url, &prui.PrMerged{Session: string(id), Project: "api", Number: n, URL: url, Title: title})
		if ua == nil {
			ua = lw.Fake.WaitStarted(t)
		}
		ua.WaitSent(t)
		ua.Emit(agent.TurnStart{})
		if _, err := settleCall(t, s, asstCall(ua, "reply", map[string]any{"text": says})); err != nil {
			t.Fatal(err)
		}
		ua.Emit(agent.TurnEnd{})
		s.Quiet()
	}
	raised := func(text string) bool { return assistantOf(s).Raised(text) }
	// hover puts the pointer on the bubble saying text, which keeps it up; one that's gone unread comes back on a
	// click on Ori. Waits move the scene's clock past a bubble's time when there's nothing else to wait for.
	hover := func(text string) {
		for range 3 {
			s.Frame()
			if n := s.Find(text); n != nil && assistantOf(s).Bubble() == text {
				s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: apptest.Centre(n.Bounds)})
				s.Frame()
				return
			}
			s.Click(apptest.Centre(buddyNode(s).Bounds), 0)
		}
		t.Fatalf("no bubble saying %q", text)
	}
	queued := func(text string) bool { return slices.Contains(assistantOf(s).Queued(), text) }
	dismiss := func(text string) {
		hover(text) // the pointer on a bubble keeps it up as it reaches for ✕
		s.ClickNode("Dismiss")
		s.Until("it to go", func() bool { s.Frame(); return !s.Has(text) })
	}

	remark(1, "Rate-limit the search", "One merged.")
	s.Until("the first bubble, in the lull", func() bool { s.Frame(); return raised("One merged.") })
	dismiss("One merged.")

	s.Advance(time.Minute + time.Second) // past the gap between remark turns, inside the one between bubbles
	remark(2, "Cache the prices", "Two merged.")
	s.Frame()
	if raised("Two merged.") || !queued("Two merged.") {
		t.Fatal("a bubble came straight after another")
	}
	s.Press("j") // no agent's working: a lull is LullIdle since your last key
	s.Advance(assistant.LullIdle - time.Second)
	s.Frame()
	if raised("Two merged.") {
		t.Fatal("a bubble came while you were typing")
	}
	s.Advance(2 * time.Second)
	s.Until("the next bubble, in the next lull", func() bool { s.Frame(); return raised("Two merged.") })
	s.PointerLeaves()
	s.Advance(assistant.BubbleFor + time.Second) // gone unread: it waits, and doesn't come up again by itself
	s.Advance(assistant.LullIdle + assistant.BubbleGap)
	s.Frame()
	if assistantOf(s).Bubble() != "" || !queued("Two merged.") {
		t.Fatalf("a bubble gone unread: up %q, queued %q", assistantOf(s).Bubble(), assistantOf(s).Queued())
	}
	dismiss("Two merged.") // a click on Ori brings it back

	s.Advance(time.Minute + time.Second)
	remark(3, "Drop the old cache", "Three merged.")
	s.Frame()
	if raised("Three merged.") {
		t.Fatal("a bubble came straight after another")
	}
	hover("Three merged.") // asked for with a click on Ori, it comes now
	s.ClickNode("Ori")     // with one up, a click opens its thread
	s.Until("its thread", func() bool { s.Frame(); return assistantOf(s).Open() && s.Has("Three merged.") })
	if queued("Three merged.") {
		t.Error("read in its thread, it's still queued")
	}

	s.Advance(time.Minute + time.Second)
	s.Run("assistant.close", nil)
	remark(4, "Tidy the logs", "Four merged.")
	s.Run("assistant.open", nil)
	s.Until("Unread in the threads", func() bool { s.Frame(); return s.Has("UNREAD") && s.Has("Four merged.") })
	s.ClickNode("Four merged.")
	s.Until("its thread, and Unread empty", func() bool { s.Frame(); return !s.Has("UNREAD") && !queued("Four merged.") })
}
