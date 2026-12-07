package assistant_test

import (
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/assistant"
)

// The badge counts Ori's messages waiting to be read, and a click on the buddy always shows them: the bubbles back
// while any wait, the conversation they're in once none do. Reading them takes the count down to match.
func TestTheBadgeMatchesWhatAClickShows(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	sample, sent, reply := usageRemarks(t, s, lw)
	count := func() int { s.Frame(); return assistantOf(s).Face().Count }
	clickBuddy := func() {
		s.Quiet()
		s.Click(apptest.Centre(buddyNode(s).Bounds), 0)
		s.Frame()
		s.Frame()
	}

	sample(.82)
	sent("the 80% remark")
	reply("Eighty percent used.")
	sample(.96)
	sent("the 95% remark")
	reply("Ninety-six percent used.")
	s.Until("both bubbles", func() bool { s.Frame(); return s.Has("1 of 2") })
	if n := count(); n != 2 {
		t.Fatalf("two bubbles waiting, the badge says %d", n)
	}

	s.Advance(assistant.BubbleFor + time.Second)
	s.Until("the bubbles to go", func() bool { s.Frame(); return !s.Has("Ninety-six percent used.") })
	if n := count(); n != 2 {
		t.Errorf("unread bubbles that timed out, the badge says %d", n)
	}
	clickBuddy()
	s.Until("the bubbles back, as the badge said", func() bool { s.Frame(); return s.Has("Ninety-six percent used.") && s.Has("1 of 2") })

	s.ClickText("Next ›")
	s.Until("the next bubble", func() bool { s.Frame(); return s.Has("Eighty percent used.") })
	if n := count(); n != 1 {
		t.Errorf("one bubble left, the badge says %d", n)
	}
	s.PointerLeaves() // a bubble under the pointer stays
	s.Advance(assistant.BubbleFor + time.Second)
	s.Until("it to go", func() bool { s.Frame(); return !s.Has("Eighty percent used.") })
	clickBuddy()
	s.Until("the last bubble back", func() bool { s.Frame(); return s.Has("Eighty percent used.") })
	clickBuddy() // with it up, a click opens where it's from
	s.Until("the window", func() bool { s.Frame(); return assistantOf(s).Open() })
	if !s.Has("Eighty percent used.") {
		t.Errorf("the window opened somewhere other than the remark's topic:\n%s", s.Text())
	}
	if n := count(); n != 0 {
		t.Errorf("everything read, the badge says %d", n)
	}

	clickBuddy() // closes it
	s.Until("the window to close", func() bool { s.Frame(); return !assistantOf(s).Open() })
	if n := count(); n != 0 {
		t.Errorf("closed with nothing new, the badge says %d", n)
	}
	clickBuddy() // nothing waiting: the latest conversation, never an empty Chat
	s.Until("the window", func() bool { s.Frame(); return assistantOf(s).Open() })
	if !s.Has("Ninety-six percent used.") {
		t.Errorf("the window opened on an empty conversation:\n%s", s.Text())
	}
}
