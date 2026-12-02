package ship_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/agent/agenttest"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/apptest/rig"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/render/headless"
)

// waitReviewer is the reviewer codex starts.
func waitReviewer(t *testing.T, codex *agenttest.Fake) *agenttest.FakeSession {
	t.Helper()
	s := codex.WaitStarted(t)
	if s.Spec.Pack.Name != "ai-review" {
		t.Fatalf("codex started on the %q pack", s.Spec.Pack.Name)
	}
	return s
}

// above says whether the first run starting a is drawn above the first starting b.
func above(f headless.Frame, a, b string) bool {
	y := func(s string) (float32, bool) {
		for _, op := range f.Ops {
			if op.Kind == render.OpGlyphs && strings.HasPrefix(op.Run.Text, s) {
				return op.At.Y, true
			}
		}
		return 0, false
	}
	ya, oka := y(a)
	yb, okb := y(b)
	return oka && okb && ya < yb
}

// AI review on the provider the user picked, with findings sorted by severity, in the diff's right column. The header
// names the reviewer and the commit, chips count each severity, the cards sit worst first with their kicker, title,
// place and body, and a finding about a repo the session hasn't got offers Add project. The foot names the reviewer.
func TestAIReviewColumn(t *testing.T) {
	r, _, codex, _ := apptest.ReviewWindow(t)
	base := strings.TrimSpace(rig.Git(t, r.ProjectDir(r.Session), "rev-parse", "--short", "HEAD"))
	r.ClickText("Get a second opinion")
	rv := waitReviewer(t, codex)
	if !strings.Contains(rv.Spec.Prompt, "+\tt := scaled.Truncate(0)") {
		t.Errorf("the reviewer wasn't given the change:\n%s", rv.Spec.Prompt)
	}
	r.WaitText("Codex is reviewing the change…")
	for _, f := range []map[string]any{
		{"severity": "low", "category": "style", "title": "Magic number 2 for default precision", "file": "round.go", "line": 80},
		{"severity": "medium", "category": "tests", "title": "No test for BHD (3 dp) ties", "file": "round_test.go", "line": 31,
			"body": "The table covers JPY and USD only."},
		{"severity": "high", "category": "correctness", "title": "Historic invoices re-rounded on regenerate", "file": "billing/invoice.go", "line": 118,
			"body": "`Regenerate()` calls `RoundMinor` on stored lines, so PDFs of old invoices would change."},
		{"severity": "medium", "category": "api", "title": "Exported signature change", "file": "round.go", "line": 78,
			"body": "billing-ui calls `RoundMinor`; that repo isn't in this workspace.", "repo": "billing-ui"},
	} {
		rv.Call(t, "finding", f)
	}
	rv.Emit(agent.TurnEnd{})
	f := r.Latest("the findings", func(f headless.Frame) bool {
		return apptest.HasAll(f.Text(), "CODEX · GPT-5", "since "+base, "1 HIGH", "2 MED", "1 LOW", "HIGH", "CORRECTNESS",
			"Historic invoices re-rounded", "regenerate", "billing/invoice.go:118", "Regenerate()", "No test for BHD (3 dp) ties", "round_test.go:31",
			"Exported signature change", "Add project", "→ Thread", "Fix", "Dismiss", "Ask again")
	})
	if !above(f, "Historic invoices re-rounded", "No test for BHD (3 dp) ties") ||
		!above(f, "Exported signature change", "Magic number 2 for default precision") {
		t.Errorf("the cards aren't worst first:\n%s", f.Text())
	}
	if ok, label := sessionState(t, r).AIReviewGate(); ok || label != "1 high or critical open" {
		t.Errorf("the gate: %v %q", ok, label)
	}
}

