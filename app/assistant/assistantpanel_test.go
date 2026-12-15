package assistant_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/agent/agenttest"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui"
)

// Ori's panel: ⚙ and » show and hide it, its line drags it wider, and it sets what Ori may do with each tool, Allow
// letting an act through without a card and Off keeping a tool from Ori, and what it does by itself.
func TestOrisPanelSetsWhatItMayDo(t *testing.T) {
	s, _, ua := twoSessions(t)
	first := apptest.Named(s.Store().State(), "first")
	s.WantFrame("SETTINGS", "PERMISSIONS", "stop session", "news reads")

	s.ClickNode("Hide Ori's panel")
	s.Until("the panel hidden", func() bool { s.Frame(); return named(s, "Ori's panel") == nil })
	s.ClickNode("Ori's settings and permissions")
	s.Until("the panel back", func() bool { s.Frame(); return named(s, "Ori's panel") != nil })

	was := named(s, "Ori's panel").Bounds
	grip := s.Find("Resize Ori's panel").Bounds
	at := apptest.Centre(grip)
	s.Drag(at, render.Point{X: at.X - 80, Y: at.Y})
	s.Frame()
	if w := named(s, "Ori's panel").Bounds.Dx(); w < was.Dx()+70 {
		t.Errorf("dragged 80px, the panel went from %v to %v wide", was.Dx(), w)
	}

	mode := func(tool, m string) {
		t.Helper()
		group := named(s, "What Ori may do with "+tool)
		if group == nil {
			t.Fatalf("no modes for %s", tool)
		}
		i := slices.IndexFunc(group.Children, func(n *render.AccessNode) bool { return n.Name == m })
		if i < 0 {
			t.Fatalf("%s has no %s", tool, m)
		}
		s.Click(apptest.Centre(group.Children[i].Bounds), 0)
		s.Frame()
	}
	list := func(name string) []string {
		v, _, _ := s.Registry().Options().Get(name, registry.At{})
		l, _ := v.([]string)
		return l
	}

	mode("stop_session", "Allow")
	if !slices.Contains(list("assistant.allow"), "stop_session") {
		t.Fatalf("assistant.allow is %v", list("assistant.allow"))
	}
	ua.ok("stop_session", map[string]any{"id": "first"})
	s.UntilState("first stopped", func(st core.State) bool { se, _ := st.Session(first); return !se.Agent().Live() })
	if strings.Contains(s.Text(), "Stop a session") {
		t.Error("an allowed act asked first")
	}

	mode("activity", "Off")
	if !slices.Contains(list("assistant.deny"), "activity") {
		t.Fatalf("assistant.deny is %v", list("assistant.deny"))
	}
	ua.fails("activity", map[string]any{}, `no tool "activity"`)
	mode("activity", "On")
	if slices.Contains(list("assistant.deny"), "activity") {
		t.Error("activity stayed off")
	}

	before, _, _ := s.Registry().Options().Get("assistant.reads", registry.At{})
	s.Click(apptest.Centre(switchNamed(s, "news reads").Bounds), 0)
	s.Frame()
	if on, _, _ := s.Registry().Options().Get("assistant.reads", registry.At{}); on == before {
		t.Errorf("assistant.reads is %v after its switch, as it was", on)
	}
}

// A thread Ori started that the user never wrote in leaves the rail once assistant.threads.expire hours pass; one the
// user wrote in stays.
func TestUntouchedThreadsExpire(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	s.Run("session.start", registry.Args{"kind": "work", "name": "api", "provider": "fake", "repos": []string{lw.Repo}})
	lw.Fake.WaitStarted(t)
	id := apptest.Named(s.Store().State(), "api")
	// The day on lands on a Friday afternoon: the retro would open a thread of its own.
	for name, v := range map[string]any{"assistant.remarks": true, "assistant.remarks.gap": 1,
		"assistant.retro": false} {
		if err := s.Registry().Options().Set(name, registry.LayerUser, registry.At{}, v); err != nil {
			t.Fatal(err)
		}
	}
	var ua *agenttest.FakeSession
	remark := func(n int) string {
		url := fmt.Sprintf("https://github.com/acme/api/pull/%d", n)
		s.Registry().Fire(context.Background(), "PrMerged", url, &prui.PrMerged{Session: string(id), Project: "api", Number: n, URL: url, Title: "x"})
		if ua == nil {
			ua = lw.Fake.WaitStarted(t)
		}
		ua.WaitSent(t)
		ua.Emit(agent.TurnStart{})
		say := fmt.Sprintf("Merged number %d.", n)
		if _, err := settleCall(t, s, asstCall(ua, "reply", map[string]any{"text": say})); err != nil {
			t.Fatal(err)
		}
		ua.Emit(agent.TurnEnd{})
		s.Until("its bubble", func() bool { s.Frame(); return s.Has(say) })
		return say
	}
	say := remark(1)
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: apptest.Centre(s.Node(say).Bounds)})
	s.Frame()
	s.ClickNode("Dismiss")
	s.Advance(3 * time.Minute)                                                                       // past the gap after a bubble
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: render.Point{X: 400, Y: 400}}) // you're back

	say = remark(2)
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: apptest.Centre(s.Node(say).Bounds)})
	s.Frame()
	s.ClickNode(say) // Discuss: its thread opens
	s.Until("its thread", func() bool { s.Frame(); return assistantOf(s).Open() })
	s.TypeInto("Ask the assistant", "and then?")
	s.Run("assistant.send", nil)
	ua.WaitSent(t)
	s.Run("assistant.new", nil)
	s.Quiet()
	if n := strings.Count(assistantOf(s).Topics(), "merged"); n != 2 {
		t.Fatalf("the threads before: %q", assistantOf(s).Topics())
	}

	s.Advance(25 * time.Hour)
	widenAssistant(t, s)
	s.WantFrame("HISTORY")
	if got := assistantOf(s).Topics(); strings.Contains(got, "#1") || !strings.Contains(got, "#2") {
		t.Errorf("after a day, the threads: %q", got)
	}
}

// switchNamed is the on/off switch with the accessible name.
func switchNamed(s *apptest.Scene, name string) *render.AccessNode {
	var find func(n *render.AccessNode) *render.AccessNode
	find = func(n *render.AccessNode) *render.AccessNode {
		if n.Name == name && n.Role == ui.RoleCheckBox {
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
