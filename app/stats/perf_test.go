package stats_test

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/stats"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/sysload"
)

// The HUD machine panel's Performance link opens the Performance page, putting the HUD away: Oriel's own load and
// frames, the machine's, the processes Oriel started, by the session each runs for, and what the freshness managers
// keep fresh. Escape closes it.
func TestTheHUDOpensThePerformancePage(t *testing.T) {
	s := apptest.New(t, apptest.Options{})
	s.SetNow(apptest.At(14, 0, 0))
	apptest.PluginOf[*stats.Perf](s, "perf").Every = 50 * time.Millisecond
	se := core.SessionState{ID: "s-perf", Name: "perf-session", Kind: core.KindWork, Status: core.StatusWorking}
	s.Apply(core.SessionSynced{Session: se}, core.SessionFocused{ID: se.ID},
		core.MachineChanged{Machine: core.MachineState{Host: "mbp", Cores: 12, CPU: .34, Mem: 11 << 30, MemTotal: 32 << 30, Sampled: s.Now()}})
	agent := exec.Command("sleep", "30")
	agent.Env = append(os.Environ(), sysload.SessionEnv+"="+string(se.ID))
	if err := agent.Start(); err != nil {
		t.Skip("no sleep:", err)
	}
	t.Cleanup(func() { _ = agent.Process.Kill(); _ = agent.Wait() })

	s.Run("hud.toggle", nil)
	s.Frame()
	s.ClickText("Performance ↗")
	s.Frame()
	if !s.Shown("perf") || s.Find("Performance section") == nil {
		t.Fatalf("no Performance page:\n%s", s.Text())
	}
	s.Until("two samples of the processes", func() bool {
		text := s.Text()
		return strings.Contains(text, "oriel (this window)") && strings.Contains(text, "sleep 30") && !strings.Contains(text, "—\nof a core")
	})
	text := s.Text()
	for _, want := range []string{"ORIEL", "GOROUTINES", "FRAMES", "THIS MACHINE", "34%", "DISK FREE", "SESSIONS", "perf-session", "PROCESSES",
		"WATCHES", "reviews.requested"} {
		if !strings.Contains(text, want) {
			t.Errorf("the page lacks %q:\n%s", want, text)
		}
	}
	s.Press("<Esc>")
	s.Frame()
	if s.Shown("perf") || s.Find("Performance section") != nil {
		t.Error("Escape didn't go back to the session")
	}
}