// The severity chips filter the cards, Dismiss sets one aside behind "n dismissed", and Restore brings it back.
func TestAIReviewFilterAndDismiss(t *testing.T) {
	r, _, codex, _ := apptest.ReviewWindow(t)
	r.ClickText("Get a second opinion")
	rv := waitReviewer(t, codex)
	rv.Call(t, "finding", map[string]any{"severity": "high", "title": "Historic invoices re-rounded", "file": "round.go", "line": 8})
	rv.Call(t, "finding", map[string]any{"severity": "low", "title": "Magic number 2", "file": "round.go", "line": 9})
	rv.Emit(agent.TurnEnd{})
	r.WaitFrame("both findings", func(s string) bool { return apptest.HasAll(s, "Historic invoices re-rounded", "Magic number 2") })
	r.ClickText("1 HIGH")
	r.WaitGone("Magic number 2")
	r.WaitText("Historic invoices re-rounded")
	r.ClickText("1 HIGH")
	r.WaitText("Magic number 2")
	r.ClickAccessIn("high: Historic invoices re-rounded", "Dismiss")
	r.WaitFrame("one dismissed", func(s string) bool {
		return strings.Contains(s, "1 dismissed") && strings.Count(s, "Historic invoices re-rounded")+strings.Count(s, "Magic number 2") == 1
	})
	se := sessionState(t, r)
	gone := se.SortedFindings()[0]
	if !gone.Dismissed || gone.Severity != "high" {
		t.Fatalf("dismissed: %+v", se.Findings)
	}
	if ok, _ := se.AIReviewGate(); !ok {
		t.Error("a dismissed high finding still holds up the gate")
	}
	r.ClickText("1 dismissed")
	r.WaitFrame("the dismissed one shown", func(s string) bool { return apptest.HasAll(s, "Historic invoices re-rounded", "Restore") })
	r.ClickText("Restore")
	r.UntilState("the finding back", func(st core.State) bool {
		se, _ := st.Session(apptest.Named(st, "w"))
		return !se.Snapshot().SortedFindings()[0].Dismissed
	})
	r.WaitGone("dismissed")
}

// → Thread hands a finding to the author agent as a thread on its line, rated as the finding, and Fix asks it
// to fix one; the card then links to its thread. A finding's place selects its line in the diff.
func TestAIReviewFindingToThreadAndFix(t *testing.T) {
	r, a, codex, _ := apptest.ReviewWindow(t)
	r.ClickText("Get a second opinion")
	rv := waitReviewer(t, codex)
	rv.Call(t, "finding", map[string]any{"severity": "high", "category": "correctness", "title": "Negative ties round the wrong way",
		"file": "round.go", "line": 8, "body": "Truncate goes toward zero."})
	rv.Call(t, "finding", map[string]any{"severity": "medium", "category": "tests", "title": "No test for ties", "file": "round_test.go", "line": 3})
	rv.Emit(agent.TurnEnd{})
	r.WaitText("round.go:8")
	r.ClickText("round.go:8")
	r.WaitAccess("the finding's line selected", func(r *apptest.Window) bool {
		n := r.Access("\tt := scaled.Truncate(0)")
		return n != nil && n.Selected
	})
	r.ClickText("→ Thread")
	in := a.WaitSent(t)
	for _, want := range []string{"round.go:8", "A second opinion from codex · gpt-5 found (high, correctness): **Negative ties round the wrong way**",
		"Truncate goes toward zero.", "Is it right?"} {
		if !strings.Contains(in.Text, want) {
			t.Errorf("the agent got no %q:\n%s", want, in.Text)
		}
	}
	st := r.UntilState("the finding's thread", func(st core.State) bool {
		se, _ := st.Session(apptest.Named(st, "w"))
		return se.Snapshot().SortedFindings()[0].Thread != ""
	})
	sw, _ := st.Session(apptest.Named(st, "w"))
	se := sw.Snapshot()
	f := se.SortedFindings()[0]
	th, ok := se.Thread(f.Thread)
	if !ok || th.Origin != core.OriginAIReview || th.Comments[0].Severity != "high" || th.Anchor == nil || th.Anchor.Line != 8 {
		t.Fatalf("the finding's thread: %+v (%+v)", th, f)
	}
	r.WaitText("Thread · open")
	a.Emit(agent.TurnStart{})
	rig.Answered(t, r.Store, a)
	a.Emit(agent.TurnEnd{})
	r.ClickText("Fix")
	in = a.WaitSent(t)
	if !strings.Contains(in.Text, "No test for ties") || !strings.Contains(in.Text, "Fix it, then reply here with what you changed.") {
		t.Errorf("the fix request:\n%s", in.Text)
	}
}

