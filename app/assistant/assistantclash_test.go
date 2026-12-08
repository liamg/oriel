package assistant_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/agent/agenttest"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
)

// Two sessions on one repo whose plans name the same file: when one's plan changes, a remark turn is asked to read
// both and raise it only if they contradict, offering to open each; the same docs aren't checked again.
func TestPlansThatMayClash(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	start := func(name string) core.SessionState {
		s.Run("session.start", registry.Args{"kind": "work", "name": name, "provider": "fake", "repos": []string{lw.Repo}, "background": true})
		lw.Fake.WaitStarted(t)
		se, _ := s.Store().State().Session(apptest.Named(s.Store().State(), name))
		return se.Snapshot()
	}
	rounding, invoices := start("rounding"), start("invoices")
	for o, v := range map[string]bool{"assistant.remarks": true, "assistant.retro": false} {
		if err := s.Registry().Options().Set(o, registry.LayerUser, registry.At{}, v); err != nil {
			t.Fatal(err)
		}
	}
	write := func(se core.SessionState, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(se.Dir, "PLAN.md"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(invoices, "# Invoices\n\nKeep rounding in `pricing/round.go`, half up.\n")
	write(rounding, "# Rounding\n\nMove rounding out of `pricing/round.go` into internal/ledger.\n")
	edited := func() {
		s.Apply(core.TranscriptAppended{Session: rounding.ID, Items: []core.Item{{ID: "e1", Kind: core.ItemTool, Tool: "Write",
			Diff: &core.FileDiff{Path: filepath.Join(rounding.Dir, "PLAN.md"), Added: 3}, Done: true}}})
		s.Frame()
	}
	edited()
	var ua *agenttest.FakeSession
	s.Until("the remark", func() bool {
		s.Frame()
		select {
		case ua = <-lw.Fake.Started:
			return true
		default:
			return false
		}
	})
	in := ua.WaitSent(t)
	text := ua.Spec.Prompt + in.Text
	if !strings.Contains(text, "clash: rounding ↔ invoices: both plans name pricing/round.go") || !strings.Contains(text, `"Open invoices"`) {
		t.Fatalf("the clash's remark: %q", text)
	}
	ua.Emit(agent.TurnStart{})
	if _, err := settleCall(t, s, asstCall(ua, "reply", map[string]any{"skip": true})); err != nil {
		t.Fatal(err)
	}
	ua.Emit(agent.TurnEnd{})
	edited()
	s.Quiet()
	select {
	case again := <-ua.Sent:
		t.Errorf("the same docs checked again: %q", again.Text)
	default:
	}
}
