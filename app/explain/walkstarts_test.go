package explain_test

import (
	"strings"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/apptest/rig"
	"github.com/liamg/oriel/app/explain"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/gitx/gittest"
	"github.com/liamg/oriel/registry"
)

// walkShows says the frame shows the walkthrough being asked for or the walkthrough itself: anything else in the
// tab (an empty page, a message about no walkthrough) leaves the user with nothing. /04 is the step dock's count.
func walkShows(s *apptest.Scene) bool {
	text := s.Text()
	return strings.Contains(text, "Asking for a walkthrough of the change") || strings.Contains(text, "/04")
}

// Explain this change from the omnibox is busy from Enter until the walkthrough is drawn: no frame shows the tab
// with nothing in it.
func TestExplainChangeFromTheOmniboxIsBusyUntilTheWalkthrough(t *testing.T) {
	s, f, _, _ := walkScene(t)
	s.Run("omnibox.open", registry.Args{"query": "explain this change"})
	s.Frames(2)
	s.Submits("Explain this change", func() { s.Press("<CR>") },
		func() bool { return s.Showing(explain.ExplainChangeView) && !walkShows(s) },
		func() bool { return strings.Contains(s.Text(), "Ties round to even") })
	if n := len(f.Asked()); n != 1 {
		t.Errorf("asked %d times, want 1", n)
	}
}

// The walkthrough's tab shown with no walkthrough held (the layout bringing it back) explains the change straight
// away.
func TestExplainChangeTabShownExplains(t *testing.T) {
	s, f, _, _ := walkScene(t)
	s.Submits("the walkthrough's tab", func() {
		s.Run("view.open", registry.Args{"id": explain.ExplainChangeView, "place": "tab", "title": "Explain this change"})
	}, func() bool { return !walkShows(s) }, func() bool { return strings.Contains(s.Text(), "Ties round to even") })
	if n := len(f.Asked()); n != 1 {
		t.Errorf("asked %d times, want 1", n)
	}
}

// A walkthrough is kept with its directory: away to another session's and back, Explain this change shows it as it
// was, not asked for again.
func TestExplainChangeKeptAcrossSessions(t *testing.T) {
	s, f, pricing, _ := walkScene(t)
	s.Run("explain.change.open", nil)
	walkSettle(s)
	walkKeys(s, "<Right>")
	wantText(t, s, "step 2", "step 2/4")
	win, _ := kit.WindowOf(s.Registry())
	move := func(to string) {
		t.Helper()
		if err := win.Reopen(to, ""); err != nil {
			t.Fatal(err)
		}
		s.Reopen()
	}
	move(t.TempDir())
	move(pricing)
	s.Run("explain.change.open", nil)
	s.UntilEach("the walkthrough back", func(int) {
		if s.Showing(explain.ExplainChangeView) && !walkShows(s) {
			t.Fatalf("back on the change, the walkthrough's tab shows nothing:\n%s", s.Text())
		}
	}, func() bool { return s.Showing(explain.ExplainChangeView) && strings.Contains(s.Text(), "step 2/4") })
	if n := len(f.Asked()); n != 1 {
		t.Errorf("asked %d times, want 1", n)
	}
}

// With nothing to explain, the walkthrough's tab says why and what to do, with Try again: no agent to write it,
// then a branch with no changes.
func TestExplainChangeSaysWhyThereIsNothing(t *testing.T) {
	r := gittest.New(t)
	r.Write(map[string]string{"round.go": rig.ExplainBase})
	r.Commit("Ada", "rounding")
	s := apptest.New(t, apptest.Options{WorkDir: r.Dir})
	s.WaitGit()
	s.Run("explain.change.open", nil)
	walkSettle(s)
	wantText(t, s, "no agent", "Explaining code needs an agent, and none is running", "Try again")

	f := &apptest.FakeExplainer{}
	s.Registry().Contribute(registry.Explainer{Name: "fake", Explain: f.Explain})
	s.ClickTop("Try again")
	walkSettle(s)
	wantText(t, s, "no change", "There's nothing to explain yet: this branch has no changes", "Make a change, then try again.", "Try again")
	if n := len(f.Asked()); n != 0 {
		t.Errorf("asked %d times about no change", n)
	}
}
