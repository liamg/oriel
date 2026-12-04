package settings_test

import (
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
)

// Picking another theme eases the whole window to it: its base background is between the two themes' as it
// switches, the new one's once settled, and the frame drawn then is the one the new theme draws from the start.
func TestPickingAThemeCrossfades(t *testing.T) {
	s := apptest.New(t, apptest.Options{WorkDir: t.TempDir()})
	o := s.UI().Options()
	o.ReducedMotion = false
	s.UI().SetOptions(o)
	s.Quiet()
	base := func() render.Color {
		for _, op := range s.List().Ops {
			if op.Kind == render.OpBackdrop {
				return op.Color
			}
		}
		return render.Color{}
	}
	from := base()
	s.Run("settings.set", registry.Args{"name": "ui.theme", "value": "nord"})
	s.Retheme()
	s.SetNow(s.Now().Add(30 * time.Millisecond))
	s.Frame()
	mid := base()
	for range 40 {
		s.SetNow(s.Now().Add(time.Second / 120))
		s.Frame()
	}
	end := base()
	if s.UI().Theme().Name != "nord" {
		t.Fatalf("settled, the theme is %q, want nord", s.UI().Theme().Name)
	}
	if mid == from || mid == end {
		t.Errorf("30ms into the switch the background is %v, want between %v and %v", mid, from, end)
	}
	if end != s.UI().Theme().C(theme.BgBase) {
		t.Errorf("settled, the background is %v, want nord's %v", end, s.UI().Theme().C(theme.BgBase))
	}
}
