package shell_test

import (
	"slices"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
)

// A Home section pinned from its row's menu is a tab of its own after Home, with the whole window and no row in
// Home's column; the pin is kept in home.pinned, and the tab's menu puts it back.
func TestPinAHomeSectionAsATab(t *testing.T) {
	s := apptest.New(t, apptest.Options{})
	s.Until("Home's column", func() bool { return s.Find("Home sections") != nil && s.FindRole(render.RoleListItem, "Stats") != nil })
	if menu := s.RightClick(apptest.Centre(s.NodeRole(render.RoleListItem, "Stats").Bounds)); s.Find("Pin as tab") == nil {
		t.Fatalf("Stats' row has no Pin as tab:\n%s", menu)
	}
	s.ClickText("Pin as tab")
	s.Until("Stats' tab", func() bool { return s.FindRole(render.RoleTab, "Stats") != nil && s.Has("pinned from Home") })
	if s.FindRole(render.RoleListItem, "Stats") != nil {
		t.Error("a pinned section is still in Home's column")
	}
	if v, _ := s.Option(kit.HomePinnedOption, registry.At{}); !slices.Equal(v.([]string), []string{"stats"}) {
		t.Errorf("home.pinned is %v", v)
	}

	s.Click(apptest.Centre(s.NodeRole(render.RoleTab, "Stats").Bounds), 0)
	s.Until("Stats with the whole window", func() bool {
		tab := s.FindRole(render.RoleTab, "Stats")
		return tab != nil && tab.Selected && s.Find("Home sections") == nil && s.Find("Stats section") != nil
	})
	if home := s.FindRole(render.RoleTab, "Home"); home == nil || home.Selected {
		t.Error("Home's tab looks in front while a pinned section is")
	}

	s.RightClick(apptest.Centre(s.NodeRole(render.RoleTab, "Stats").Bounds))
	s.ClickText("Unpin, back into Home")
	s.Until("Stats back in Home", func() bool {
		return s.FindRole(render.RoleTab, "Stats") == nil && s.FindRole(render.RoleListItem, "Stats") != nil
	})
}
