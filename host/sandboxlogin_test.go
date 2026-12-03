package host

import (
	"slices"
	"testing"
	"time"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/agent/agenttest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/host/hostapi"
)

// A sandboxed agent's sign-in is a copy of the host's, which the host may have renewed since: one it says is gone is
// handed the host's again and started again, with no card. Gone again, the card asks, and signs in on the host:
// never in the sandbox's own terminal, where a sign-in would be the sandbox's alone.
func TestASandboxedAgentsLostSignInIsTriedAgainFromTheHost(t *testing.T) {
	s := newSandboxRig(t)
	id := s.start(core.SessionSpec{Kind: core.KindWork, Prompt: "Work", Provider: "fake", Repos: []core.RepoID{core.RepoID(s.repo.Dir)},
		Sandbox: core.SandboxPolicy{Container: true, Network: "ask"}})
	a := s.agent()
	a.WaitSent(t)
	a.RevokeLogin("OAuth token revoked · Please run /login")
	again := s.agent() // started again
	if se := s.session(id); func() bool { _, ok := loginCard(se); return ok }() {
		t.Fatalf("the first lost sign-in raised a card: %+v", se.Asks)
	}
	again.RevokeLogin("OAuth token revoked · Please run /login")
	se := s.eventually(id, "the login's card", flagged)
	card, _ := loginCard(se)
	if card.Login == nil || card.Login.Terminal != "" {
		t.Errorf("the card signs in through the sandbox's terminal: %+v", card.Login)
	}
}

// A provider whose sandboxes can't sign in because the host isn't signed in raises the sign-in card, like a lost
// login: not a launch error. It signs in on the host with the provider's command.
func TestASandboxThatNeedsTheHostsSignInAsksForIt(t *testing.T) {
	p := &boxed{Fake: agenttest.NewFake(), at: make(chan agent.SandboxPlace, 4),
		needs: agent.SandboxNeeds{Problems: []agent.SandboxProblem{{Code: "boxed-login-missing", Blocking: true,
			Message: "Boxed isn't signed in on this machine", Fix: "Run `boxed login`", SignIn: []string{"boxed", "login"}}}}}
	p.Name, p.Launch = "boxed", true
	s := newSandboxRig(t, p)
	id := s.start(core.SessionSpec{Kind: core.KindWork, Prompt: "Work", Provider: "boxed", Repos: []core.RepoID{core.RepoID(s.repo.Dir)},
		Sandbox: core.SandboxPolicy{Container: true, Network: "ask"}})
	se := s.eventually(id, "the login's card", flagged)
	card, _ := loginCard(se)
	if card.Login == nil || card.Login.Provider != "boxed" || !slices.Equal(card.Login.HostCommand, []string{"boxed", "login"}) {
		t.Errorf("the card = %+v", card.Login)
	}
}

// A sandboxed agent's copy of the sign-in that stays refused while the host's works (renewed since) raises the card,
// and the check brings it back with no restart of Oriel: the host's sign-in, which its service accepts, is handed over
// and the agent started again on it, the card and the machine's flag gone. Check again does it now, and the check made
// by itself each minute with no click.
func TestASandboxedAgentsStaleSignInComesBackOnACheck(t *testing.T) {
	s := newSandboxRig(t)
	id := s.start(core.SessionSpec{Kind: core.KindWork, Prompt: "Work", Provider: "fake", Repos: []core.RepoID{core.RepoID(s.repo.Dir)},
		Sandbox: core.SandboxPolicy{Container: true, Network: "ask"}})
	a := s.agent()
	a.WaitSent(t)
	a.LoseCopyOfLogin("OAuth token has expired · Please run /login")
	again := s.agent() // started again once, with no card
	again.LoseCopyOfLogin("OAuth token has expired · Please run /login")
	card, _ := loginCard(s.eventually(id, "the login's card", flagged))
	if err := s.w.run.Answer(hostapi.AnswerReq{Session: id, Ask: card.ID, Decision: "recheck"}); err != nil {
		t.Fatal(err)
	}
	third := s.agent()
	s.eventually(id, "the card to go", func(se core.SessionState) bool { _, ok := loginCard(se); return !ok && se.Agent.Running })
	s.signedIn()
	if !again.Closed() {
		t.Error("the agent runs on with the copy that was refused")
	}

	third.LoseCopyOfLogin("OAuth token has expired · Please run /login")
	s.eventually(id, "the login's card", flagged)
	s.clock.Advance(time.Minute)
	s.agent()
	s.eventually(id, "the card to go by itself", func(se core.SessionState) bool { _, ok := loginCard(se); return !ok && se.Agent.Running })
	s.signedIn()
}
