package assistant_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/agent/agenttest"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
)

// Ori's bubble opens beside it on whichever side has room, rising from its foot or, near the top, hanging from its
// head: wherever Ori is dragged, the bubble is all inside the window and off Ori.
func TestTheBubbleStaysInTheWindow(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	s.Run("session.start", registry.Args{"kind": "work", "name": "rate-limit", "provider": "fake", "repos": []string{lw.Repo}})
	lw.Fake.WaitStarted(t)
	id := apptest.Named(s.Store().State(), "rate-limit")
	for name, v := range map[string]any{"assistant.remarks": true, "assistant.remarks.gap": 1} {
		if err := s.Registry().Options().Set(name, registry.LayerUser, registry.At{}, v); err != nil {
			t.Fatal(err)
		}
	}
	view := apptest.MockupSize
	s.Quiet()
	var ua *agenttest.FakeSession
	for n, corner := range []render.Point{{X: 0, Y: 0}, {X: view.X, Y: 0}, {X: 0, Y: view.Y}, {X: view.X, Y: view.Y}} {
		s.Drag(apptest.Centre(buddyNode(s).Bounds), corner)
		s.PointerLeaves()
		s.Quiet()
		says := fmt.Sprintf("Merged number %d.", n+1)
		url := fmt.Sprintf("https://github.com/acme/api/pull/%d", n+1)
		s.Registry().Fire(context.Background(), "PrMerged", url, &prui.PrMerged{Session: string(id), Project: "api", Number: n + 1, URL: url, Title: "x"})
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
		buddy := buddyNode(s).Bounds
		if assistantOf(s).Bubble() != says {
			s.Click(apptest.Centre(buddy), 0)
		}
		s.Until("the bubble", func() bool { s.Frame(); return assistantOf(s).Bubble() == says && named(s, "Ori says") != nil })
		b := named(s, "Ori says").Bounds
		if b.Min.X < 0 || b.Min.Y < 0 || b.Max.X > view.X || b.Max.Y > view.Y {
			t.Errorf("Ori at %v: its bubble %v runs out of the window", buddy, b)
		}
		if b.Min.X < buddy.Max.X && buddy.Min.X < b.Max.X && b.Min.Y < buddy.Max.Y && buddy.Min.Y < b.Max.Y {
			t.Errorf("Ori at %v: its bubble %v covers it", buddy, b)
		}
		s.ClickNode("Dismiss")
		s.Advance(2 * time.Minute) // the remark gap
	}
}

// named is the node with the accessible name, nil for none.
func named(s *apptest.Scene, name string) *render.AccessNode {
	var find func(n *render.AccessNode) *render.AccessNode
	find = func(n *render.AccessNode) *render.AccessNode {
		if n.Name == name {
			return n
		}
		for _, k := range n.Children {
			if f := find(k); f != nil {
				return f
			}
		}
		return nil
	}
	return find(s.Access())
}
