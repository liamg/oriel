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
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui/widget"
	"github.com/liamg/oriel/voice/voicetest"
)

// ⌥Space talks to Ori without its window: it listens, showing what it heard, and a pause sends it as a spoken turn;
// the answer comes as a bubble. ⌥Space again sends at once, and esc drops what was heard.
func TestPushToTalk(t *testing.T) {
	mic := &voicetest.Mic{Hold: true, Script: voicetest.Script(voicetest.Silence(300*time.Millisecond), voicetest.Speech(600*time.Millisecond),
		voicetest.Silence(4500*time.Millisecond))}
	s, lw := talkScene(t, mic)
	s.Press("<M-Space>")
	s.Until("it listens", func() bool { s.Frame(); return s.Has("⌥Space to send · esc to cancel") })
	if !assistantOf(s).Face().Listening {
		t.Error("the face isn't listening")
	}

	// The pause after it sends it.
	var ua *agenttest.FakeSession
	s.Until("the spoken turn", func() bool {
		s.Frame()
		select {
		case ua = <-lw.Fake.Started:
			return true
		default:
			return false
		}
	})
	in := ua.WaitSent(t)
	if !strings.Contains(ua.Spec.Prompt+in.Text, "la la la") || !strings.Contains(ua.Spec.Prompt+in.Text, "spoken") {
		t.Fatalf("the spoken turn: %q %q", ua.Spec.Prompt, in.Text)
	}
	if assistantOf(s).Open() {
		t.Error("talking opened Ori's window")
	}
	ua.Emit(agent.TurnStart{})
	if _, err := settleCall(t, s, asstCall(ua, "reply", map[string]any{"text": "Two sessions need you."})); err != nil {
		t.Fatal(err)
	}
	ua.Emit(agent.TurnEnd{})
	s.Until("the answer's bubble", func() bool { s.Frame(); return s.Has("Two sessions need you.") })
	if s.Has("⌥Space to send") {
		t.Error("still listening")
	}
}

func TestPushToTalkCancels(t *testing.T) {
	mic := &voicetest.Mic{Hold: true, Script: voicetest.Script(voicetest.Silence(300*time.Millisecond), voicetest.Speech(600*time.Millisecond),
		voicetest.Silence(1500*time.Millisecond))}
	s, lw := talkScene(t, mic)
	s.Press("<M-Space>")
	s.Until("what it heard", func() bool { s.Frame(); return s.Has("la la la") })
	s.Press("<Esc>")
	s.Quiet()
	if s.Has("⌥Space to send") || assistantOf(s).Face().Listening {
		t.Error("esc didn't stop it")
	}
	select {
	case se := <-lw.Fake.Started:
		t.Fatalf("esc sent it: %q", se.Spec.Prompt)
	default:
	}
}

// talkScene has a session in front, where the window's keys work.
func talkScene(t *testing.T, mic *voicetest.Mic) (*apptest.Scene, *rig.Host) {
	t.Helper()
	s, lw, _ := assistantScene(t, nil, mic, &voicetest.Transcriber{})
	s.Run("session.start", registry.Args{"kind": "work", "name": "rounding", "provider": "fake", "repos": []string{lw.Repo}})
	lw.Fake.WaitStarted(t)
	s.UntilState("the session in front", func(st core.State) bool { return st.Focus != "" })
	s.Until("the window to follow the session", s.Reopen)
	assistantOf(s).SetClock(s.NowClock())
	s.Quiet()
	return s, lw
}

func TestPushToTalkSendsOnTheSecondPress(t *testing.T) {
	mic := &voicetest.Mic{Hold: true, Script: voicetest.Script(voicetest.Silence(300*time.Millisecond), voicetest.Speech(600*time.Millisecond),
		voicetest.Silence(1500*time.Millisecond))}
	s, lw := talkScene(t, mic)
	s.Press("<M-Space>")
	s.Until("what it heard", func() bool { s.Frame(); return s.Has("la la la") })
	s.Press("<M-Space>")
	ua := lw.Fake.WaitStarted(t)
	if in := ua.WaitSent(t); !strings.Contains(ua.Spec.Prompt+in.Text, "la la la") {
		t.Fatalf("the spoken turn: %q %q", ua.Spec.Prompt, in.Text)
	}
	if assistantOf(s).Face().Listening {
		t.Error("still listening")
	}
}

// A ⌘-click on Ori listens like ⌥Space, and what it heard starts a thread in Ori's window: after a pause, or on a
// click of Ori again. Esc drops it.
func TestCommandClickOnOriStartsAThreadBySpeech(t *testing.T) {
	speech := func(after time.Duration) *voicetest.Mic {
		return &voicetest.Mic{Hold: true, Script: voicetest.Script(voicetest.Silence(300*time.Millisecond), voicetest.Speech(600*time.Millisecond),
			voicetest.Silence(after))}
	}
	click := func(s *apptest.Scene, mods render.Mods) {
		s.Click(apptest.Centre(buddyNode(s).Bounds), mods)
	}
	sent := func(t *testing.T, s *apptest.Scene, lw *rig.Host) {
		t.Helper()
		var ua *agenttest.FakeSession
		s.Until("the turn", func() bool {
			s.Frame()
			select {
			case ua = <-lw.Fake.Started:
				return true
			default:
				return false
			}
		})
		if in := ua.WaitSent(t); !strings.Contains(ua.Spec.Prompt+in.Text, "la la la") {
			t.Fatalf("the turn: %q %q", ua.Spec.Prompt, in.Text)
		}
		s.Until("Ori's window on a thread of it", func() bool {
			s.Frame()
			return assistantOf(s).Open() && strings.Contains(assistantOf(s).Topics(), "la la la")
		})
	}

	t.Run("a pause sends it", func(t *testing.T) {
		s, lw := talkScene(t, speech(4500*time.Millisecond))
		click(s, widget.PrimaryMod())
		s.Until("it listens", func() bool { s.Frame(); return s.Has("click Ori to send · esc to cancel") })
		if assistantOf(s).Open() {
			t.Error("Ori's window opened before anything was said")
		}
		sent(t, s, lw)
	})
	t.Run("a click sends it", func(t *testing.T) {
		s, lw := talkScene(t, speech(1500*time.Millisecond))
		click(s, widget.PrimaryMod())
		s.Until("what it heard", func() bool { s.Frame(); return s.Has("la la la") })
		click(s, 0)
		sent(t, s, lw)
	})
	t.Run("esc drops it", func(t *testing.T) {
		s, lw := talkScene(t, speech(1500*time.Millisecond))
		click(s, widget.PrimaryMod())
		s.Until("what it heard", func() bool { s.Frame(); return s.Has("la la la") })
		s.Press("<Esc>")
		s.Quiet()
		if assistantOf(s).Face().Listening || assistantOf(s).Open() {
			t.Error("esc didn't drop it")
		}
		if len(lw.Fake.Started) != 0 {
			t.Error("esc sent it")
		}
	})
}
