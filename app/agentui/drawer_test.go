package agentui_test

import (
	"slices"
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/ui/layout"
)

// The agent console in the drawer, shrunk, is its ticker: who's working, the request it's on, the call running and
// for how long, context and cost. ⌘⇧A opens it whole and shrinks it back; ⌃W S does too, from it; a click on the
// ticker opens it, and one on the open drawer's bar shrinks it again.
func TestTheDrawerShrinksToItsTicker(t *testing.T) {
	s := apptest.SessionScene(t, core.KindWork, apptest.SidebarProjects(t), apptest.MockupSize)
	se, _ := s.Store().State().Session("eng-2310")
	snap := se.Snapshot()
	snap.Agent = core.AgentState{Provider: "fake", Running: true, Working: true, TurnStarted: s.Now().Add(-time.Minute),
		Stats: core.Stats{Context: 62000, ContextMax: 200000, Cost: 1.84}}
	snap.Threads[0].Comments = []core.Comment{{ID: "c1", Author: core.AuthorYou, Body: "Add a fuzz test for the limiter", Delivered: true}}
	snap.Threads[0].Busy = true
	snap.Transcript = []core.Item{{ID: "i1", Kind: core.ItemTool, Tool: "Bash", Title: "Bash go test -fuzz=FuzzBucket", Time: s.Now().Add(-41 * time.Second)}}
	s.Apply(core.SessionSynced{Session: snap}) // it landed with its console in the drawer, shrunk
	s.Frame()
	s.WantFrame("Add a fuzz test for the limiter", "Bash", "go test -fuzz=FuzzBucket", "41s", "ctx 31%", "$1.84", "Activity")
	if s.Showing(kit.AgentConsoleView) {
		t.Error("shrunk, the console shows whole")
	}
	s.Press("<D-A>")
	s.Frame()
	if !s.Showing(kit.AgentConsoleView) {
		t.Fatal("⌘⇧A didn't open the drawer")
	}
	s.Press("<D-A>")
	s.Frame()
	if s.Showing(kit.AgentConsoleView) || !s.Has("Activity") {
		t.Error("⌘⇧A again didn't shrink it to its ticker")
	}
	s.ClickText("Activity")
	s.Frame()
	if !s.Showing(kit.AgentConsoleView) {
		t.Error("a click on the ticker didn't open the drawer")
	}
	s.ClickText("AGENT · FAKE")
	s.Frame()
	if s.Showing(kit.AgentConsoleView) || !s.Has("Activity") {
		t.Error("a click on the open drawer's bar didn't shrink it back to its ticker")
	}
	s.ClickText("Activity")
	s.Frame()
	s.Run("layout.dock.fold", registry.Args{"edge": "bottom"})
	s.Frame()
	if s.Showing(kit.AgentConsoleView) {
		t.Error("layout.dock.fold didn't shrink it")
	}

	// Open, it has no ✕ to lose it by: its dock's ⌄ puts it away, and so does Escape once the agent is idle, back to the
	// ticker.
	snap.Agent.Working = false
	s.Apply(core.SessionSynced{Session: snap})
	s.ClickText("Activity")
	s.Frame()
	if s.Find("Close Agent") != nil {
		t.Error("the open drawer's console has a ✕ that closes it")
	}
	s.Press("<Esc>")
	s.Frame()
	kept := slices.ContainsFunc(s.Host().Layout().All(), func(v layout.ViewRef) bool { return v.ID == kit.AgentConsoleView })
	if s.Showing(kit.AgentConsoleView) || !s.Has("Activity") || !kept {
		t.Error("Escape didn't shrink the drawer back to its ticker, keeping the console")
	}
	s.Press("<D-A>")
	s.Frame()
	s.Click(apptest.Centre(s.Node("Shrink to its edge").Bounds), 0)
	s.Frame()
	if s.Showing(kit.AgentConsoleView) || !s.Has("Activity") {
		t.Error("the dock's ⌄ didn't shrink it to its ticker")
	}
}
