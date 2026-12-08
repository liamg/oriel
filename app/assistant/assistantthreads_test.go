package assistant_test

import (
	"testing"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
)

// Threads switch at any width: beside the chat on the rail, or, with the rail hidden or the window narrow, from a
// dropdown in the title bar named for the thread that's open.
func TestThreadsSwitchAtAnyWidth(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	s.Run("assistant.say", registry.Args{"text": "Idle sessions"})
	ua := lw.Fake.WaitStarted(t)
	ua.WaitSent(t)
	answer := func(text string) {
		ua.Emit(agent.TurnStart{})
		if _, err := settleCall(t, s, asstCall(ua, "reply", map[string]any{"text": text})); err != nil {
			t.Fatal(err)
		}
		ua.Emit(agent.TurnEnd{})
	}
	answer("Two are idle.")
	s.Run("assistant.new", nil)
	s.Run("assistant.say", registry.Args{"text": "Merged today"})
	ua = lw.Fake.WaitStarted(t) // a new conversation is a fresh agent
	ua.WaitSent(t)
	answer("Nothing yet.")
	s.Run("assistant.open", nil)
	s.Until("the second thread, with the rail", func() bool {
		s.Frame()
		return s.Has("Nothing yet.") && s.Has("+ New chat") && s.Has("Idle sessions")
	})

	s.ClickNode("Hide the threads")
	s.Until("the rail gone, the dropdown there", func() bool {
		s.Frame()
		return !s.Has("+ New chat") && s.Has("Merged today ▾") && s.Find("Show the threads") != nil
	})
	s.ClickText("Merged today ▾")
	s.ClickText("Idle sessions")
	s.Until("the first thread", func() bool { s.Frame(); return s.Has("Two are idle.") && !s.Has("Nothing yet.") })

	s.ClickNode("Show the threads")
	s.Until("the rail back", func() bool { s.Frame(); return s.Has("+ New chat") && s.Find("Show the threads") == nil })
	r := assistantOf(s).WindowRect()
	s.Drag(render.Point{X: r.Max.X - 3, Y: r.Max.Y - 3}, render.Point{X: r.Min.X + 360, Y: r.Max.Y - 3}) // narrow
	s.Until("narrow: the dropdown, no rail", func() bool { s.Frame(); return !s.Has("+ New chat") && s.Has("Idle sessions ▾") })
	s.ClickText("Idle sessions ▾")
	s.ClickText("Merged today")
	s.Until("the second thread again", func() bool { s.Frame(); return s.Has("Nothing yet.") })
}
