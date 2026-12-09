package sessions_test

import (
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/agent/agenttest"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/apptest/rig"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/sessions"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui/layout"
)

// mockupPlan is the scene's PLAN.md, its lines where the threads are: L14, L22 and L31.
const mockupPlan = "# Round invoice lines half-to-even\n\n## Goal\n\n" +
	"Invoice totals must equal the sum of their rounded lines. Today they drift by up to one minor unit on tiered plans.\n\n" +
	"## Approach\n\n\n\n\n\n" +
	"- Add a `RoundingMode` type in `internal/pricing`.\n" +
	"- Round each line in minor units, ties to even.\n" +
	"- Totals sum the rounded lines; never re-round a total.\n\n\n\n\n\n\n" +
	"Currency precision comes from `currency.go`, keyed by ISO 4217 code, so JPY (0) and BHD (3) are handled.\n\n" +
	"## Pieces\n" +
	"```mermaid\nflowchart LR\n  usage.Meter --> pricing.Round --> billing.Invoice\n```\n" +
	"## Risks\n\n" +
	"- Historical invoices must not change: only new invoices round this way.\n" +
	"- Partners reconcile against our CSV export; flag the change in the changelog.\n"

// planScene is a session, pricing-rounding, planning: three docs, Claude drafting rev 4 of PLAN.md and just
// edited its precision line, a thread on L14 that needs you, one on L22 resolved, one on L31 Claude is working on,
// and one on api.md.
func planScene(t *testing.T, config ...func(*apptest.Config)) *apptest.Scene {
	t.Helper()
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "PLAN.md"), []byte(mockupPlan), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "api.md"), []byte("# API\n\n- `pricing.Round(amount, mode)`\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "ui.md"), []byte("# UI\n\nNothing changes on screen.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pricing, billing := filepath.Join(t.TempDir(), "pricing"), filepath.Join(t.TempDir(), "billing-ui")
	if err := os.MkdirAll(pricing, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(billing, 0o755); err != nil {
		t.Fatal(err)
	}
	s := apptest.New(t, apptest.Options{WorkDir: pricing, ScriptedFiles: true, Config: func(cfg *apptest.Config) {
		for _, c := range config {
			c(cfg)
		}
	}})
	s.SetNow(time.Date(2026, 10, 13, 14, 30, 0, 0, time.UTC))
	ago := func(d time.Duration) time.Time { return s.Now().Add(-d) }
	liam := "Liam Galvin"
	doc := func(file string, line int, text string) *core.Anchor {
		return &core.Anchor{Project: core.DocsProject, File: file, Line: line, Text: text}
	}
	plan := filepath.Join(ws, "PLAN.md")
	edit := core.FileDiff{Path: plan, Added: 1, Removed: 1, Lines: []core.DiffLine{
		{Op: "-", Old: 22, Text: "Currency precision comes from a hard-coded table in `round.go`, keyed by ISO 4217 code, so JPY (0) and BHD (3) are handled."},
		{Op: "+", New: 22, Text: "Currency precision comes from `currency.go`, keyed by ISO 4217 code, so JPY (0) and BHD (3) are handled."},
	}}
	var transcript []core.Item
	for i := range 4 {
		d := edit
		transcript = append(transcript, core.Item{ID: string(rune('a' + i)), Kind: core.ItemTool, Tool: "Edit", Diff: &d, Time: ago(time.Duration(4-i) * time.Minute)})
	}
	transcript[3].Time = ago(4 * time.Second)
	se := core.SessionState{ID: "pricing-rounding", Name: "pricing-rounding", Kind: core.KindPlan, StartWork: true, Status: core.StatusNeedsYou, Dir: ws,
		Ticket: "ENG-2231", Prompt: "Rounding on invoices drifts by 1¢ for tiered usage plans.",
		Projects: []core.Project{{Name: "pricing", Repo: pricing, Dir: pricing, Branch: "rethink/rounding", Primary: true, ReadOnly: true},
			{Name: "billing-ui", Repo: billing, Dir: billing, Branch: "rethink/rounding", ReadOnly: true}},
		Agent: core.AgentState{Provider: "claude", Model: "opus", Running: true, Working: true, TurnStarted: ago(30 * time.Second),
			Stats: core.Stats{Context: 36_000, ContextMax: 200_000, Cost: 0.62}},
		Transcript: transcript,
		Threads: []core.Thread{
			{ID: "0b1d2e3f", Status: core.ThreadResolved, Created: ago(20 * time.Minute), Updated: ago(15 * time.Minute),
				Comments: []core.Comment{{ID: "c0", Author: core.AuthorYou, Name: liam, Body: "Rounding on invoices drifts by 1¢ for tiered usage plans."}}},
			{ID: "a91c4d2e", Status: core.ThreadOpen, Created: ago(6 * time.Minute), Updated: ago(5 * time.Minute),
				Anchor: doc("PLAN.md", 14, "- Round each line in minor units, ties to even."),
				Comments: []core.Comment{
					{ID: "c1", Author: core.AuthorYou, Name: liam, Delivered: true, Time: ago(6 * time.Minute), Body: "Is half-even what finance actually wants? I'd assumed half-up."},
					{ID: "c2", Author: core.AuthorAgent, Name: "claude", Time: ago(5 * time.Minute),
						Body: "The Stripe invoices you reconcile against use half-even (`docs/billing.md:40`). Half-up would keep the 1¢ drift. Confirm and I'll note it under Risks?"},
				}},
			{ID: "5e6f7a8b", Status: core.ThreadResolved, Created: ago(12 * time.Minute), Updated: ago(4 * time.Second),
				Anchor: doc("PLAN.md", 22, "Currency precision comes from a hard-coded table in `round.go`, keyed by ISO 4217 code, so JPY (0) and BHD (3) are handled."),
				Comments: []core.Comment{
					{ID: "c3", Author: core.AuthorYou, Name: liam, Delivered: true, Time: ago(12 * time.Minute), Body: "Where does precision come from?"},
					{ID: "c4", Author: core.AuthorAgent, Name: "claude", Time: ago(4 * time.Second), Body: "Moved it to `currency.go`: edited."},
				}},
			{ID: "3c4d5e6f", Status: core.ThreadOpen, Busy: true, Active: true, Created: ago(time.Minute), Updated: ago(time.Second),
				Anchor: doc("PLAN.md", 31, "- Historical invoices must not change: only new invoices round this way."),
				Comments: []core.Comment{
					{ID: "c5", Author: core.AuthorYou, Name: liam, Delivered: true, Time: ago(time.Minute), Body: "How do we guarantee this? A flag on the invoice?"},
					{ID: "c6", Author: core.AuthorAgent, Name: "claude", Progress: true, Time: ago(time.Second), Body: "reading billing/invoice.go… checking for a `version` column"},
				}},
			{ID: "7d8e9f0a", Status: core.ThreadOpen, Created: ago(3 * time.Minute), Updated: ago(3 * time.Minute),
				Anchor:   doc("api.md", 3, "- `pricing.Round(amount, mode)`"),
				Comments: []core.Comment{{ID: "c7", Author: core.AuthorYou, Name: liam, Delivered: true, Time: ago(3 * time.Minute), Body: "Should mode be optional?"}}},
		},
	}
	s.Apply(core.SessionSynced{Session: se}, core.SessionFocused{ID: se.ID},
		core.UsageSampled{Usage: core.ProviderUsage{Provider: "claude", Plan: "Claude Max", Windows: []core.UsageWindow{
			{Name: "5h window", Used: .38}, {Name: "weekly", Used: .71}}}})
	return s
}

// PLAN.md rendered as a document with its line numbers where threads are, the agent's latest edit
// as an inline diff ("agent edited 4s ago"), the threads in the margin beside their lines (needs you, resolved
// folded, Claude working), the docs with their open threads, the source ticket, the projects, and readiness.
func TestPlanSnapshot(t *testing.T) {
	s := planScene(t)
	s.Run("plan.open", nil)
	s.SettleReads()
	s.Frames(6) // each margin card settles a frame after the one above it
	s.Lint("the plan view")
	s.Golden("plan")
	text := s.Text()
	for _, want := range []string{"DOCS", "PLAN.md", "api.md", "ui.md", "SOURCE", "ENG-2231", "REPOS", "pricing", "billing-ui",
		"rethink/rounding", "3 open",
		"PLAN", "pricing-rounding", "1 of 4 threads settled", "editing PLAN.md", "Start work", "Round invoice lines half-to-even",
		"PLAN.MD · REV 4", "Goal · Approach · Pieces · Risks", "Round each line in minor units, ties to even.", "AGENT EDITED 4S AGO",
		"a hard-coded table in", "MERMAID · FLOWCHART", "usage.Meter", "pricing.Round", "billing.Invoice", "14", "31", "· L14 ·", "NEEDS YOU", "Is half-even what finance",
		"L22", "RESOLVED", "CLAUDE · WORKING", "How do we guarantee this?"} {
		if !strings.Contains(text, want) {
			t.Errorf("the frame lacks %q", want)
		}
	}
	if strings.Contains(text, "Preview diff") {
		t.Error("the strip offers Preview diff: a plan has no change to diff")
	}
	if strings.Contains(s.Text(), "Should mode be optional?") {
		t.Error("api.md's thread shows in PLAN.md's margin")
	}
	// The plan's docs lead its navigator, above the repos; Start work is in its strip, off while threads are open.
	if docs, project := s.Node("Plan docs").Bounds, s.Node("pricing").Bounds; docs.Min.Y >= project.Min.Y {
		t.Errorf("Plan docs (y %v) isn't above the repos (y %v) in the navigator", docs.Min.Y, project.Min.Y)
	}
	if start := s.Node("Start work ⌘↵"); !start.Disabled || start.Bounds.Min.Y > 100 {
		t.Errorf("Start work isn't in the strip, dimmed while 3 threads are open: %+v", start)
	}
}

// The margin's threads sit beside the lines they're about: each card's top is level with its block's.
func TestPlanThreadsSitBesideTheirLines(t *testing.T) {
	s := planScene(t)
	s.Run("plan.open", nil)
	s.SettleReads()
	s.Frames(2)
	for _, pair := range [][2]string{{"Round each line", "Is half-even"}, {"Historical invoices", "How do we guarantee"}} {
		line, ok1 := s.TextStart(pair[0])
		card, ok2 := s.TextStart(pair[1])
		if !ok1 || !ok2 {
			t.Fatalf("missing %q or %q", pair[0], pair[1])
		}
		// The card's comment is under its header, a little below the line it's about; never above it.
		if d := card.Y - line.Y; d < 0 || d > 120 {
			t.Errorf("%q is %vpx from its line", pair[1], d)
		}
	}
}

// While planning there's one place for a doc's threads, its margin: the navigator has no Requests list, and its Docs
// has the requests that aren't in a margin instead: those on the whole plan, the plan's own first, then those on lines
// of code, with New request. Once work has started, Requests is back, with every thread.
func TestPlanDocThreadsAreInTheirMarginOnly(t *testing.T) {
	s := planScene(t)
	se, _ := s.Store().State().Session("pricing-rounding")
	snap := se.Snapshot()
	snap.Threads = append(snap.Threads, core.Thread{ID: "t-code", Anchor: &core.Anchor{Project: snap.Projects[0].Name, File: "internal/pricing/round.go", Line: 40},
		Comments: []core.Comment{{ID: "c-code", Author: core.AuthorAgent, Body: "Floor here drops the half-cent before it can round."}}})
	s.Apply(core.SessionSynced{Session: snap})
	s.Run("plan.open", nil)
	s.SettleReads()
	s.Frames(2)
	if !s.Has("Is half-even what finance") {
		t.Fatal("PLAN.md's thread isn't in its margin")
	}
	if s.FindRole(render.RoleList, "Requests") != nil {
		t.Error("planning, the navigator has a Requests list beside the doc's margin")
	}
	whole := s.TextOf(s.Find("On the whole plan"))
	if !apptest.HasAll(whole, "Rounding on invoices drifts", "ON THE CODE", "Floor here", "round.go:40", "New request") ||
		strings.Contains(whole, "Is half-even") {
		t.Errorf("Docs' requests on the whole plan and the code:\n%s", whole)
	}
	s.ClickNode("New request")
	s.Until("a new request's composer", func() bool { return s.Has("Write a request") })

	se, _ = s.Store().State().Session("pricing-rounding")
	snap = se.Snapshot()
	snap.Started = true
	s.Apply(core.SessionSynced{Session: snap})
	s.Frames(2)
	if l := s.TextOf(s.FindRole(render.RoleList, "Requests")); !apptest.HasAll(l, "Is half-even", "How do we guarantee", "Floor here") {
		t.Errorf("work started, the Requests list lacks the plan docs' threads:\n%s", l)
	}
}

// Plan → Start work: the dialog over the plan, with the plan's threads to clear, a fresh agent on the
// plan's model, a branch per project, and the session's sandbox and network.
func TestStartWorkDialogSnapshot(t *testing.T) {
	claude := agenttest.NewFake()
	claude.Name = "claude"
	s := planScene(t, apptest.Connect(rig.NewHost(t, claude).W))
	se, _ := s.Store().Session("pricing-rounding")
	for _, th := range se.Snapshot().Threads {
		if th.Status == core.ThreadOpen && th.Anchor != nil {
			th.Status = core.ThreadDeferred
			if err := s.Store().Apply(core.ThreadUpdated{Session: "pricing-rounding", Thread: th}); err != nil {
				t.Fatal(err)
			}
		}
	}
	s.Run("plan.open", nil)
	s.Run("plan.work.start", nil)
	for range 3 {
		s.Frame()
	}
	s.Lint("the Start work dialog")
	s.Golden("plan-start-work")
	text := s.Text()
	for _, want := range []string{"START WORK", "pricing-rounding", "THREADS", "1 goes · 3 carried", "Clear the plan's threads",
		"Restart the agent with a fresh context", "from the plan docs and the work pack", "opus", "BRANCHES", "pricing", "billing-ui",
		"rethink/rounding", "RUN ON", "Sandbox", "Open network", "Cancel", "Start work"} {
		if !strings.Contains(text, want) {
			t.Errorf("the dialog lacks %q", want)
		}
	}
}

// A closed thread in the margin unfolds to its card for reading and collapses back, and stays resolved throughout.
func TestPlanClosedThreadUnfoldsWithoutReopening(t *testing.T) {
	s := planScene(t)
	s.Run("plan.open", nil)
	s.Until("the plan", func() bool { return s.Has("PLAN.MD · REV 4") })
	s.Frames(3)
	if s.Find("Collapse the thread") != nil { // folded, its line quotes the comment, as far as it fits
		t.Fatal("the resolved thread shows its card before it's unfolded")
	}
	replies := s.Count("Reply to the thread")
	s.ClickNode("Show the thread")
	if !s.Has("Where does precision come from?") {
		t.Fatal("the resolved thread didn't unfold")
	}
	s.Node("Collapse the thread")
	s.Node("reopen")
	if s.Count("Reply to the thread") != replies {
		t.Error("an unfolded closed thread offers a reply")
	}
	se, _ := s.Store().Session("pricing-rounding")
	if th, _ := se.Snapshot().Thread("5e6f7a8b"); th.Status != core.ThreadResolved {
		t.Errorf("unfolding made the thread %s", th.Status)
	}
	s.ClickNode("Collapse the thread")
	if s.Find("Collapse the thread") != nil || s.Find("Show the thread") == nil {
		t.Error("the thread didn't fold back")
	}
}

// editor.resolved_threads = "hidden" leaves resolved threads out of the margin, folded line and all.
func TestResolvedThreadsHiddenOption(t *testing.T) {
	s := planScene(t)
	if err := s.Registry().Options().Set("editor.resolved_threads", registry.LayerUser, registry.At{}, "hidden"); err != nil {
		t.Fatal(err)
	}
	s.Run("plan.open", nil)
	s.Until("the plan", func() bool { return s.Has("PLAN.MD · REV 4") })
	s.Frames(3)
	if s.Find("Show the thread") != nil {
		t.Error("the resolved thread shows folded with editor.resolved_threads hidden")
	}
}

// threads.resolved.toggle hides and brings back the resolved threads of a presentation already open.
func TestResolvedThreadsToggleInOpenPresentation(t *testing.T) {
	s := planScene(t)
	s.Run("plan.open", nil)
	s.Until("the plan", func() bool { return s.Has("PLAN.MD · REV 4") })
	s.Frames(3)
	for _, want := range []bool{false, true} {
		s.Run("threads.resolved.toggle", nil)
		s.Frames(3)
		if got := s.Find("Show the thread") != nil; got != want {
			t.Fatalf("after threads.resolved.toggle the resolved thread showing is %v, not %v", got, want)
		}
	}
}

// With no doc picked, the plan shows the first doc as the docs come in: PLAN.md once it's there, though another
// doc was read first.
func TestPlanShowsPLANOnceItComesIn(t *testing.T) {
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "api.md"), []byte("# API\n\nthe api doc's body\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	s := apptest.New(t, apptest.Options{WorkDir: dir})
	s.Apply(core.SessionSynced{Session: core.SessionState{ID: "p", Name: "p", Kind: core.KindPlan, StartWork: true, Status: core.StatusQuiet,
		Dir: ws, Projects: []core.Project{{Name: "x", Repo: dir, Dir: dir, Primary: true, ReadOnly: true}}}})
	s.Apply(core.SessionFocused{ID: "p"})
	s.Run("plan.open", nil)
	s.Until("api.md shown", func() bool { return s.Has("the api doc's body") })
	if err := os.WriteFile(filepath.Join(ws, "PLAN.md"), []byte("# Plan\n\nthe plan's own body\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.Until("PLAN.md shown, once it's there", func() bool {
		s.SettleReads()
		return s.Has("the plan's own body")
	})
}

// A plan doc clicked in the docs list comes to the front, though another tab was in front of the plan: the click
// is to read that doc, not to note it for later.
func TestAPlanDocClickedComesToTheFront(t *testing.T) {
	s := planScene(t)
	s.Run("plan.open", nil)
	s.SettleReads()
	se, _ := s.Store().State().Session(apptest.Named(s.Store().State(), "pricing-rounding"))
	other := filepath.Join(se.Snapshot().Projects[0].Dir, "notes.go")
	if err := os.WriteFile(other, []byte("package pricing\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.Run("editor.open", registry.Args{"path": other})
	s.Until("the file's tab", func() bool { return s.Find("notes.go") != nil })
	s.ClickOn("notes.go") // its tab: the file in front, the plan behind it
	s.Quiet()
	shown := func(id string) bool {
		return slices.ContainsFunc(s.Host().Layout().Shown(), func(v layout.ViewRef) bool { return v.ID == id })
	}
	if shown(sessions.PlanView) {
		t.Fatalf("the plan is still in front of the editor's tab: shown %+v visible %+v\n%s", s.Host().Layout().Shown(), s.Host().Layout().Visible(), s.Text())
	}
	s.ClickOn("api.md")
	s.Quiet()
	if !shown(sessions.PlanView) {
		t.Errorf("a click on api.md left the plan behind; in front: %v", s.Host().Layout().Shown())
	}
	s.WantFrame("pricing.Round(amount, mode)")
}

// A line with a resolved thread on it takes a new one: clicking it opens the composer, beside the folded old one.
func TestAResolvedThreadsLineTakesANewThread(t *testing.T) {
	s := planScene(t)
	s.Run("plan.open", nil)
	s.SettleReads()
	s.Quiet()
	s.WantFrame("RESOLVED")
	s.ClickText("Currency precision comes from")
	s.Quiet()
	s.WantFrame("New thread", "· L22")
}

// A doc that got shorter than its threads' lines still takes a new thread on any line it has: the threads past its
// end don't stop the composer from opening.
func TestAShortenedDocStillTakesNewThreads(t *testing.T) {
	s := planScene(t)
	se, _ := s.Store().State().Session(apptest.Named(s.Store().State(), "pricing-rounding"))
	if err := os.WriteFile(filepath.Join(se.Snapshot().Dir, "PLAN.md"), []byte("# Round invoice lines\n\nKeep it short.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.Run("plan.open", nil)
	s.SettleReads()
	s.Quiet()
	s.WantFrame("Keep it short.")
	s.ClickText("Keep it short.")
	s.Quiet()
	s.WantFrame("New thread")
	for _, n := range s.Store().State().Notifications {
		t.Logf("notice: %s %s", n.Title, n.Text)
	}
}

// A thread being opened on a line stays open when the doc changes under it (the agent edits it, so it's read
// again), and a click on the same line after still opens one: the composer is never lost to a doc read again.
func TestAComposerOutlivesTheDocBeingReadAgain(t *testing.T) {
	s := planScene(t)
	se, _ := s.Store().State().Session(apptest.Named(s.Store().State(), "pricing-rounding"))
	plan := filepath.Join(se.Snapshot().Dir, "PLAN.md")
	s.Run("plan.open", nil)
	s.SettleReads()
	s.Quiet()
	s.ClickText("Round each line in minor units, ties to even.")
	s.Quiet()
	s.WantFrame("New thread", "· L14")

	s.WriteFiles(filepath.Dir(plan), map[string]string{"PLAN.md": strings.Replace(mockupPlan, "## Goal", "## Goal\n\nOne more line.", 1)})
	s.SettleReads()
	s.Quiet()
	s.WantFrame("One more line.", "New thread", "· L16")

	s.Type("Esc")
	s.Quiet()
	s.WriteFiles(filepath.Dir(plan), map[string]string{"PLAN.md": mockupPlan})
	s.SettleReads()
	s.Quiet()
	s.ClickText("Round each line in minor units, ties to even.")
	s.Quiet()
	s.WantFrame("New thread", "· L14")
}

// A plan doc's GIF plays in place, on the window's clock: the fixture is red for 100ms, then blue in the middle.
func TestAPlanDocsGIFPlays(t *testing.T) {
	ws, dir := t.TempDir(), t.TempDir()
	gif, err := os.ReadFile(filepath.Join("..", "..", "internal", "imagex", "testdata", "anim.gif"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "demo.gif"), gif, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "PLAN.md"), []byte("# Plan\n\n- 🚀 ship it\n\n![the demo](demo.gif)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := apptest.New(t, apptest.Options{WorkDir: dir})
	o := s.UI().Options()
	o.ReducedMotion = false
	s.UI().SetOptions(o)
	s.SetNow(time.Unix(1000, 0))
	s.Apply(core.SessionSynced{Session: core.SessionState{ID: "p", Name: "p", Kind: core.KindPlan, StartWork: true, Status: core.StatusQuiet,
		Dir: ws, Projects: []core.Project{{Name: "x", Repo: dir, Dir: dir, Primary: true, ReadOnly: true}}}})
	s.Apply(core.SessionFocused{ID: "p"})
	s.Run("plan.open", nil)
	s.Until("the GIF drawn", func() bool {
		s.SettleReads()
		return s.NodeRole("image", "the demo") != nil
	})
	middle := func() color.RGBA {
		t.Helper()
		r := s.NodeRole("image", "the demo").Bounds
		for _, op := range s.List().Ops {
			if op.Kind == render.OpImage && op.At.X >= r.Min.X-1 && op.At.X <= r.Max.X && op.At.Y >= r.Min.Y-1 && op.At.Y <= r.Max.Y {
				return op.Image.RGBAAt(op.Image.Rect.Dx()/2, op.Image.Rect.Dy()/2)
			}
		}
		t.Fatal("the GIF's pixels aren't drawn")
		return color.RGBA{}
	}
	s.Frames(2)
	if c := middle(); c.R != 255 || c.B != 0 {
		t.Errorf("first drawn %v, want the red frame", c)
	}
	s.SetNow(s.Now().Add(150 * time.Millisecond))
	s.Frames(2)
	if c := middle(); c.B != 255 || c.R != 0 {
		t.Errorf("150ms on, drawn %v, want the blue frame", c)
	}
}

// The plan's docs show once, in the navigator's Docs: never docked beside it as well. Its prompt isn't repeated there:
// it's the plan's own thread, under On the whole plan.
func TestPlanDocsShowOnce(t *testing.T) {
	dir := t.TempDir()
	s := apptest.New(t, apptest.Options{WorkDir: dir})
	s.Apply(core.SessionSynced{Session: core.SessionState{ID: "p", Name: "p", Kind: core.KindPlan, StartWork: true, Status: core.StatusQuiet,
		Dir: t.TempDir(), Prompt: "plan the rounding", Projects: []core.Project{{Name: "x", Repo: dir, Dir: dir, Primary: true, ReadOnly: true}}}})
	s.Apply(core.SessionFocused{ID: "p"})
	s.Until("the plan laid out", func() bool { return s.Has("NO PLAN DOCS YET") })
	s.Run("plan.open", nil)
	s.Frames(2)
	if slices.ContainsFunc(s.Host().Layout().All(), func(v layout.ViewRef) bool { return v.ID == kit.PlanDocsView }) {
		t.Errorf("the plan's docs are docked beside the navigator: %v", s.Host().Layout().All())
	}
	if n := s.Count("On the whole plan"); n != 1 {
		t.Errorf("the plan's docs show %d times", n)
	}
	if s.Find("Source") != nil || strings.Contains(s.Text(), "plan the rounding") {
		t.Errorf("Docs repeats the plan's prompt:\n%s", s.Text())
	}
}

// Once work starts, the plan's docs are a section of the navigator like the others: opening the plan leaves its repos,
// their files and their Git and pull request tools in view, rather than a list of the projects in their place.
func TestStartedPlanKeepsItsRepos(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "PLAN.md"), []byte("# Round\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	s := apptest.New(t, apptest.Options{WorkDir: repo})
	s.Apply(core.SessionSynced{Session: core.SessionState{ID: "p", Name: "p", Kind: core.KindPlan, StartWork: true, Started: true,
		Status: core.StatusQuiet, Dir: dir, Prompt: "plan the rounding",
		Projects: []core.Project{{Name: "pricing", Repo: repo, Dir: repo, Branch: "rethink/rounding", Primary: true}}}})
	s.Apply(core.SessionFocused{ID: "p"})
	s.Run("plan.open", nil)
	s.SettleReads()
	s.WantFrame("REPOS", "pricing", "rethink/rounding", "PLAN.md")
	if s.Find("Projects") != nil {
		t.Errorf("the navigator lists the projects in place of their repos:\n%s", s.Text())
	}
	for _, tool := range []string{"Git", "Pull requests"} {
		if s.Find(tool) == nil {
			t.Errorf("the navigator has no %s tool:\n%s", tool, s.Text())
		}
	}
	if s.FindRole(render.RoleList, "Plan docs") != nil {
		t.Error("the Plan section isn't folded once work has started")
	}
	s.Run("navigator.section.toggle", registry.Args{"name": "plan"})
	s.Until("the Plan section open", func() bool { return s.FindRole(render.RoleList, "Plan docs") != nil })
	if !s.Has("REPOS") {
		t.Error("the Plan section open, Repos is gone")
	}
}

// A view the navigator shows as a tool of its own gives the column back once a section of the session in front shows it.
func TestADockedViewGivesWayToItsSection(t *testing.T) {
	dir, repo := t.TempDir(), t.TempDir()
	s := apptest.New(t, apptest.Options{WorkDir: repo})
	s.Apply(core.SessionSynced{Session: core.SessionState{ID: "w", Name: "w", Kind: core.KindWork, Status: core.StatusQuiet, Dir: t.TempDir(),
		Projects: []core.Project{{Name: "billing", Repo: repo, Dir: repo, Primary: true}}}})
	s.Apply(core.SessionSynced{Session: core.SessionState{ID: "p", Name: "p", Kind: core.KindPlan, StartWork: true, Started: true,
		Status: core.StatusQuiet, Dir: dir, Projects: []core.Project{{Name: "pricing", Repo: repo, Dir: repo, Branch: "rethink/rounding", Primary: true}}}})
	s.Apply(core.SessionFocused{ID: "w"})
	s.Run("view.open", registry.Args{"id": kit.PlanDocsView, "place": "dock", "edge": "left", "title": "Plan docs"})
	s.WantFrame("PLAN DOCS")
	s.Apply(core.SessionFocused{ID: "p"})
	s.WantFrame("REPOS", "pricing", "rethink/rounding")
	if s.Has("PLAN DOCS") {
		t.Errorf("the plan's docs still take the navigator:\n%s", s.Text())
	}
}
