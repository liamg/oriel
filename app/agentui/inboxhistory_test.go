package agentui_test

import (
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
)

// An answered card's row in the Inbox panel opens it in full under the row, as one waiting does, but with nothing
// left to answer: its actions are gone. A second click closes it.
func TestAnAnsweredInboxCardOpensInFull(t *testing.T) {
	s := apptest.New(t, apptest.Options{})
	var deployed []string
	s.Registry().Command(registry.Command{ID: "deploy.approve", Run: func(_ registry.Ctx, a registry.Args) error {
		deployed = append(deployed, a.String("env"))
		return nil
	}})
	s.Lua(`L.inbox.add({ id = "d1", type = "deploy", title = "Deploy api to prod?", kicker = "deploys · approval",
		detail = "3 services · build 1842", code = "kubectl rollout restart api", interrupt = true,
		actions = { { label = "Approve", key = "y", primary = true, command = "deploy.approve", args = { env = "prod" } } } })`)
	s.Frame()
	s.ClickTop("Approve")
	s.Frame()
	if len(deployed) != 1 {
		t.Fatalf("Approve ran deploy.approve with %v", deployed)
	}
	s.Run("inbox.open", nil)
	s.Frame()
	if strings.Contains(s.Text(), "kubectl rollout restart api") {
		t.Fatal("the answered card is open before it's chosen")
	}
	s.Click(apptest.Centre(s.Node("Deploy api to prod? (answered)").Bounds), 0)
	s.Frame()
	s.WantFrame("DEPLOYS · APPROVAL", "3 services · build 1842", "kubectl rollout restart api")
	if s.FindRole(render.RoleButton, "Approve") != nil {
		t.Error("the answered card still offers Approve")
	}
	s.Click(apptest.Centre(s.Node("Deploy api to prod? (answered)").Bounds), 0)
	s.Frame()
	if strings.Contains(s.Text(), "kubectl rollout restart api") {
		t.Error("a second click left the card open")
	}
}

// An agent's answered permission shows what it asked once chosen in the Inbox panel, without its answers.
func TestAnAnsweredAskOpensInFull(t *testing.T) {
	s := apptest.New(t, apptest.Options{})
	s.SetNow(apptest.At(14, 30, 0))
	se := core.SessionState{ID: "flaky-e2e", Name: "flaky-e2e", Kind: core.KindWork, Status: core.StatusPermission,
		Agent: core.AgentState{Provider: "claude", Running: true},
		Asks: []core.Ask{{ID: "g1", Kind: core.AskGateway, Tool: "oriel__push", Summary: "git push origin rethink/rounding",
			Detail: "pushes the session's branch to its PR"}}}
	for _, ev := range []core.Event{core.SessionSynced{Session: se}, core.SessionFocused{ID: se.ID}} {
		if err := s.Store().Apply(ev); err != nil {
			t.Fatal(err)
		}
	}
	s.Registry().Command(registry.Command{ID: "ask.answer", Run: func(_ registry.Ctx, a registry.Args) error {
		return s.Store().Apply(core.AskClosed{Session: se.ID, ID: a.String("ask"), Decision: a.String("decision")})
	}})
	s.Frame()
	s.Frame()
	s.SetNow(s.Now().Add(time.Second)) // past the moment a prompt ignores input as it comes up
	s.ClickTop("Allow once")
	s.Until("the prompt answered", func() bool { return !strings.Contains(s.FullText(), "git push origin rethink/rounding") })
	s.Run("inbox.open", nil)
	s.Frame()
	if inInbox(s, "pushes the session's branch to its PR") {
		t.Fatal("the answered ask is open before it's chosen")
	}
	s.Click(apptest.Centre(s.Node(answeredRow(t, s)).Bounds), 0)
	s.Frame()
	if !inInbox(s, "pushes the session's branch to its PR") {
		t.Errorf("the answered ask isn't shown in full:\n%s", s.FullText())
	}
	for _, b := range []string{"Allow once", "Deny"} {
		if s.FindRole(render.RoleButton, b) != nil {
			t.Errorf("the answered ask still offers %s", b)
		}
	}
}

// answeredRow is the label of the Inbox panel's one answered row.
func answeredRow(t *testing.T, s *apptest.Scene) string {
	t.Helper()
	var found []string
	var walk func(n *render.AccessNode)
	walk = func(n *render.AccessNode) {
		if strings.HasSuffix(n.Name, " (answered)") {
			found = append(found, n.Name)
		}
		for _, k := range n.Children {
			walk(k)
		}
	}
	walk(s.Access())
	if len(found) != 1 {
		t.Fatalf("answered rows: %q", found)
	}
	return found[0]
}

// inInbox says text is drawn in the Inbox panel.
func inInbox(s *apptest.Scene, text string) bool {
	b := s.NodeRole(render.RoleRegion, "Inbox").Bounds
	for _, op := range s.List().Ops {
		if op.Kind == render.OpGlyphs && op.Run.Text == text && op.At.X >= b.Min.X && op.At.X < b.Max.X && op.At.Y >= b.Min.Y && op.At.Y <= b.Max.Y {
			return true
		}
	}
	return false
}
