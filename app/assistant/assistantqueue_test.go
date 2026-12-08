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
// never while you type. There's no count. One that goes unread waits in the threads' Unread list, each row opening
// its thread; clicking Ori with a bubble up opens its thread.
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
		// Not Quiet: a wait may move the clock past a bubble's time.
		s.Until("it said", func() bool {
			s.Frame()
			return assistantOf(s).Bubble() == says || slices.Contains(assistantOf(s).Queued(), says)
		})
	}
	raised := func(text string) bool { return assistantOf(s).Raised(text) }
	// hover puts the pointer on the bubble saying text, which keeps it up.
	hover := func(text string) {
		s.Frame()
		n := s.Find(text)
		if n == nil || assistantOf(s).Bubble() != text {
			t.Fatalf("no bubble saying %q", text)
		}
		s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: apptest.Centre(n.Bounds)})
		s.Frame()
	}
	queued := func(text string) bool { return slices.Contains(assistantOf(s).Queued(), text) }
	dismiss := func(text string) {
		hover(text) // the pointer on a bubble keeps it up as it reaches for ✕
		s.ClickNode("Dismiss")
		s.Until("it to go", func() bool { s.Frame(); return !s.Has(text) })
	}

	remark(1, "Rate-limit the search", "One merged.")
	s.Until("the first bubble, in the lull", func() bool { s.Frame(); return assistantOf(s).Bubble() == "One merged." })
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
	s.Run("assistant.open", nil) // it waits in Unread, where a row opens its thread
	s.Until("Unread in the threads", func() bool { s.Frame(); return s.Has("UNREAD") && s.Has("Two merged.") })
	s.ClickNode("Two merged.")
	s.Until("read, and Unread empty", func() bool { s.Frame(); return !s.Has("UNREAD") && !queued("Two merged.") })
	s.Run("assistant.close", nil)

	s.Advance(time.Minute + time.Second)
	remark(3, "Drop the old cache", "Three merged.")
	s.Frame()
	if raised("Three merged.") {
		t.Fatal("a bubble came straight after another")
	}
	s.Advance(assistant.BubbleGap)
	s.Until("the next lull's bubble", func() bool { s.Frame(); return assistantOf(s).Bubble() == "Three merged." })
	hover("Three merged.")
	s.ClickNode("Ori") // with one up, a click opens its thread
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

// Clicking Ori opens its window on the bubble up's thread, else on a new thread; either way you can type at once.
func TestClickingOriOpensWhereYouCanTypeAtOnce(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	s.Run("session.start", registry.Args{"kind": "work", "name": "rate-limit", "provider": "fake", "repos": []string{lw.Repo}})
	lw.Fake.WaitStarted(t)
	id := apptest.Named(s.Store().State(), "rate-limit")
	if err := s.Registry().Options().Set("assistant.remarks", registry.LayerUser, registry.At{}, true); err != nil {
		t.Fatal(err)
	}
	url := "https://github.com/acme/api/pull/7"
	s.Registry().Fire(context.Background(), "PrMerged", url, &prui.PrMerged{Session: string(id), Project: "api", Number: 7, URL: url, Title: "Cache the prices"})
	ua := lw.Fake.WaitStarted(t)
	ua.WaitSent(t)
	ua.Emit(agent.TurnStart{})
	if _, err := settleCall(t, s, asstCall(ua, "reply", map[string]any{"text": "Seven merged."})); err != nil {
		t.Fatal(err)
	}
	ua.Emit(agent.TurnEnd{})
	asst := assistantOf(s)
	s.Until("its bubble", func() bool { s.Frame(); return asst.Bubble() == "Seven merged." })
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: apptest.Centre(s.Node("Seven merged.").Bounds)})
	s.Frame()
	typing := func(where string) {
		t.Helper()
		s.Until(where+", with the composer focused", func() bool {
			s.Frame()
			n := s.Find("Ask the assistant")
			return asst.Open() && n != nil && n.Focused
		})
	}

	s.Click(apptest.Centre(buddyNode(s).Bounds), 0)
	typing("the bubble's thread")
	if asst.OpenTopic() == "" || !s.Has("Seven merged.") {
		t.Fatalf("not on the bubble's thread: %q", asst.OpenTopic())
	}
	s.Click(apptest.Centre(buddyNode(s).Bounds), 0)
	s.Until("the window shut", func() bool { s.Frame(); return !asst.Open() })

	s.Click(apptest.Centre(buddyNode(s).Bounds), 0)
	typing("a new thread")
	if asst.OpenTopic() != "" {
		t.Errorf("with no bubble up, a click opened thread %q, not a new one", asst.OpenTopic())
	}
}
