package sessions_test

import (
	"fmt"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/render"
)

// tabsScene is a window, w wide, with a tab open for each of n sessions ("s1"…), the first in front; the last needs
// you.
func tabsScene(t *testing.T, w float32, n int) *apptest.Scene {
	s := apptest.New(t, apptest.Options{WorkDir: t.TempDir(), Size: render.Point{X: w, Y: 800}})
	for i := 1; i <= n; i++ {
		st := core.StatusWorking
		if i == n {
			st = core.StatusNeedsYou
		}
		id := core.SessionID(fmt.Sprint("s", i))
		s.Apply(core.SessionSynced{Session: core.SessionState{ID: id, Name: fmt.Sprintf("session number %d", i), Kind: core.KindWork, Status: st,
			Projects: []core.Project{{Name: "repo", Dir: t.TempDir(), Primary: true}}}}, core.TabOpened{ID: id})
	}
	s.Apply(core.SessionFocused{ID: "s1"})
	return s
}

// menuItems are the menu items on screen, in order.
func menuItems(s *apptest.Scene) []*render.AccessNode {
	var out []*render.AccessNode
	var walk func(n *render.AccessNode)
	walk = func(n *render.AccessNode) {
		if n.Role == render.RoleMenuItem {
			out = append(out, n)
		}
		for _, k := range n.Children {
			walk(k)
		}
	}
	walk(s.UI().AccessTree())
	return out
}

// tab says session name has a tab on the strip.
func tab(s *apptest.Scene, name string) bool { return s.FindRole(render.RoleTab, name) != nil }

// A few tabs show in full. Many shrink to a mark and a name, and those that still don't fit fold into +N ▾, the one in
// front and one that needs you kept on the strip; its menu lists them by status, filters as you type, and brings the
// one picked onto the strip.
func TestTabsShrinkThenFold(t *testing.T) {
	few := tabsScene(t, 1600, 3)
	few.Until("three tabs in full", func() bool {
		return tab(few, "session number 3") && few.Has("⌘3") && few.Find("0 more sessions") == nil
	})

	s := tabsScene(t, 1200, 14)
	var more *render.AccessNode
	s.Until("the overflow", func() bool {
		for n := 1; n <= 14 && more == nil; n++ {
			more = s.Find(fmt.Sprintf("%d more sessions", n))
		}
		return more != nil
	})
	if !tab(s, "session number 1") || !tab(s, "session number 14") {
		t.Error("the session in front, or the one that needs you, isn't on the strip")
	}
	if tab(s, "session number 7") {
		t.Error("every tab is still on the strip")
	}
	if s.Has("⌘2") {
		t.Error("a shrunk tab still shows its key")
	}

	s.Click(apptest.Centre(more.Bounds), 0)
	s.Until("the menu", func() bool { return s.Has("WORKING · ", "session number 7") && s.Find("Filter sessions") != nil })
	s.TypeText("number 7")
	s.Until("filtered", func() bool { return s.Has("WORKING · 1") && !s.Has("session number 8") })
	s.Press("<CR>")
	s.UntilState("session 7 in front", func(st core.State) bool { return st.Focus == "s7" })
	s.Until("session 7 on the strip", func() bool { return tab(s, "session number 7") && !s.Has("WORKING · ") })

	// ↓ moves the pick down the menu, and ⏎ opens it.
	more = nil
	for n := 1; n <= 14 && more == nil; n++ {
		more = s.Find(fmt.Sprintf("%d more sessions", n))
	}
	var first, second string
	s.Click(apptest.Centre(more.Bounds), 0)
	s.Until("the menu again", func() bool {
		items := menuItems(s)
		if len(items) < 2 || !items[0].Selected {
			return false
		}
		first, second = items[0].Name, items[1].Name
		return true
	})
	s.Press("<Down>")
	s.Until("the second picked", func() bool {
		n := s.FindRole(render.RoleMenuItem, second)
		return n != nil && n.Selected
	})
	s.Press("<CR>")
	s.UntilState("the second in front", func(st core.State) bool {
		se, ok := st.Session(st.Focus)
		return ok && se.Name() == second && second != first
	})
}
