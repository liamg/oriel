package ship_test

import (
	"strings"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/ship"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
)

// submitRig is the Ship page's search-api with x.go uncommitted, read.
func submitRig(t *testing.T) (*apptest.Scene, *ship.Ship, core.SessionState, func() ship.Read) {
	s, _, _, se, _ := shipScene(t)
	x := shipOf(s)
	writeFiles(t, shipDir(se, "search-api"), map[string]string{"x.go": "package x\n"})
	s.Run("ship.refresh", nil)
	read := func() ship.Read { sh, _ := x.ShipOf(se.ID, "search-api"); return sh }
	shipSettle(s, t, "the file", func() bool { return len(read().Files) == 1 })
	return s, x, se, read
}

// Commit shows Committing until the commit is read: no frame shows the file uncommitted with the button back.
func TestCommitShowsBusyUntilTheCommitShows(t *testing.T) {
	s, x, se, read := submitRig(t)
	s.Run("ship.open", nil)
	s.Until("the commit box", func() bool { return s.Find("Commit message") != nil })
	s.TypeInto("Commit message", "feat: x")
	s.Submits("the commit", func() { s.ClickOn("Commit") },
		func() bool { return x.Doing(se.ID, "search-api") == "" && read().Commits == 0 },
		func() bool { return x.Doing(se.ID, "search-api") == "" && read().Commits == 1 })
	if strings.Contains(s.Text(), "feat: x") && s.Find("Commit message") != nil && s.Node("Commit message").Value == "feat: x" {
		t.Errorf("committed, the message is back in the box:\n%s", s.Text())
	}
}

// Raising shows Creating until the PR is in the tab: the form never comes back on the way.
func TestRaiseShowsBusyUntilThePRShows(t *testing.T) {
	s, x, se, read := submitRig(t)
	s.Run("ship.commit", registry.Args{"project": "search-api", "message": "feat: x"})
	shipSettle(s, t, "the commit", func() bool { return read().Commits == 1 })
	s.Run("ship.pr.open", registry.Args{"project": "search-api"})
	s.Until("the Raise PR tab", func() bool { return strings.Contains(s.Text(), "RAISE PR") })
	busy := false
	s.Submits("the raise", func() { s.ClickOn("Push + raise PR") },
		func() bool {
			if x.Doing(se.ID, "search-api") != "" {
				busy = true
			}
			return busy && x.Doing(se.ID, "search-api") == "" && (read().PR == nil || strings.Contains(s.Text(), "RAISE PR"))
		},
		func() bool { return x.Doing(se.ID, "search-api") == "" && read().PR != nil })
	if !busy {
		t.Error("the raise never showed it was under way")
	}
	s.WantFrame("Edit PR", "feat: x")
}

// Updating a PR shows Updating until the new title is in the overview: neither the form nor the old title shows on
// the way.
func TestUpdateShowsBusyUntilTheEditShows(t *testing.T) {
	s, x, se, read := submitRig(t)
	s.Run("ship.commit", registry.Args{"project": "search-api", "message": "feat: x"})
	shipSettle(s, t, "the commit", func() bool { return read().Commits == 1 })
	s.Run("ship.raise", registry.Args{"project": "search-api", "title": "feat: x", "body": "x"})
	shipSettle(s, t, "the PR", func() bool { return read().PR != nil && x.Doing(se.ID, "search-api") == "" })
	s.Run("ship.pr.open", registry.Args{"project": "search-api", "edit": true})
	s.Until("the form", func() bool { return strings.Contains(s.Text(), "Update PR") })
	s.TypeInto("Title", "!")
	busy := false
	s.Submits("the update", func() { s.ClickOn("Update PR") },
		func() bool {
			if x.Doing(se.ID, "search-api") != "" {
				busy = true
			}
			if !busy {
				return false
			}
			form, overview := strings.Contains(s.Text(), "EDIT PR #"), s.Find("Edit PR") != nil
			return form && x.Doing(se.ID, "search-api") == "" || overview && !strings.Contains(s.Text(), "feat: x!")
		},
		func() bool { return x.Doing(se.ID, "search-api") == "" && read().PR.Title == "feat: x!" })
	s.WantFrame("feat: x!", "Edit PR")
}

// Pushing shows Pushing until the push is read: no frame offers the push again with the commit unpushed.
func TestPushShowsBusyUntilThePushShows(t *testing.T) {
	s, x, se, read := submitRig(t)
	s.Run("ship.commit", registry.Args{"project": "search-api", "message": "feat: x"})
	shipSettle(s, t, "the commit", func() bool { return read().Commits == 1 })
	s.Run("ship.open", nil)
	s.Until("the push", func() bool { return s.Find("Push") != nil || s.Find("Push all") != nil })
	label := "Push"
	if s.Find("Push all") != nil {
		label = "Push all"
	}
	s.Submits("the push", func() { s.ClickOn(label) },
		func() bool { return x.Doing(se.ID, "search-api") == "" && !read().Pushed },
		func() bool { return x.Doing(se.ID, "search-api") == "" && read().Pushed })
}
