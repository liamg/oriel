package sessions_test

import (
	"testing"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
)

// A plan's agent asks with its own question tool, and the hook carrying the question gives up before you answer:
// the question leaves the queue, and the dialog the agent's terminal falls back on needs you in its place, at the top
// of the window, until it's answered there; Go to terminal opens it.
func TestAQuestionLeftToTheTerminalStillNeedsYou(t *testing.T) {
	w, a, _ := planSession(t)
	w.WaitFrame("the plan view", func(s string) bool { return apptest.HasAll(s, "DOCS", "SOURCE") })
	a.Emit(agent.Question{ID: "q1", Questions: []core.Question{{Question: "Which colour do you want?", Header: "Colour", Options: []string{"Red", "Blue"}}}})
	w.WaitAccess("the question counted", func(w *apptest.Window) bool { return w.Access("1 needs you") != nil })
	w.Run("needs.open", nil)
	w.WaitText("Fake asks: Which colour do you want?")

	a.Emit(agent.AskWithdrawn{ID: "q1"})
	a.Emit(agent.Dialog{Title: "Which colour do you want?", Shown: true})
	w.WaitFrame("the terminal's dialog in the question's place", func(s string) bool {
		return apptest.HasAll(s, "Fake waits on its terminal", "Which colour do you want?", "Go to terminal", "1 needs you")
	})
	w.UntilState("the question gone", func(st core.State) bool {
		se, ok := st.Session(apptest.Named(st, "rounding"))
		return ok && len(se.Snapshot().Asks) == 1 && se.Snapshot().Asks[0].Kind == core.AskTerminal
	})
	w.ClickText("Go to terminal")
	w.WaitText("agent · " + string(w.Host.State().Focus))
	a.Emit(agent.Dialog{})
	w.WaitGone("Fake waits on its terminal")
}
