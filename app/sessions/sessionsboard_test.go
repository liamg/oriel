package sessions_test

import (
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/render"
)

// in says the list named list (a board's column) holds a node named name.
func in(s *apptest.Scene, list, name string) bool {
	l := s.FindRole(render.RoleList, list)
	if l == nil {
		return false
	}
	var find func(n *render.AccessNode) bool
	find = func(n *render.AccessNode) bool {
		if n.Name == name {
			return true
		}
		for _, k := range n.Children {
			if find(k) {
				return true
			}
		}
		return false
	}
	return find(l)
}

// Home › Sessions is every session: a board with a column for each status, which folds to its count, and a list
// with the archived ones folded at its foot; / filters both by name, repo, kind or status, and a click brings a
// session to the front.
func TestHomeSessionsBoard(t *testing.T) {
	s := apptest.New(t, apptest.Options{WorkDir: t.TempDir(), Size: render.Point{X: 1700, Y: 1000}})
	mk := func(id, name string, kind core.Kind, st core.Status, repo string, tasks ...core.TaskStatus) core.SessionState {
		se := core.SessionState{ID: core.SessionID(id), Name: name, Kind: kind, Status: st, Projects: []core.Project{{Name: repo, Dir: t.TempDir(), Primary: true}}}
		for i, ts := range tasks {
			se.Tasks = append(se.Tasks, core.Task{ID: string(rune('a' + i)), Subject: "task", Status: ts})
		}
		return se
	}
	old := mk("s6", "old spike", core.KindWork, core.StatusQuiet, "api")
	old.Archived = true
	for _, se := range []core.SessionState{
		mk("s1", "ENG-2231 search api", core.KindWork, core.StatusNeedsYou, "api", core.TaskCompleted, core.TaskCompleted, core.TaskPending),
		mk("s2", "pricing-rounding", core.KindPlan, core.StatusWorking, "pricing"),
		mk("s3", "search-indexer", core.KindWork, core.StatusCI, "indexer"),
		mk("s4", "admin filters", core.KindWork, core.StatusReviewer, "admin"),
		mk("s5", "sql migration check", core.KindJob, core.StatusQuiet, "db"),
		old,
	} {
		s.Apply(core.SessionSynced{Session: se})
	}
	s.Run("sessions.open", nil)
	s.Until("the board", func() bool { return s.Has("SESSIONS", "5 sessions · 1 need you · 1 working · 0 in tabs") })
	for col, name := range map[string]string{"Needs you": "ENG-2231 search api", "Working": "pricing-rounding", "CI": "search-indexer",
		"In review": "admin filters", "Quiet": "sql migration check"} {
		if !in(s, col, name) {
			t.Errorf("%s isn't in the %s column", name, col)
		}
	}
	if s.Has("old spike") {
		t.Error("an archived session is on the board")
	}
	s.WantFrame("2/3")

	s.Click(apptest.Centre(s.Node("Working, 1").Bounds), 0)
	s.Until("Working folded to its count", func() bool { return !in(s, "Working", "pricing-rounding") && s.Find("Working, 1") != nil })

	s.Click(apptest.Centre(s.Within("Show sessions as", "list").Bounds), 0)
	s.Until("the list, archived folded", func() bool {
		return s.Has("NEEDS YOU · 1", "▸ ARCHIVED · 1", "pricing-rounding") && !s.Has("old spike")
	})
	s.Click(apptest.Centre(s.Node("Archived sessions").Bounds), 0)
	s.Until("the archived sessions", func() bool { return s.Has("old spike") })
	s.Run("sessions.view.toggle", nil)

	s.TypeInto("Filter sessions", "job")
	s.Until("only the job", func() bool {
		return s.Has("sql migration check") && !s.Has("search-indexer") && !s.Has("ENG-2231 search api")
	})
	s.Click(apptest.Centre(s.Node("sql migration check").Bounds), 0)
	s.UntilState("the job in front", func(st core.State) bool { return st.Focus == "s5" && !st.Home })
}
