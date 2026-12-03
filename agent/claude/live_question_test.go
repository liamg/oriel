package claude

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/agent/hostexec"
	"github.com/liamg/oriel/core"
)

// TestLiveQuestionAsksOriel runs the real claude as a sandbox runs it, in bypassPermissions, and has it ask with its
// own AskUserQuestion: the question reaches Oriel, Oriel's answer is the tool's, and nothing waits in claude's own
// terminal. ORIEL_LIVE=1 runs it; ORIEL_LIVE_POLICY runs it on the host's gate of that policy instead.
func TestLiveQuestionAsksOriel(t *testing.T) {
	if os.Getenv("ORIEL_LIVE") != "1" {
		t.Skip("ORIEL_LIVE=1 runs the real claude")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cwd := t.TempDir()
	if err := trust(nil, cwd); err != nil {
		t.Fatal(err)
	}
	spec := agent.StartSpec{Cwd: cwd, StateDir: t.TempDir(), Model: "haiku", Policy: agent.PolicyBypass,
		Sandbox: &agent.Sandbox{Name: "live"}, Exec: hostexec.Exec{}}
	if p := agent.Policy(os.Getenv("ORIEL_LIVE_POLICY")); p != "" {
		spec.Policy, spec.Sandbox = p, nil
	}
	s, err := (&Provider{OrielBin: exe}).Start(ctx, spec)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	defer func() { t.Logf("the screen ended: %s", s.(*session).lastScreen()) }()
	for ev := range s.Events() {
		if _, ok := ev.(agent.Ready); ok {
			break
		}
	}
	if err := s.Send(ctx, agent.Input{Text: "Use your AskUserQuestion tool to ask me one question: which colour, with the options " +
		"red and blue. Then reply with one line naming the colour I chose. Do nothing else."}); err != nil {
		t.Fatal(err)
	}
	asked := 0
	for ev := range s.Events() {
		switch ev := ev.(type) {
		case agent.Question:
			asked++
			t.Logf("Oriel was asked: %+v", ev.Questions)
			answers := map[string]string{}
			for _, q := range ev.Questions {
				answers[q.Question] = "blue"
			}
			if err := s.Answer(ctx, ev.ID, agent.Decision{Allow: true, Answers: answers}); err != nil {
				t.Fatal(err)
			}
		case agent.Permission:
			t.Logf("Oriel was asked a permission: %s %s", ev.Tool, ev.Input)
		case agent.Dialog:
			if ev.Shown {
				t.Errorf("a dialog opened in the terminal: %+v", ev)
			}
		case agent.ToolCall:
			t.Logf("call: %s %.200s", ev.Tool, ev.Input)
		case agent.ToolResult:
			t.Logf("result: error %v: %.200s", ev.IsError, ev.Output)
		case agent.Message:
			if !ev.Partial && ev.Role == core.ItemAssistant {
				t.Logf("said: %s", ev.Text)
				if asked > 0 && !strings.Contains(strings.ToLower(ev.Text), "blue") {
					t.Errorf("the reply doesn't carry Oriel's answer: %q", ev.Text)
				}
			}
		case agent.TurnEnd:
			if asked != 1 {
				t.Errorf("Oriel was asked %d times, want 1", asked)
			}
			return
		}
	}
	t.Fatal("the session's events ended")
}
