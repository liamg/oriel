package sessions_test

import (
	"strings"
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

// The strip shows the session's lifecycle as its kind tells it, where it is now in the accent: a plan drafts until its
// work starts. Work has none, since each of its repos ships on its own: their open PRs are chips in the strip. A click
// on a step goes to it.
func TestTheStripShowsTheKindsSteps(t *testing.T) {
	work := apptest.SessionScene(t, core.KindWork, apptest.SidebarProjects(t)[:1], apptest.MockupSize)
	work.Frame()
	if names, _ := stepsOf(work); len(names) != 0 {
		t.Fatalf("a work session has steps %q", names)
	}
	plan := apptest.SessionScene(t, core.KindPlan, apptest.SidebarProjects(t)[:1], apptest.MockupSize)
	se, _ := plan.Store().State().Session(plan.Store().State().Focus)
	st := se.Snapshot()
	st.StartWork = true // planning
	if err := plan.Store().Apply(core.SessionSynced{Session: st}); err != nil {
		t.Fatal(err)
	}
	plan.Frame()
	if names, cur := stepsOf(plan); len(names) != 2 || names[0] != "Draft" || names[1] != "Start work" || cur != "Draft" {
		t.Fatalf("a plan's steps read %q, %q current", names, cur)
	}
	plan.Click(apptest.Centre(plan.Within("Steps", "Start work").Bounds), 0)
	plan.Until("the Start work dialog", func() bool { return strings.Contains(plan.Text(), "START WORK") })
}
