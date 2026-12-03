package apptest

import (
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest/rig"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/stats"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/internal/clock"
	"github.com/liamg/oriel/registry"
)

// StatsClock has the stats plugin read the time from c, in loc: a scene's fixed clock.
func (s *Scene) StatsClock(c clock.Clock, loc *time.Location) {
	x := PluginOf[*stats.Stats](s, "stats")
	x.Clock, x.Loc = c, loc
}

// SettleStats frames until the stats plugin has read what it was asked for.
func (s *Scene) SettleStats() {
	s.T.Helper()
	x := PluginOf[*stats.Stats](s, "stats")
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		s.Frame()
		s.RunQueued()
		if !x.Busy() {
			s.Frame()
			s.RunQueued()
			if !x.Busy() {
				return
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	s.T.Fatalf("the stats never settled%s", s.stuck())
}

// StatsScene is the app on the stats rig's session host, on the rig's clock, with pricing-rounding in front and its
// projects' git status read, so a test that moves the clock doesn't age a read still under way: the stats plugin
// reads the scene's clock, in UTC.
func StatsScene(t *testing.T) (*Scene, *rig.Stats, *stats.Stats) {
	t.Helper()
	r := rig.NewStats(t)
	r.Build()
	r.Readings(t)
	work := ""
	if se, ok := r.W.Store().Session(r.IDs["pricing-rounding"]); ok {
		work = kit.SessionDir(se.Snapshot()) // the window a session in front opens on
	}
	s := New(t, Options{Config: func(cfg *Config) { Connect(r.W, r.Claude, r.Codex)(cfg); cfg.WorkDir = work }})
	s.SetNow(rig.StatsNow)
	x := PluginOf[*stats.Stats](s, "stats")
	x.Clock, x.Loc = s.Clock(), time.UTC
	rig.WaitState(t, s.Store(), "the sessions and readings", func(st core.State) bool {
		return !st.Machine.Sampled.IsZero() && len(st.Sessions) == len(rig.FxSessions) && len(st.Usage) == 2 &&
			st.Usage[0].Sampled.After(rig.StatsNow.Add(-time.Minute))
	})
	s.Apply(core.SessionFocused{ID: r.IDs["pricing-rounding"]})
	if err := s.Registry().Options().Set(stats.AccountsOption, registry.LayerUser, registry.At{}, map[string]string{rig.WorkAccount: "Work"}); err != nil {
		t.Fatal(err)
	}
	// A session's stats tab as wide as the main area, not in its conversation's half of it.
	if err := s.Registry().Options().Set("layout.companion", registry.LayerUser, registry.At{}, "tabs"); err != nil {
		t.Fatal(err)
	}
	s.SettleGit()
	return s, r, x
}