// Add project adds the repo a finding is about to the session (session.repo.add), and the finding can then go
// to the agent.
func TestAIReviewAddProject(t *testing.T) {
	r, _, codex, lw := apptest.ReviewWindow(t)
	other := filepath.Join(t.TempDir(), "billing-ui")
	for _, args := range [][]string{{"init", "-q", "-b", "main", other}, {"-C", other, "-c", "user.name=x", "-c", "user.email=x@x", "commit", "-q", "--allow-empty", "-m", "first"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if _, err := lw.W.AddRepoPath(context.Background(), other); err != nil {
		t.Fatal(err)
	}
	r.ClickText("Get a second opinion")
	rv := waitReviewer(t, codex)
	rv.Call(t, "finding", map[string]any{"severity": "medium", "category": "api", "title": "Exported signature change", "file": "round.go",
		"line": 12, "repo": "billing-ui"})
	rv.Emit(agent.TurnEnd{})
	r.ClickText("Add project")
	r.UntilState("billing-ui in the session", func(st core.State) bool {
		se, _ := st.Session(apptest.Named(st, "w"))
		return hasRepo(se.Snapshot(), "billing-ui")
	})
	r.WaitFrame("the finding can go to the agent", func(s string) bool { return strings.Contains(s, "→ Thread") && !strings.Contains(s, "Add project") })
}

// Prompt… opens the reviewer's instructions as a file of the user's, made from the built-in pack, and the next
// review runs on what was saved; Ask again reads only what changed since the last review.
func TestAIReviewPromptAndReReview(t *testing.T) {
	r, _, codex, _ := apptest.ReviewWindow(t)
	r.ClickText("Get a second opinion")
	rv := waitReviewer(t, codex)
	rv.Emit(agent.TurnEnd{})
	r.WaitFrame("the review done", func(s string) bool { return apptest.HasAll(s, "No findings.", "Ask again") })
	r.ClickText("Prompt…")
	r.WaitText("# AI review")
	var path string
	if err := r.Do(func() error { path = r.Host.Here().Buffer; return nil }); err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != "ai-review.md" || filepath.Base(filepath.Dir(path)) != "agents" {
		t.Fatalf("the editor is on %q", path)
	}
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), "mcp__oriel__finding") {
		t.Fatalf("the prompt file: %v %q", err, b)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(b), "# AI review", "# AI review\n\nBe brief.", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.ProjectDir(r.Session), "round.go"), []byte(rig.RoundWork), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.Do(func() error { return r.Host.Run(context.Background(), "review.ai.run", nil) }); err != nil {
		t.Fatal(err)
	}
	rv = waitReviewer(t, codex)
	if !strings.Contains(rv.Spec.Pack.Text, "Be brief.") {
		t.Errorf("the reviewer's pack isn't the user's:\n%s", rv.Spec.Pack.Text)
	}
	if !strings.Contains(rv.Spec.Prompt, "What changed since the last review") || !strings.Contains(rv.Spec.Prompt, "currency.Precision") ||
		strings.Contains(rv.Spec.Prompt, "+\tt := scaled.Truncate(0)") {
		t.Errorf("the re-review's prompt:\n%s", rv.Spec.Prompt)
	}
}

func sessionState(t *testing.T, r *apptest.Window) core.SessionState {
	t.Helper()
	se, ok := r.Store.Session(r.Session)
	if !ok {
		t.Fatal("no session w")
	}
	return se.Snapshot()
}

// aiReviewScene is a diff in a session with an AI review: four findings, two dismissed.
func aiReviewScene(t *testing.T) *apptest.Scene { return aiReviewSceneIn(t, true) }

