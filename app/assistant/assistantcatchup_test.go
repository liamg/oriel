package assistant_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
)

// Back on a session after half an hour with three turns since, its strip offers a catch-up; a click asks Ori for a
// recap in a topic of its own. The chip goes after a minute.
func TestCatchUpOnASession(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	start := func(name string) core.SessionID {
		s.Run("session.start", registry.Args{"kind": "work", "name": name, "provider": "fake", "repos": []string{lw.Repo}})
		lw.Fake.WaitStarted(t)
		return apptest.Named(s.Store().State(), name)
	}
	rounding := start("rounding")
	invoices := start("invoices")
	s.Until("Ori to see invoices in front", func() bool { s.Frame(); return assistantOf(s).SeesFocus(invoices) })
	s.Advance(31 * time.Minute)
	var items []core.Item
	for i := range 3 {
		items = append(items, core.Item{ID: fmt.Sprint("r", i), Kind: core.ItemAssistant, Text: fmt.Sprint("step ", i), Time: s.Now()})
	}
	s.Apply(core.TranscriptAppended{Session: rounding, Items: items})
	s.Run("session.focus", registry.Args{"id": string(rounding)})
	chip := "Catch up · 3 turns since 14:05"
	s.Until("the chip", func() bool { s.Frame(); return s.Has(chip) })
	s.ClickText(chip)
	ua := lw.Fake.WaitStarted(t)
	in := ua.WaitSent(t)
	if text := ua.Spec.Prompt + in.Text; !strings.Contains(text, ", catch-up] Catch up: the user is back on rounding") {
		t.Fatalf("the recap's turn: %q", text)
	}
	if !strings.Contains(assistantOf(s).Topics(), "rounding · catch up") {
		t.Errorf("its topic: %s", assistantOf(s).Topics())
	}
	s.Until("the chip to go on its click", func() bool { s.Frame(); return !s.Has(chip) })
}

func TestCatchUpChipGoes(t *testing.T) {
	s, lw, _ := assistantScene(t, nil, nil, nil)
	s.Run("session.start", registry.Args{"kind": "work", "name": "rounding", "provider": "fake", "repos": []string{lw.Repo}})
	lw.Fake.WaitStarted(t)
	rounding := apptest.Named(s.Store().State(), "rounding")
	s.Run("session.start", registry.Args{"kind": "work", "name": "invoices", "provider": "fake", "repos": []string{lw.Repo}})
	lw.Fake.WaitStarted(t)
	invoices := apptest.Named(s.Store().State(), "invoices")
	s.Until("Ori to see invoices in front", func() bool { s.Frame(); return assistantOf(s).SeesFocus(invoices) })
	s.Advance(45 * time.Minute)
	var items []core.Item
	for i := range 4 {
		items = append(items, core.Item{ID: fmt.Sprint("r", i), Kind: core.ItemUser, Text: fmt.Sprint("ask ", i), Time: s.Now()})
	}
	s.Apply(core.TranscriptAppended{Session: rounding, Items: items})
	s.Run("session.focus", registry.Args{"id": string(rounding)})
	s.Until("the chip", func() bool { s.Frame(); return s.Has("Catch up · 4 turns") })
	s.Advance(time.Minute)
	s.Until("the chip to go", func() bool { s.Frame(); return !s.Has("Catch up ·") })
}
