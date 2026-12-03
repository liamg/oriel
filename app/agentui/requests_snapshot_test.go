package agentui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
)

func requestsScene(t *testing.T) *apptest.Scene { return apptest.RequestsScene(t) }

// The Requests list grouped Working / Needs you / Open / Resolved, with its search, and the
// request in front: its header's line of where it is, its tasks and related requests; its anchored code, your prompt
// as markdown with a pasted image, Claude's reply, and the composer. No side column, and nothing it's guessed to have
// changed: Changes beside it is the whole change.
func TestRequestsSnapshot(t *testing.T) {
	s := requestsScene(t)
	s.Run("view.open", registry.Args{"id": kit.RequestsView, "place": "dock", "edge": "left", "size": 320})
	s.Run("request.open", registry.Args{"thread": "7d45e1a0"})
	s.Frame()
	s.Lint("the requests view")
	s.Golden("requests")
	text := s.Text()
	for _, want := range []string{"WORKING", "NEEDS YOU", "OPEN", "RESOLVED", "Negative values round the wrong way", "CLAUDE · WORKING",
		"anchored · follows edits", "case 0:", "make the negative cases table-driven alongside the positive ones", "pasted · invoice-diff.png",
		"round.go:46", "opened 4m · Liam Galvin", "URGENT · INTERRUPTS TURN", "Negative tie handling", "related", "Rename Mode → RoundingMode"} {
		if !strings.Contains(text, want) {
			t.Errorf("the frame lacks %q", want)
		}
	}
	for _, not := range []string{"ACTIVITY", "14 passed", "View diff", "2 files"} {
		if strings.Contains(text, not) {
			t.Errorf("the reply shows %q", not)
		}
	}
}

// A question the agent asks waits in its thread: in the Requests view at the foot of the conversation, and between
// the editor's lines under the thread it's about, with its options and a field for an answer of your own; nothing
// goes over the window.
func TestAQuestionInItsThreadSnapshot(t *testing.T) {
	s := requestsScene(t)
	focus := s.Store().State().Focus
	if err := s.Store().Apply(core.AskOpened{Session: focus, Ask: core.Ask{ID: "q1", Kind: core.AskQuestion, Thread: "7d45e1a0",
		Questions: []core.Question{{Question: "Should the negative cases round away from zero, or half to even like the positive ones?",
			Options: []string{"Half to even, as the positives", "Away from zero"}}}}}); err != nil {
		t.Fatal(err)
	}
	s.Run("view.open", registry.Args{"id": kit.RequestsView, "place": "dock", "edge": "left", "size": 320})
	s.Run("request.open", registry.Args{"thread": "7d45e1a0"})
	s.Frame()
	s.Until("the question in the thread", func() bool { return strings.Contains(s.Text(), "Away from zero") })
	s.Run("needs.dismiss", nil) // its prompt put off: it waits in its thread, and the bar under the strip
	s.Lint("a question in its thread")
	s.Golden("question-in-requests")
	if n := strings.Count(s.FullText(), "Away from zero"); n != 1 {
		t.Errorf("the question is drawn %d times, want once, in its thread", n)
	}
}

// The same question between the editor's lines, under the thread on the code it's about.
func TestAQuestionBetweenTheLinesSnapshot(t *testing.T) {
	s := requestsScene(t)
	focus := s.Store().State().Focus
	if err := s.Store().Apply(core.AskOpened{Session: focus, Ask: core.Ask{ID: "q1", Kind: core.AskQuestion, Thread: "7d45e1a0",
		Questions: []core.Question{{Question: "Should the negative cases round away from zero, or half to even like the positive ones?",
			Options: []string{"Half to even, as the positives", "Away from zero"}}}}}); err != nil {
		t.Fatal(err)
	}
	s.Run("editor.open", registry.Args{"path": "internal/pricing/round.go"})
	s.Frame()
	s.EditorKeys("40Gzt") // a few lines above the thread, at the top, so the thread shows whole
	s.Until("the question between the lines", func() bool { return strings.Contains(s.Text(), "Away from zero") })
	s.Run("needs.dismiss", nil) // its prompt put off: it waits in its thread, and the bar under the strip
	s.Lint("a question between the lines")
	s.Golden("question-in-editor")
	if n := strings.Count(s.FullText(), "Away from zero"); n != 1 {
		t.Errorf("the question is drawn %d times, want once, in its thread", n)
	}
}

// The list has no filter chips: a session has too few requests to need them; its groups and search are enough.
func TestRequestsHaveNoFilterChips(t *testing.T) {
	s := requestsScene(t)
	s.Run("view.open", registry.Args{"id": kit.RequestsView, "place": "dock", "edge": "left", "size": 320})
	s.Frame()
	// "working" and "open" name other things here too (the agent's state); these name only the chips.
	for _, chip := range []string{"all", "needs you", "resolved"} {
		if n := s.Find(chip); n != nil {
			t.Errorf("a %q filter chip is still there", chip)
		}
	}
	if s.Find("Search requests") == nil {
		t.Error("the search field went with them")
	}
}

// The view says "Requests" once: its tab names it, so the list doesn't head itself again.
func TestRequestsAreNamedOnce(t *testing.T) {
	s := requestsScene(t)
	s.Run("view.open", registry.Args{"id": kit.RequestsView, "place": "dock", "edge": "left", "size": 320})
	s.Frame()
	if n := strings.Count(s.Text(), "REQUESTS"); n != 1 {
		t.Errorf("REQUESTS is drawn %d times, want once, on the tab", n)
	}
}

// A file attached to a message is a card under it, its name and size: a click opens it, ↓ saves a copy.
func TestAnAttachedFileSnapshot(t *testing.T) {
	s := requestsScene(t)
	focus := s.Store().State().Focus
	se, _ := s.Store().State().Session(focus)
	th, _ := se.Snapshot().Thread("7d45e1a0")
	log := filepath.Join(t.TempDir(), "attachments", "k3v9qa-build.log")
	if err := os.MkdirAll(filepath.Dir(log), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(log, []byte(strings.Repeat("FAIL TestRoundNegative\n", 120)), 0o644); err != nil {
		t.Fatal(err)
	}
	th.Comments = append(th.Comments, core.Comment{ID: "c-log", Author: core.AuthorYou, Name: "you", Time: s.Now(),
		Body: "CI fails the same way, here's its log: [build.log](" + log + ")"})
	s.Apply(core.ThreadUpdated{Session: focus, Thread: th})
	s.Run("view.open", registry.Args{"id": kit.RequestsView, "place": "dock", "edge": "left", "size": 320})
	s.Run("request.open", registry.Args{"thread": "7d45e1a0"})
	s.Frame()
	s.Until("the file's card", func() bool { return strings.Contains(s.Text(), "2.7 KB") })
	s.Lint("an attached file")
	s.Golden("attached-file")
}
