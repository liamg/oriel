package app_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/render"
)

// What sits in the title bar's right end (the plan usage, INBOX, the HUD button and a plugin's button) shares one
// middle line, whatever each one's height.
func TestTitleBarItemsShareAMiddle(t *testing.T) {
	s, _, _ := apptest.StatsScene(t)
	if err := os.WriteFile(filepath.Join(s.ConfigDir, "init.lua"), []byte(`local L = oriel
L.view.override("title-bar.right.95-deploy", function()
  return L.ui.button{ label = "Deploy", on_click = function() end }
end)
`), 0o644); err != nil {
		t.Fatal(err)
	}
	s.ReloadLua()
	s.SettleStats()
	s.Quiet()
	mid := func(n *render.AccessNode) float32 { return (n.Bounds.Min.Y + n.Bounds.Max.Y) / 2 }
	want := mid(s.NodeRole(render.RoleButton, "nothing needs you"))
	for _, label := range []string{"Claude Max usage", "HUD", "Deploy"} {
		n := s.NodeRole(render.RoleButton, label)
		if d := mid(n) - want; d < -0.5 || d > 0.5 {
			t.Errorf("%s is centred at %.1f, the queue's pill at %.1f: %v", label, mid(n), want, n.Bounds)
		}
	}
}
