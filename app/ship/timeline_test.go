package ship_test

import (
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest"
	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/registry"
)

// A raised PR's tab shows its timeline beside the overview: what happened to it, oldest first, a run of one person's
// pushes as one ("pushed 3 commits"), CI once per head and the reviews, in plain words. It's read again when the PR
// is, and a click on an event opens it on the code host.
func TestPRTabShowsTheTimeline(t *testing.T) {
	s, _, hub, se, pr := raisedScene(t)
	x := shipOf(s)
	s.Run("ship.pr.open", registry.Args{"project": "search-api"})
	s.Quiet()
	s.WantFrame("TIMELINE", "opened this")
	if strings.Contains(s.TimelineText(), "pushed") {
		t.Fatalf("a push in the timeline before any:\n%s", s.TimelineText())
	}

	hub.EditPR("acme/search-api", pr.Number, func(p *gh.PR) { p.Created = s.Now().Add(-3 * time.Hour) })
	apptest.PRStory(hub, "acme/search-api", pr.Number, s.Now().Add(-2*time.Hour))
	read := func() time.Time { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.PRRead }
	was := read()
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "the PR read again", func() bool { return read().After(was) })
	s.Run("review.threads.sync", nil) // the status line's reviews read after the story too, not by a poll some time
	s.Quiet()
	s.WantFrame("priya", "approved", "PR 1 approved")
	s.Lint("the PR tab with its timeline")
	tl := s.TimelineText()
	apptest.WantInOrder(t, tl, append([]string{"opened this"}, apptest.PRStoryLines...))
	if strings.Contains(tl, "pushed 4 commits") || strings.Count(tl, "CI failed") != 1 {
		t.Errorf("the pushes or CI aren't grouped as they happened:\n%s", tl)
	}

	s.ClickText("requested changes")
	if n := len(s.Desktop.Opened); n == 0 || !strings.Contains(s.Desktop.Opened[n-1], "#pullrequestreview-") {
		t.Errorf("the review opened %v", s.Desktop.Opened)
	}
	s.Golden("ship-pr-timeline")
}