// aiReviewSceneIn is aiReviewScene with the diff as wide as the main area, its second opinion's column open beside it;
// or, not wide, as the conversation's companion.
func aiReviewSceneIn(t *testing.T, wide bool) *apptest.Scene {
	t.Helper()
	r := rig.DiffRepo(t)
	s := apptest.New(t, apptest.Options{WorkDir: r.Dir})
	if wide {
		if err := s.Registry().Options().Set("layout.companion", registry.LayerUser, registry.At{}, "tabs"); err != nil {
			t.Fatal(err)
		}
	}
	f := func(id, sev, cat, title, file string, line int, body, repo string) core.Finding {
		return core.Finding{ID: id, Review: "r1", Severity: sev, Category: cat, Title: title, Project: "pricing", File: file, Line: line, Body: body, Repo: repo}
	}
	gone := f("f5", "low", "style", "Comment says half-up", "internal/pricing/round.go", 5, "", "")
	gone.Dismissed = true
	gone2 := f("f6", "low", "docs", "CHANGELOG entry is vague", "CHANGELOG.md", 3, "", "")
	gone2.Dismissed = true
	for _, ev := range []core.Event{
		core.SessionSynced{Session: core.SessionState{ID: "pricing-rounding", Kind: core.KindWork,
			Projects: []core.Project{{Name: "pricing", Dir: r.Dir, Primary: true}}, Agent: core.AgentState{Provider: "claude"}}},
		core.SessionFocused{ID: "pricing-rounding"},
		core.AIReviewChanged{Session: "pricing-rounding", Review: core.AIReview{ID: "r1", Provider: "codex", Model: "gpt-5",
			Projects: []core.ReviewedProject{{Project: "pricing", Since: "a3f9e1"}}}},
		core.FindingsRecorded{Session: "pricing-rounding", Findings: []core.Finding{
			f("f1", "high", "correctness", "Historic invoices re-rounded on regenerate", "billing/invoice.go", 118,
				"`Regenerate()` calls `RoundMinor` on stored lines, so PDFs of old invoices would change.", ""),
			f("f2", "medium", "tests", "No test for BHD (3 dp) ties", "round_test.go", 31, "The table covers JPY and USD only.", ""),
			f("f3", "medium", "api", "Exported signature change", "round.go", 78, "billing-ui calls `RoundMinor`; that repo isn't in this workspace.", "billing-ui"),
			f("f4", "low", "style", "Magic number 2 for default precision", "round.go", 80, "", ""),
			gone, gone2,
		}},
	} {
		if err := s.Store().Apply(ev); err != nil {
			t.Fatal(err)
		}
	}
	s.SettleGit()
	s.Run("diff.open", registry.Args{"root": r.Dir, "file": "internal/pricing/round.go"})
	if wide {
		s.Until("the diff and its review", func() bool { return s.Has("CODEX · GPT-5", "Add project") })
	}
	s.Quiet()
	return s
}

