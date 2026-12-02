//go:build perf && !race

package agentui_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
)

// longThreadScene is the Requests view open on a thread of n comments, each a reply of a realistic size.
func longThreadScene(t *testing.T, n int) *apptest.Scene {
	s := requestsScene(t)
	focus := s.Store().State().Focus
	se, _ := s.Store().State().Session(focus)
	th, _ := se.Snapshot().Thread("7d45e1a0")
	body := "**Done.** The limiter exposes `ResetAt`, so the handler says when to retry.\n\n- one\n- two\n\n" +
		strings.Repeat("Every update re-sends the whole thread, so it grows. ", 10)
	for i := range n {
		author := core.AuthorYou
		if i%2 == 1 {
			author = core.AuthorAgent
		}
		th.Comments = append(th.Comments, core.Comment{ID: fmt.Sprint("c", i), Author: author, Time: s.Now(), Body: fmt.Sprintf("%d. %s", i, body)})
	}
	s.Apply(core.ThreadUpdated{Session: focus, Thread: th})
	s.Run("view.open", registry.Args{"id": kit.RequestsView, "place": "dock", "edge": "left", "size": 320})
	s.Run("request.open", registry.Args{"thread": "7d45e1a0"})
	return s
}

// A thread's frame doesn't grow with its comments: only those in view are built.
func TestLongThreadFrameBudget(t *testing.T) {
	long := longThreadScene(t, 700)
	long.Frames(3)
	if !strings.Contains(long.Text(), "699. ") {
		t.Fatal("the thread's latest comment isn't in view")
	}
	f := apptest.MeanFrames(longThreadScene(t, 5), long)
	few, many := f[0], f[1]
	t.Logf("the Requests view's frame over 5 comments: %v; over 700: %v", few, many)
	if many > 2*few+time.Millisecond {
		t.Errorf("700 comments make the frame %v, against %v over 5", many, few)
	}
}
