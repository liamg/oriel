package review_test

import (
	"strings"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/review"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
)

// A finding's note is the user's and its outgoing part the author's: the card shows both, the note apart. The agent's
// later reply on it can carry new words for the author: Use in review puts them in the review in place of the
// finding's, the finding's card says it's replaced, and the review posts them, under the badge, with no note; Submit
// review keeps the note folded under them.
func TestUseAReplysWordsInTheReview(t *testing.T) {
	s, lw, hub, pr, id, _ := prReviewScene(t, false)
	a := lw.Fake.WaitStarted(t)
	for a.Spec.Pack.Name != "review" {
		a = lw.Fake.WaitStarted(t)
	}
	a.Call(t, "comment", map[string]any{"file": "bucket.go", "line": 3, "severity": "high", "category": "correctness",
		"body": "Take ignores n: checked every caller.", "outgoing": "Takes one whatever the cost."})
	var th core.Thread
	s.UntilState("the finding", func(st core.State) bool {
		sess, _ := st.Session(id)
		for _, t := range sess.Snapshot().Threads {
			if len(t.Comments) > 0 && t.Comments[0].Outgoing == "Takes one whatever the cost." {
				th = t
			}
		}
		return th.ID != ""
	})
	if out := a.Call(t, "reply", map[string]any{"thread": string(th.ID), "body": "It reads better as a question.",
		"outgoing": "Could Take charge the request's cost rather than 1?"}); !strings.Contains(out, "outgoing part") {
		t.Errorf("reply said %q", out)
	}
	pick := func() core.ReviewPick {
		sess, _ := s.Store().State().Session(id)
		if d := review.ReviewDraft(sess.Snapshot()); d != nil {
			return d.Picks[string(th.ID)]
		}
		return core.ReviewPick{}
	}

	s.Run("request.open", registry.Args{"thread": string(th.ID)})
	s.Until("the finding and the reply, each with its part for the author", func() bool {
		return s.Has("Take ignores n: checked every caller.", "It reads better as a question.", "FOR @MKHAN", "Use in review", "✓ in your review")
	})
	s.WantFrame("Takes one whatever the cost.", "Could Take charge the request's cost rather than 1?", "not in your review", "CORRECTNESS: HIGH")
	s.Lint("a review item's outgoing parts")

	s.ClickOn("Use in review")
	s.UntilState("the reply's words in the review, kept", func(core.State) bool {
		p := pick()
		return p.Body == "Could Take charge the request's cost rather than 1?" && p.From != "" && p.State == core.PickKeep
	})
	s.Until("the finding's words replaced", func() bool { return s.Has("replaced", "✓ in your review") && !s.Has("not in your review") })

	s.Run("review.send.open", nil)
	s.Until("Submit review, the words from the reply", func() bool {
		return s.Has("from reply", "AS THE AUTHOR WILL SEE IT", "Could Take charge the request's cost rather than 1?")
	})
	s.ClickText("▸ FAKE'S NOTE TO YOU")
	s.Until("the note to you, unfolded under the words", func() bool {
		return s.Has("▾ FAKE'S NOTE TO YOU") && strings.Count(s.Text(), "Take ignores n: checked every caller.") == 2 // its tab's title, and the note
	})
	a.Call(t, "reply", map[string]any{"thread": string(firstThread(s, id)), "body": "**Request changes**\n\nThe cost isn't charged.", "no_outgoing": true})
	s.Until("the review to post", func() bool { return s.Has("Post: Request changes") })
	s.ClickText("Post: Request changes")
	s.Until("the review on GitHub", func() bool { return len(hub.ReviewComments("acme/api", pr.Number)) == 1 })
	badge := "![correctness: high](https://img.shields.io/badge/correctness-high-EF6C00)\n\n"
	if cs := hub.ReviewComments("acme/api", pr.Number); cs[0].Body != badge+"Could Take charge the request's cost rather than 1?" {
		t.Errorf("posted %q", cs[0].Body)
	}

	s.Run("request.open", registry.Args{"thread": string(th.ID)})
	s.Until("the reply's words, sent in the review", func() bool { return s.Has("✓ sent in your review") && !s.Has("Use in review") })
}

// firstThread is the review's request: its first thread on no line.
func firstThread(s *apptest.Scene, id core.SessionID) core.ThreadID {
	sess, _ := s.Store().State().Session(id)
	for _, t := range sess.Snapshot().Threads {
		if t.Anchor == nil && t.Hosted == nil {
			return t.ID
		}
	}
	return ""
}