// The second opinion's column waits to be asked for: until then the diff's header has Get a second opinion, and once
// one's on its way the column is beside the change. › shrinks it to a strip along the edge that reads its name, and a
// click on the strip opens it again.
func TestTheSecondOpinionWaitsToBeAskedFor(t *testing.T) {
	r := rig.DiffRepo(t)
	s := apptest.New(t, apptest.Options{WorkDir: r.Dir})
	if err := s.Registry().Options().Set("layout.companion", registry.LayerUser, registry.At{}, "tabs"); err != nil {
		t.Fatal(err)
	}
	for _, ev := range []core.Event{
		core.SessionSynced{Session: core.SessionState{ID: "pricing-rounding", Kind: core.KindWork,
			Projects: []core.Project{{Name: "pricing", Dir: r.Dir, Primary: true}}, Agent: core.AgentState{Provider: "claude"}}},
		core.SessionFocused{ID: "pricing-rounding"},
	} {
		if err := s.Store().Apply(ev); err != nil {
			t.Fatal(err)
		}
	}
	s.SettleGit()
	s.Run("diff.open", registry.Args{"root": r.Dir, "file": "internal/pricing/round.go"})
	s.Until("the diff, a second opinion to ask for", func() bool { s.Frame(); return s.FindRole(render.RoleButton, "Get a second opinion") != nil })
	if s.Has("SECOND OPINION") || s.Has("No second opinion yet") {
		t.Error("the second opinion's column is up before one's asked for")
	}

	if err := s.Store().Apply(core.AIReviewChanged{Session: "pricing-rounding", Review: core.AIReview{ID: "r1", Provider: "codex", Model: "gpt-5", Running: true}}); err != nil {
		t.Fatal(err)
	}
	s.Until("the column, the review on its way", func() bool { s.Frame(); return s.Has("SECOND OPINION", "is reviewing the change") })
	if s.FindRole(render.RoleButton, "Get a second opinion") != nil && !s.FindRole(render.RoleButton, "Get a second opinion").Disabled {
		t.Error("the header still offers to ask")
	}
	s.ClickOn("Shrink the side column")
	s.Frame()
	if s.Has("SECOND OPINION") || s.Find("Show Second opinion") == nil {
		t.Fatal("› didn't shrink the column to its strip")
	}
	s.ClickOn("Show Second opinion")
	s.Frame()
	if !s.Has("SECOND OPINION") {
		t.Error("a click on the strip didn't open the column")
	}
}

// Beside the conversation, too narrow for its side column, the diff shrinks the second opinion to a strip that opens it.
func TestTheSecondOpinionShrinksInANarrowDiff(t *testing.T) {
	s := aiReviewSceneIn(t, false)
	s.Frames(3)
	if s.Has("CODEX · GPT-5") {
		t.Fatal("the second opinion's column takes the narrow diff's room")
	}
	s.ClickOn("Show Second opinion")
	s.Until("the column open", func() bool { s.Frame(); return s.Has("CODEX · GPT-5") })
	s.ClickOn("Shrink the side column")
	s.Frame()
	if s.Has("CODEX · GPT-5") {
		t.Error("› didn't shrink it again")
	}
}

// Every control of the AI review's column resolves to its help.
func TestAIReviewColumnHelp(t *testing.T) {
	s := aiReviewScene(t)
	if txt := s.Text(); !apptest.HasAll(txt, "CODEX · GPT-5", "since a3f9e1", "1 HIGH", "2 MED", "1 LOW", "2 dismissed", "Add project") {
		t.Fatalf("the column isn't drawn:\n%s", txt)
	}
	s.Lint("the AI review")
}

// hasRepo says se has a project of repo.
func hasRepo(se core.SessionState, repo string) bool {
	return slices.ContainsFunc(se.Projects, func(p core.Project) bool {
		return p.Name == repo || filepath.Base(p.Repo) == repo || filepath.Base(p.Dir) == repo
	})
}

// Get a second opinion is busy from the click: a second click doesn't ask for a second review.
func TestAIReviewButtonBusyFromTheClick(t *testing.T) {
	r, _, codex, _ := apptest.ReviewWindow(t)
	var at render.Point
	r.Latest("Get a second opinion", func(f headless.Frame) bool {
		for _, op := range f.Ops {
			if op.Kind == render.OpGlyphs && op.Run.Text == "Get a second opinion" {
				at = render.Point{X: op.At.X + op.Run.Advance/2, Y: op.At.Y - op.Run.Ascent/2}
				return true
			}
		}
		return false
	})
	for range 2 {
		r.Win.Send(render.PointerEvent{Kind: render.PointerMove, Pos: at})
		r.Win.Send(render.PointerEvent{Kind: render.PointerPress, Pos: at, Buttons: render.ButtonPrimary})
		r.Win.Send(render.PointerEvent{Kind: render.PointerRelease, Pos: at, Buttons: render.ButtonPrimary})
	}
	waitReviewer(t, codex)
	r.Taken()
	select {
	case <-codex.Started:
		t.Fatal("a second click started a second review")
	default:
	}
}
