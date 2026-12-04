package agentui_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
)

// glowScene is notes.txt open in the editor, with motion on, and lines 2 and 3 written by the agent ago before.
func glowScene(t *testing.T, ago time.Duration) *apptest.Scene {
	dir := t.TempDir()
	path := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(path, []byte("one\ntwo\nthree\nfour\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := apptest.New(t, apptest.Options{WorkDir: dir})
	o := s.UI().Options()
	o.ReducedMotion = false
	s.UI().SetOptions(o)
	s.SetNow(apptest.At(14, 30, 0))
	se := core.SessionState{ID: "notes", Name: "notes", Kind: core.KindWork, Status: core.StatusQuiet,
		Projects: []core.Project{{Name: "notes", Dir: dir, Branch: "main", Primary: true}},
		Transcript: []core.Item{{ID: "e", Kind: core.ItemTool, Tool: "Edit", Time: s.Now().Add(-ago), Diff: &core.FileDiff{Path: path, Added: 2,
			Lines: []core.DiffLine{{Op: "+", New: 2, Text: "two"}, {Op: "+", New: 3, Text: "three"}}}}}}
	s.Apply(core.SessionSynced{Session: se}, core.SessionFocused{ID: se.ID})
	s.Run("editor.open", registry.Args{"path": "notes.txt"})
	s.Quiet()
	return s
}

// fills is the colours of the rects the frame fills, in order.
func fills(s *apptest.Scene) string {
	var b strings.Builder
	for _, op := range s.List().Ops {
		if op.Kind == render.OpRect {
			fmt.Fprint(&b, op.Style.Fill, ";")
		}
	}
	return b.String()
}

func steps(s *apptest.Scene, d time.Duration) {
	for el := time.Duration(0); el < d; el += time.Second / 120 {
		s.SetNow(s.Now().Add(time.Second / 120))
		s.Frame()
	}
}

// Lines the agent has just changed glow as they first show and fade to their edited colour; an edit made a while
// before doesn't glow when its file opens.
func TestAgentEditAfterglow(t *testing.T) {
	s := glowScene(t, 0)
	steps(s, 100*time.Millisecond)
	glowing := fills(s)
	steps(s, 3*time.Second)
	settled := fills(s)
	if glowing == settled {
		t.Error("just after the agent's edit, its lines are drawn as they settle: no glow")
	}
	steps(s, time.Second)
	if fills(s) != settled {
		t.Error("the frame moved on after the glow had settled")
	}

	old := glowScene(t, time.Minute)
	steps(old, 100*time.Millisecond)
	early := fills(old)
	steps(old, 3*time.Second)
	if fills(old) != early {
		t.Error("an edit a minute old glowed as its file opened")
	}
}

// While an agent's reply streams, each paragraph that arrives fades and rises in, those already there stay; once it's
// done, a reply is drawn at once.
func TestStreamedReplyEasesIn(t *testing.T) {
	s := apptest.New(t, apptest.Options{})
	o := s.UI().Options()
	o.ReducedMotion = false
	s.UI().SetOptions(o)
	reply := func(text string, partial bool) {
		se := core.SessionState{ID: "w", Name: "w", Kind: core.KindWork, Status: core.StatusQuiet,
			Agent:      core.AgentState{Provider: "claude", Running: true},
			Transcript: []core.Item{{ID: "a", Kind: core.ItemAssistant, Text: text, Partial: partial}}}
		s.Apply(core.SessionSynced{Session: se}, core.SessionFocused{ID: se.ID})
	}
	drawn := func(text string) bool {
		_, ok := s.TextStart(text)
		return ok
	}
	reply("Reading the limiter.", true)
	s.Run("view.open", registry.Args{"id": kit.AgentConsoleView, "place": "tab", "title": "Agent"})
	s.Quiet()
	steps(s, 400*time.Millisecond)
	if !drawn("Reading the limiter.") {
		t.Fatalf("the first paragraph isn't drawn:\n%s", s.Text())
	}

	reply("Reading the limiter.\n\nIt keeps a token bucket.", true)
	s.Frame()
	if drawn("It keeps a token bucket.") || !drawn("Reading the limiter.") {
		t.Errorf("as the second paragraph arrives: second drawn %v, first %v; want only the first", drawn("It keeps a token bucket."), drawn("Reading the limiter."))
	}
	steps(s, 400*time.Millisecond)
	if !drawn("It keeps a token bucket.") {
		t.Errorf("the second paragraph didn't come in:\n%s", s.Text())
	}

	reply("Reading the limiter.\n\nIt keeps a token bucket.\n\nDone.", false)
	s.Frame()
	if !drawn("Done.") {
		t.Errorf("a finished reply's last paragraph isn't drawn at once:\n%s", s.Text())
	}
}
