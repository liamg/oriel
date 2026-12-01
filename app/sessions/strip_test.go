package sessions_test

import (
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/render"
)

// stepsOf are the strip's steps as they read: each one's name, and which is the current one.
func stepsOf(s *apptest.Scene) (names []string, current string) {
	var walk func(n *render.AccessNode, in bool)
	walk = func(n *render.AccessNode, in bool) {
		in = in || n.Role == render.RoleList && n.Name == "Steps"
		if in && n.Role == render.RoleListItem {
			names = append(names, n.Name)
			if n.Selected {
				current = n.Name
			}
		}
		for _, k := range n.Children {
			walk(k, in)
		}
	}
	walk(s.Access(), false)
	return names, current
}

// The strip shows the session's lifecycle as its kind tells it, where it is now in the accent: a work session builds
// until it has a pull request, a plan drafts until its work starts. A click on a step goes to it.
func TestTheStripShowsTheKindsSteps(t *testing.T) {
	work := apptest.SessionScene(t, core.KindWork, apptest.SidebarProjects(t)[:1], apptest.MockupSize)
	work.Frame()
	if names, cur := stepsOf(work); len(names) != 3 || names[0] != "Build" || names[1] != "Ship" || names[2] != "Merged" || cur != "Build" {
		t.Fatalf("a work session's steps read %q, %q current", names, cur)
	}
	plan := apptest.SessionScene(t, core.KindPlan, apptest.SidebarProjects(t)[:1], apptest.MockupSize)
	plan.Frame()
	if names, cur := stepsOf(plan); len(names) != 2 || names[0] != "Draft" || names[1] != "Start work" || cur != "Draft" {
		t.Fatalf("a plan's steps read %q, %q current", names, cur)
	}
	work.Click(apptest.Centre(work.Within("Steps", "Build").Bounds), 0)
	work.Frame()
	if !work.Showing("diff") {
		t.Error("a click on Build didn't open the session's changes")
	}
}
