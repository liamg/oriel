package claude

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/agent/agenttest"
)

// The screen reader finds the recorded dialog's footer ("Enter to confirm · Esc to cancel") however the output is
// split, with its question as the title; the footer's words in the agent's prose are no dialog.
func TestScreenDialog(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "external-imports.pty"))
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{len(b), 7, 1} {
		var sc screen
		var got []string
		for i := 0; i < len(b); i += size {
			if out, ok := sc.read(b[i:min(i+size, len(b))]); ok && out.dialog {
				got = append(got, out.title)
			}
		}
		if len(got) != 1 || got[0] != "Allow external CLAUDE.md file imports?" {
			t.Errorf("in chunks of %d: %q", size, got)
		}
	}
	var sc screen
	if out, ok := sc.read([]byte("⏺ Its dialogs end Enter to confirm · Esc to cancel\r\n⏺ Pick one?\r\n 1. Red\r\n 2. Blue\r\n")); ok {
		t.Errorf("prose read as %+v", out)
	}
}

// The screen reader finds Claude Code's numbered choices, however the output is split, with their question as the
// title: AskUserQuestion's, the plan's approval and a tool's permission, as recorded.
func TestScreenChoices(t *testing.T) {
	for file, want := range map[string]string{
		"ask-user-question.pty": "Which colour do you want?",
		"plan-approval.pty":     "Claude has written up a plan and is ready to execute. Would you like to proceed?",
		"bash-permission.pty":   "Do you want to proceed?",
	} {
		b, err := os.ReadFile(filepath.Join("testdata", file))
		if err != nil {
			t.Fatal(err)
		}
		for _, size := range []int{len(b), 7, 1} {
			var sc screen
			var got []string
			for i := 0; i < len(b); i += size {
				if out, ok := sc.read(b[i:min(i+size, len(b))]); ok && out.dialog {
					got = append(got, out.title)
				}
			}
			if len(got) == 0 || got[0] != want {
				t.Errorf("%s in chunks of %d: %q", file, size, got)
			}
		}
	}
}

// A dialog on claude's terminal as it starts raises Dialog, once while it stays, and Enter typed there answers it.
func TestDialogFromTheScreen(t *testing.T) {
	t.Setenv("ORIEL_FAKE_IMPORTS", "1")
	s := agenttest.Start(t, fakeHarness(t))
	ev := s.Wait("Dialog", func(ev agent.Event) bool { _, ok := ev.(agent.Dialog); return ok }).(agent.Dialog)
	if ev != (agent.Dialog{Title: "Allow external CLAUDE.md file imports?", Shown: true}) {
		t.Errorf("Dialog = %+v", ev)
	}
	if _, err := s.S.Terminal().Write([]byte("\r")); err != nil {
		t.Fatal(err)
	}
	s.Wait("Dialog gone", func(ev agent.Event) bool { d, ok := ev.(agent.Dialog); return ok && !d.Shown })
	n := 0
	for _, ev := range s.Events {
		if d, ok := ev.(agent.Dialog); ok && d.Shown {
			n++
		}
	}
	if n != 1 {
		t.Errorf("Dialog raised %d times for one screen", n)
	}
}

// A question or permission whose hook gives up before Oriel answers (Claude Code's hooks time out) is withdrawn, and
// the dialog Claude Code falls back on in its terminal raises Dialog with its question. One drawn while its hook still
// waits on Oriel is the ask's, and raises nothing until then. Enter typed there answers it.
func TestAnAskGivenUpOnFallsToTheTerminal(t *testing.T) {
	for _, tc := range []struct{ say, title, reply string }{
		{"ask me slowly", "Which colour do you want?", "answered in the terminal"},
		{"plan slowly", "Claude has written up a plan and is ready to execute. Would you like to proceed?", "approved in the terminal"},
	} {
		t.Run(tc.say, func(t *testing.T) {
			s := agenttest.Start(t, fakeHarness(t))
			s.Send(tc.say)
			var id string
			s.Wait("the ask", func(ev agent.Event) bool {
				switch ev := ev.(type) {
				case agent.Question:
					id = ev.ID
				case agent.Permission:
					id = ev.ID
				}
				return id != ""
			})
			if shown(s.Events) {
				t.Error("the terminal's dialog is raised while the ask carries it")
			}
			if _, err := s.S.Terminal().Write([]byte("/giveup\n")); err != nil {
				t.Fatal(err)
			}
			s.Wait("the ask withdrawn", func(ev agent.Event) bool { return ev == agent.AskWithdrawn{ID: id} })
			d := s.Wait("the terminal's dialog", func(ev agent.Event) bool { d, ok := ev.(agent.Dialog); return ok && d.Shown }).(agent.Dialog)
			if d.Title != tc.title {
				t.Errorf("the dialog asks %q, want %q", d.Title, tc.title)
			}
			if _, err := s.S.Terminal().Write([]byte("\r")); err != nil {
				t.Fatal(err)
			}
			s.Wait("the dialog answered", func(ev agent.Event) bool { d, ok := ev.(agent.Dialog); return ok && !d.Shown })
			if got := s.Reply(); got != tc.reply {
				t.Errorf("reply = %q, want %q", got, tc.reply)
			}
		})
	}
}

// shown says the last Dialog of evs shows one.
func shown(evs []agent.Event) bool {
	on := false
	for _, ev := range evs {
		if d, ok := ev.(agent.Dialog); ok {
			on = d.Shown
		}
	}
	return on
}

// Enter and Esc answer a dialog; arrow keys (CSI and SS3 forms) and text don't.
func TestAnswersDialog(t *testing.T) {
	for in, want := range map[string]bool{"\r": true, "\x1b": true, "x\x1b": true, "\x1b[B": false, "\x1bOA": false, "jk": false} {
		if got := answersDialog([]byte(in)); got != want {
			t.Errorf("answersDialog(%q) = %v, want %v", in, got, want)
		}
	}
}
