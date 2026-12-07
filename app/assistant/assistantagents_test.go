package assistant_test

import (
	"strings"
	"testing"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
)

// Ori and a session's agent: Ori asks it a side question, which a fork answers with its work going on; steers it
// with a comment, only after a card showing the exact text, posted as Ori's; and the agent tells Ori it's blocked,
// a notable moment that ties the session to the PR it named.
func TestOriAndTheSessionAgents(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	s.Run("session.start", registry.Args{"kind": "work", "name": "rounding", "provider": "fake", "repos": []string{lw.Repo}})
	work := lw.Fake.WaitStarted(t)
	id := apptest.Named(s.Store().State(), "rounding")

	s.Run("assistant.say", registry.Args{"text": "ask rounding why it picked banker's rounding"})
	ua := lw.Fake.WaitStarted(t)
	ua.Emit(agent.TurnStart{})
	out, err := settleCall(t, s, asstCall(ua, "ask_session", map[string]any{"session": "rounding", "question": "why banker's rounding?"}))
	if err != nil || !strings.Contains(out, "fork says: ") || !strings.Contains(out, "why banker's rounding?") {
		t.Fatalf("ask_session: %v %q", err, out)
	}

	done := asstCall(ua, "comment_session", map[string]any{"session": "rounding", "text": "Use round-half-even for invoices too."})
	s.Until("its card", func() bool {
		s.Frame()
		return s.Has("The assistant wants to post this to the session's agent, from you:")
	})
	s.WantFrame("Use round-half-even for invoices too.")
	if se, _ := s.Store().State().Session(id); len(se.Snapshot().Threads) > 1 {
		t.Fatal("it commented before the yes")
	}
	s.ClickTop("Yes")
	if _, err := settleCall(t, s, done); err != nil {
		t.Fatalf("comment_session: %v", err)
	}
	var c core.Comment
	for _, th := range func() []core.Thread { se, _ := s.Store().State().Session(id); return se.Snapshot().Threads }() {
		for _, cm := range th.Comments {
			if cm.Body == "Use round-half-even for invoices too." {
				c = cm
			}
		}
	}
	if c.Author != core.AuthorYou || c.Name != "Ori" {
		t.Errorf("the comment: %+v", c)
	}
	if _, err := settleCall(t, s, asstCall(ua, "reply", map[string]any{"text": "Asked, and told it."})); err != nil {
		t.Fatal(err)
	}
	ua.Emit(agent.TurnEnd{})

	if out, err := settleCall(t, s, asstCall(work, "ori_tell", map[string]any{"text": "Blocked on infra: the rate limiter needs acme/infra#88 merged first.",
		"about": "acme/infra#88"})); err != nil || !strings.Contains(out, "Ori has it") {
		t.Fatalf("ori_tell: %v %q", err, out)
	}
	s.Until("the tell", func() bool {
		out, err := settleCall(t, s, asstCall(ua, "activity", map[string]any{}))
		return err == nil && strings.Contains(out, `"kind": "agent told"`) && strings.Contains(out, "acme/infra#88 merged first") && strings.Contains(out, `"notable": true`)
	})
	out, err = settleCall(t, s, asstCall(ua, "links", map[string]any{"id": "acme/infra#88"}))
	if err != nil || !strings.Contains(out, string(id)) || !strings.Contains(out, `"by": "agent"`) {
		t.Fatalf("links of what it named: %v\n%s", err, out)
	}
}
