package ship_test

import (
	"strings"
	"testing"

	"github.com/liamg/oriel/agent/agenttest"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/registry"
)

// prCreate has the agent call pr_create, as it would over MCP, and waits for its answer with the window running.
func prCreate(t *testing.T, s *apptest.Scene, a *agenttest.FakeSession, args map[string]any) (string, error) {
	t.Helper()
	type answer struct {
		out string
		err error
	}
	ch := make(chan answer, 1)
	go func() {
		out, err := a.CallErr("pr_create", args)
		ch <- answer{out, err}
	}()
	var got answer
	done := false
	s.Until("pr_create's answer", func() bool {
		select {
		case got = <-ch:
			done = true
		default:
		}
		return done
	})
	return got.out, got.err
}

// The agent raises the PR itself with pr_create: pushed and raised from its saved draft, through the ShipRaise hooks
// a press of Push + raise goes through, a veto's reason in its answer.
func TestTheAgentRaisesThePRWithPRCreate(t *testing.T) {
	s, lw, hub, se, _ := shipScene(t)
	x := shipOf(s)
	agent := lw.Fake.WaitStarted(t)
	writeFiles(t, shipDir(se, "search-api"), map[string]string{"x.go": "package x\n"})
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "the file", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return len(sh.Files) == 1 })
	s.Run("ship.commit", registry.Args{"project": "search-api", "message": "feat: x"})
	shipSettle(s, t, "the commit", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.Commits == 1 })
	agent.Call(t, "pr_draft", map[string]any{"project": "search-api", "title": "feat(api): add x", "body": "## What\nAdds x.\n"})

	if _, err := prCreate(t, s, agent, nil); err == nil || !strings.Contains(err.Error(), "say which project") {
		t.Errorf("pr_create with no project in a session of two: %v", err)
	}
	vetoed := false
	s.Registry().Hook(registry.Hook{Event: "ShipRaise", Fn: func(_ registry.Ctx, ev any) (registry.Verdict, error) {
		if !vetoed {
			vetoed = true
			return registry.Verdict{Veto: true, Reason: "verify the change first"}, nil
		}
		return registry.Verdict{}, nil
	}})
	if _, err := prCreate(t, s, agent, map[string]any{"project": "search-api"}); err == nil || !strings.Contains(err.Error(), "verify the change first") {
		t.Fatalf("a vetoed pr_create answered %v", err)
	}
	if len(hub.PRs("acme/search-api")) != 0 {
		t.Fatal("a vetoed pr_create raised the PR")
	}

	out, err := prCreate(t, s, agent, map[string]any{"project": "search-api"})
	if err != nil {
		t.Fatal(err)
	}
	prs := hub.PRs("acme/search-api")
	if len(prs) != 1 || prs[0].Title != "feat(api): add x" || strings.TrimSpace(prs[0].Body) != "## What\nAdds x." || prs[0].Head != se.Branch {
		t.Fatalf("the PR raised: %+v", prs)
	}
	if !strings.Contains(out, prs[0].URL) {
		t.Errorf("pr_create answered %q, want the PR's URL %s", out, prs[0].URL)
	}
	if sh, _ := x.ShipOf(se.ID, "search-api"); sh.PR == nil || sh.PR.Number != prs[0].Number {
		t.Errorf("the Ship page's PR as pr_create answers: %+v", sh.PR)
	}
	shipSettle(s, t, "the push read", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.Pushed })
}
