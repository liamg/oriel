package host

import (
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
