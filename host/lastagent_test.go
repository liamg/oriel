package host

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/liamg/oriel/core"
)

// The agent last picked to start a session on outlives Oriel: it's back after a restart.
func TestTheLastAgentPickedSurvivesARestart(t *testing.T) {
	r := newRig(t)
	want := core.LastAgent{Provider: "claude", Model: "opus"}
	if err := r.w.Store().Apply(core.AgentPicked{LastAgent: want}); err != nil {
		t.Fatal(err)
	}
	r.restart()
	if got := r.w.Store().State().LastAgent; got != want {
		t.Errorf("after a restart the last agent picked is %+v, want %+v", got, want)
	}
}

// A host that's closed writes nothing more to its home: a pick a late caller applies after Close isn't saved, so a
// home removed once the host has closed stays removed.
func TestAClosedHostSavesNoMorePicks(t *testing.T) {
	r := newRig(t)
	if err := r.w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := r.w.Store().Apply(core.AgentPicked{LastAgent: core.LastAgent{Provider: "claude"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.home, "last-agent.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a pick after Close was saved: %v", err)
	}
}
