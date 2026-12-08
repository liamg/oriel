package assistant_test

import (
	"strings"
	"testing"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/registry"
)

// A thread goes from its row's right-click menu, its 🗑, or /delete. Slash commands typed in the composer run in
// Oriel and never reach Ori's agent; a / opens their menu.
func TestThreadsDeleteAndSlashCommands(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	ask := func(q, a string) {
		s.Run("assistant.new", nil)
		s.Run("assistant.say", registry.Args{"text": q})
		ua := lw.Fake.WaitStarted(t)
		ua.WaitSent(t)
		ua.Emit(agent.TurnStart{})
		if _, err := settleCall(t, s, asstCall(ua, "reply", map[string]any{"text": a})); err != nil {
			t.Fatal(err)
		}
		ua.Emit(agent.TurnEnd{})
	}
	ask("Idle sessions", "Two are idle.")
	ask("Merged today", "Nothing yet.")
	ask("Red builds", "None.")
	s.Run("assistant.open", nil)
	s.Until("three threads", func() bool { s.Frame(); return s.Has("Idle sessions") && s.Has("Merged today") && s.Has("Red builds") })
	topics := func() string { return assistantOf(s).Topics() }

	s.RightClickText("Idle sessions")
	s.ClickText("Delete thread")
	s.Until("the thread gone", func() bool { s.Frame(); return !s.Has("Idle sessions") })
	if strings.Contains(topics(), "Idle sessions") {
		t.Errorf("deleted, it's still a thread: %q", topics())
	}

	s.ClickText("Merged today")
	s.Until("it open", func() bool { s.Frame(); return s.Has("Nothing yet.") })
	s.ClickNode("Delete this thread")
	s.Until("it gone, and a new chat open", func() bool { s.Frame(); return !s.Has("Merged today") && !s.Has("Nothing yet.") })

	s.ClickText("Red builds")
	s.Until("it open", func() bool { s.Frame(); return s.Has("None.") })
	s.TypeInto("Ask the assistant", "/")
	s.Until("the commands", func() bool { s.Frame(); return s.Has("/rename name") && s.Has("/exit") && s.Has("/quiet minutes|off") })
	s.TypeText("rename CI")
	s.Type("CR")
	s.Until("renamed", func() bool { s.Frame(); return topics() == "CI" && s.Has("CI") })
	s.TypeInto("Ask the assistant", "/quiet 30")
	s.Type("CR")
	s.Until("quiet", func() bool { s.Frame(); return assistantOf(s).Quiet() })
	s.TypeInto("Ask the assistant", "/quiet off")
	s.Type("CR")
	s.Until("not quiet", func() bool { s.Frame(); return !assistantOf(s).Quiet() })
	s.TypeInto("Ask the assistant", "/delete")
	s.Type("CR")
	s.Until("deleted", func() bool { s.Frame(); return topics() == "" && !s.Has("None.") })
	s.TypeInto("Ask the assistant", "/exit")
	s.Type("CR")
	s.Until("Ori put away", func() bool { s.Frame(); return !assistantOf(s).Open() })
	select {
	case in := <-lw.Fake.Started:
		t.Fatalf("a slash command reached an agent: %+v", in)
	default:
	}
}
