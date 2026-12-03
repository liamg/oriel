package sessions_test

import (
	"strings"
	"testing"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
)

// A plan's agent asks with its own question tool, and the hook carrying the question gives up before you answer:
// the question goes, and the dialog the agent's terminal falls back on needs you in its place, a prompt and the bar
// under the strip, until it's answered there; Go to terminal opens it.
func TestAQuestionLeftToTheTerminalStillNeedsYou(t *testing.T) {
	w, a, _ := planSession(t)
	w.WaitFrame("the plan view", func(s string) bool { return apptest.HasAll(s, "DOCS", "ON THE WHOLE PLAN") })
	a.Emit(agent.Question{ID: "q1", Questions: []core.Question{{Question: "Which colour do you want?", Header: "Colour", Options: []string{"Red", "Blue"}}}})
	w.WaitAccess("the question counted", func(w *apptest.Window) bool { return w.Access("1 needs you") != nil })
	w.WaitAccess("the question's prompt", func(w *apptest.Window) bool { return w.Access("Fake asks: Which colour do you want?") != nil })
	w.Run("needs.dismiss", nil)
	w.WaitFrame("the session waiting on you", func(s string) bool {
		return apptest.HasAll(s, "WAITING ON YOU", "Fake asks: Which colour do you want?", "Answer")
	})

	a.Emit(agent.AskWithdrawn{ID: "q1"})
	a.Emit(agent.Dialog{Title: "Which colour do you want?", Shown: true})
	w.WaitFrame("the terminal's dialog in the question's place", func(s string) bool {
		return apptest.HasAll(s, "WAITING ON YOU", "Fake asks in its terminal: Which colour do you want?", "Go to terminal", "1 needs you")
	})
	w.UntilState("the question gone", func(st core.State) bool {
		se, ok := st.Session(apptest.Named(st, "rounding"))
		return ok && len(se.Snapshot().Asks) == 1 && se.Snapshot().Asks[0].Kind == core.AskTerminal
	})
	w.ClickTop("Go to terminal")
	w.WaitText("agent · " + string(w.Host.State().Focus))
	a.Emit(agent.Dialog{})
	w.WaitGone("WAITING ON YOU")
}

// A question comes up over the window wherever you are in its session; put off, the bar under the strip still says
// the agent waits on you, until it's answered, and its Answer brings the question back to answer.
func TestAPutOffQuestionWaitsUnderTheStrip(t *testing.T) {
	w, a, _ := planSession(t)
	w.WaitFrame("the plan view", func(s string) bool { return apptest.HasAll(s, "DOCS", "ON THE WHOLE PLAN") })
	answer := a.Expect("q1")
	a.Emit(agent.Question{ID: "q1", Questions: []core.Question{{Question: "Which colour do you want?", Header: "Colour", Options: []string{"Red", "Blue"}}}})
	w.WaitAccess("the question's prompt", func(w *apptest.Window) bool { return w.Access("Fake asks: Which colour do you want?") != nil })
	w.Run("needs.dismiss", nil)
	w.WaitFrame("the bar, the prompt put off", func(s string) bool {
		return apptest.HasAll(s, "WAITING ON YOU", "Fake asks: Which colour do you want?") && !strings.Contains(s, "Blue")
	})
	w.ClickAccessIn("Waiting on you", "Answer")
	w.WaitAccess("the question's prompt again", func(w *apptest.Window) bool { return w.Access("Fake asks: Which colour do you want?") != nil })
	w.ClickTop("Blue")
	if d := apptest.Recv(t, "the agent's answer", answer); d.Answers["Which colour do you want?"] != "Blue" {
		t.Errorf("the agent was answered %+v", d)
	}
	w.WaitGone("WAITING ON YOU")
}

// A lost login holds the agent as a question does: its banner put off, the bar under the strip still says so, and
// Answer brings the banner back.
func TestAPutOffLoginWaitsUnderTheStrip(t *testing.T) {
	w, a, _ := planSession(t)
	w.WaitFrame("the plan view", func(s string) bool { return apptest.HasAll(s, "DOCS", "ON THE WHOLE PLAN") })
	a.LoseLogin("OAuth token revoked")
	st := w.UntilState("the login asked", func(st core.State) bool {
		se, ok := st.Session(apptest.Named(st, "rounding"))
		return ok && len(se.Snapshot().Asks) == 1 && se.Snapshot().Asks[0].Kind == core.AskLogin
	})
	se, _ := st.Session(apptest.Named(st, "rounding"))
	key := "asks/" + string(se.ID()) + "/" + se.Snapshot().Asks[0].ID
	w.WaitAccess("the login's banner", func(w *apptest.Window) bool { return w.Access("Needs you now") != nil })
	w.Run("needs.dismiss", registry.Args{"id": key})
	w.WaitFrame("the bar, the banner put off", func(s string) bool {
		return apptest.HasAll(s, "WAITING ON YOU", "Fake needs you to log in")
	})
	w.WaitAccess("the banner gone", func(w *apptest.Window) bool { return w.Access("Needs you now") == nil })
	w.ClickAccessIn("Waiting on you", "Answer")
	w.WaitAccess("the login's banner again", func(w *apptest.Window) bool { return w.Access("Needs you now") != nil })
}
