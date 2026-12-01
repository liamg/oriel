package host

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/agent/agenttest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/gitx/gittest"
	"github.com/liamg/oriel/host/hostapi"
)

// changed starts a work session on the fake and gives its worktree a commit and uncommitted work: the change to
// review. It returns the session and its worktree.
func (r *rig) changed() (core.SessionID, *gittest.Repo) {
	r.t.Helper()
	id, a := r.workSession("Round half to even")
	a.WaitSent(r.t)
	wt := &gittest.Repo{T: r.t, Dir: r.session(id).Projects[0].Dir, When: r.repo.When}
	wt.Write(map[string]string{"round.go": "package pricing\n\nfunc Round() int { return 2 }\n"})
	wt.Commit("Claude", "round half to even")
	wt.Write(map[string]string{"currency.go": "package pricing\n\nvar half = 1\n"})
	return id, wt
}

// reviewer is the next session a provider starts, which must be on the ai-review pack.
func reviewer(t *testing.T, f *agenttest.Fake) *agenttest.FakeSession {
	t.Helper()
	s := f.WaitStarted(t)
	if s.Spec.Pack.Name != hostapi.AIReviewPack {
		t.Fatalf("%s started a session on the %q pack, want %s", f.ID(), s.Spec.Pack.Name, hostapi.AIReviewPack)
	}
	return s
}

// A review on a picked provider: the reviewer is that provider, on the ai-review pack, given the branch's change and only read-only tools; whatever it asks permission for is
// refused; each finding it reports is a session event as it comes, and the review ends with its turn.
func TestAIReviewRunsOnThePickedProvider(t *testing.T) {
	codex := &agenttest.Fake{Name: "codex", Started: make(chan *agenttest.FakeSession, 4), Offers: []agent.Model{{ID: "gpt-5", Default: true}}}
	r := newRig(t, codex)
	id, wt := r.changed()
	rid, err := r.w.reviews.AIReview(context.Background(), hostapi.AIReviewReq{Session: id, Provider: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	rv := reviewer(t, codex)
	base := strings.TrimSpace(wt.Git("rev-parse", "--short", "main"))
	for _, want := range []string{"fake · m1 wrote it", "The change since " + base, "+func Round() int { return 2 }", "+var half = 1", "Round half to even"} {
		if !strings.Contains(rv.Spec.Prompt, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, rv.Spec.Prompt)
		}
	}
	if rv.Spec.Model != "gpt-5" || rv.Spec.Policy != agent.PolicyAsk || rv.Spec.Cwd != r.session(id).Dir {
		t.Errorf("reviewer spec: model %q, policy %q, cwd %q", rv.Spec.Model, rv.Spec.Policy, rv.Spec.Cwd)
	}
	var tools []string
	for _, tl := range rv.Spec.Tools {
		tools = append(tools, tl.Name)
	}
	if strings.Join(tools, ",") != "finding,projects" {
		t.Errorf("the reviewer's tools: %v", tools)
	}
	se := r.session(id)
	if got, ok := se.LastAIReview(); !ok || got.ID != rid || !got.Running || got.Provider != "codex" || got.Since() != base {
		t.Fatalf("the review while running: %+v", got)
	}
	denied := rv.Ask(agent.Permission{ID: "p1", Tool: "Bash", Summary: "go test ./..."})
	if d := <-denied; d.Allow || !strings.Contains(d.Note, "only reads") {
		t.Errorf("the reviewer's permission was answered %+v", d)
	}
	rv.Call(t, "finding", map[string]any{"severity": "low", "category": "style", "title": "Magic number 2", "file": "round.go", "line": 3})
	rv.Call(t, "finding", map[string]any{"severity": "high", "category": "Correctness", "title": "Historic invoices re-rounded",
		"file": "billing/invoice.go:118", "body": "Regenerate() calls RoundMinor on stored lines.", "repo": "billing-ui"})
	if out := rv.Call(t, "finding", map[string]any{"severity": "low", "title": "magic number 2", "file": "round.go"}); out != "already reported" {
		t.Errorf("a repeated finding: %q", out)
	}
	r.eventually(id, "findings as they come", func(se core.SessionState) bool { return len(se.Findings) == 2 })
	rv.Emit(agent.Message{Role: core.ItemAssistant, Text: "Two findings.\n\nOne real bug; fix it before merging."})
	rv.Emit(agent.TurnEnd{})
	se = r.eventually(id, "the review to end", func(se core.SessionState) bool { l, _ := se.LastAIReview(); return !l.Running })
	got, _ := se.LastAIReview()
	if got.Error != "" || got.Verdict != "One real bug; fix it before merging." || got.Ended.IsZero() {
		t.Errorf("the review: %+v", got)
	}
	fs := se.SortedFindings()
	if fs[0].Severity != "high" || fs[0].Category != "correctness" || fs[0].File != "billing/invoice.go" || fs[0].Line != 118 ||
		fs[0].Repo != "billing-ui" || fs[0].Review != rid || fs[0].Project != se.Projects[0].Name {
		t.Errorf("the high finding: %+v", fs[0])
	}
	if !rv.Closed() {
		t.Error("the reviewer is still running")
	}
	if ok, label := se.AIReviewGate(); ok || label != "1 high or critical open" {
		t.Errorf("gate: %v %q", ok, label)
	}
}

// By default the reviewer is a second opinion: another signed-in provider, at its default model. A request that names
// a model alone stays on the session agent's provider, whose model it is; with no other provider signed in, the
// session's own agent reviews, on its model.
func TestAIReviewIsASecondOpinion(t *testing.T) {
	codex := &agenttest.Fake{Name: "codex", Started: make(chan *agenttest.FakeSession, 4), Offers: []agent.Model{{ID: "gpt-5", Default: true}}}
	r := newRig(t, codex)
	r.fake.Offers = []agent.Model{{ID: "m1", Default: true}, {ID: "m2"}}
	id, _ := r.changed()
	ended := func(n int) core.AIReview {
		se := r.eventually(id, "the review to end", func(se core.SessionState) bool {
			l, _ := se.LastAIReview()
			return len(se.AIReviews) == n && !l.Running
		})
		l, _ := se.LastAIReview()
		return l
	}
	if _, err := r.w.reviews.AIReview(context.Background(), hostapi.AIReviewReq{Session: id}); err != nil {
		t.Fatal(err)
	}
	rv := reviewer(t, codex)
	if rv.Spec.Model != "gpt-5" {
		t.Errorf("the second opinion runs on %q, want gpt-5", rv.Spec.Model)
	}
	rv.Emit(agent.TurnEnd{})
	if l := ended(1); l.Provider != "codex" || l.Model != "gpt-5" {
		t.Errorf("the review: %+v", l)
	}

	if _, err := r.w.reviews.AIReview(context.Background(), hostapi.AIReviewReq{Session: id, Model: "m2", Full: true}); err != nil {
		t.Fatal(err)
	}
	reviewer(t, r.fake).Emit(agent.TurnEnd{})
	if l := ended(2); l.Provider != "fake" || l.Model != "m2" {
		t.Errorf("with a model asked for: %+v", l)
	}

	codex.SignIn(false)
	if _, err := r.w.reviews.AIReview(context.Background(), hostapi.AIReviewReq{Session: id, Full: true}); err != nil {
		t.Fatal(err)
	}
	rv = reviewer(t, r.fake)
	if rv.Spec.Model != "m1" {
		t.Errorf("with no other provider, the reviewer runs on %q, want m1", rv.Spec.Model)
	}
	rv.Emit(agent.TurnEnd{})
	if l := ended(3); l.Provider != "fake" || l.Model != "m1" {
		t.Errorf("with no other provider: %+v", l)
	}
}

// "Re-review changes" reviews what changed since the last review's commit, telling the reviewer what it found
// before and what became of it; with nothing new it says so.
func TestAIReReviewIsSinceTheLastReview(t *testing.T) {
	codex := &agenttest.Fake{Name: "codex", Started: make(chan *agenttest.FakeSession, 4)}
	r := newRig(t, codex)
	id, wt := r.changed()
	if _, err := r.w.reviews.AIReview(context.Background(), hostapi.AIReviewReq{Session: id, Provider: "codex"}); err != nil {
		t.Fatal(err)
	}
	rv := reviewer(t, codex)
	rv.Call(t, "finding", map[string]any{"severity": "medium", "title": "No test for ties", "file": "round.go", "line": 3})
	rv.Emit(agent.TurnEnd{})
	se := r.eventually(id, "the review to end", func(se core.SessionState) bool { l, _ := se.LastAIReview(); return !l.Running })
	first, _ := se.LastAIReview()
	head := strings.TrimSpace(wt.Git("rev-parse", "--short", "HEAD"))
	if first.Projects[0].Head != head {
		t.Fatalf("the review's head %q, want %q", first.Projects[0].Head, head)
	}
	if err := r.w.reviews.SetFindings(core.FindingsRecorded{Session: id, Findings: []core.Finding{{ID: se.Findings[0].ID, Dismissed: true}}}); err != nil {
		t.Fatal(err)
	}
	wt.Write(map[string]string{"currency.go": "package pricing\n\nvar half = 5\n"})
	wt.Commit("Claude", "currency")
	wt.Write(map[string]string{"tiers.go": "package pricing\n"})
	if _, err := r.w.reviews.AIReview(context.Background(), hostapi.AIReviewReq{Session: id, Provider: "codex"}); err != nil {
		t.Fatal(err)
	}
	rv = reviewer(t, codex)
	if !strings.Contains(rv.Spec.Prompt, "What changed since the last review (at "+head+")") || strings.Contains(rv.Spec.Prompt, "func Round() int") ||
		!strings.Contains(rv.Spec.Prompt, "+var half = 5") || !strings.Contains(rv.Spec.Prompt, "[medium] No test for ties (round.go:3): dismissed by the user") {
		t.Errorf("the re-review's prompt:\n%s", rv.Spec.Prompt)
	}
	rv.Emit(agent.TurnEnd{})
	r.eventually(id, "the re-review to end", func(se core.SessionState) bool {
		l, _ := se.LastAIReview()
		return len(se.AIReviews) == 2 && !l.Running
	})
	if _, err := r.w.reviews.AIReview(context.Background(), hostapi.AIReviewReq{Session: id, Provider: "codex"}); err == nil || !strings.Contains(err.Error(), "nothing has changed") {
		t.Errorf("a re-review with nothing new: %v", err)
	}
}

// A reviewer that writes its findings as JSON instead of calling the tool still has them read; a reviewer that
// fails says why.
func TestAIReviewReadsFindingsFromItsAnswer(t *testing.T) {
	codex := &agenttest.Fake{Name: "codex", Started: make(chan *agenttest.FakeSession, 4)}
	r := newRig(t, codex)
	id, _ := r.changed()
	if _, err := r.w.reviews.AIReview(context.Background(), hostapi.AIReviewReq{Session: id, Provider: "codex"}); err != nil {
		t.Fatal(err)
	}
	rv := reviewer(t, codex)
	rv.Emit(agent.Message{Role: core.ItemAssistant, Text: "Found one.\n\n```json\n{\"findings\": [{\"severity\": \"med\", \"category\": \"tests\", " +
		"\"title\": \"No test for BHD ties\", \"file\": \"round_test.go\", \"line\": \"31\", \"description\": \"The table covers JPY and USD only.\"}]}\n```\n"})
	rv.Emit(agent.TurnEnd{})
	se := r.eventually(id, "the finding and the review's end", func(se core.SessionState) bool {
		l, _ := se.LastAIReview()
		return len(se.Findings) == 1 && !l.Running
	})
	if f := se.Findings[0]; f.Severity != "medium" || f.Line != 31 || f.Body != "The table covers JPY and USD only." {
		t.Errorf("finding: %+v", f)
	}
	if _, err := r.w.reviews.AIReview(context.Background(), hostapi.AIReviewReq{Session: id, Provider: "codex", Full: true}); err != nil {
		t.Fatal(err)
	}
	rv = reviewer(t, codex)
	rv.Emit(agent.Failure{Err: "the model is overloaded"})
	rv.Emit(agent.TurnEnd{})
	se = r.eventually(id, "the failed review", func(se core.SessionState) bool {
		l, _ := se.LastAIReview()
		return len(se.AIReviews) == 2 && !l.Running
	})
	if l, _ := se.LastAIReview(); l.Error != "the model is overloaded" {
		t.Errorf("the failed review: %+v", l)
	}
}

// "→ Thread" and "Fix" turn a finding into a thread on its line for the author agent, rated as the finding,
// and the finding remembers its thread; dismissing one keeps it, set aside.
func TestAFindingBecomesAThread(t *testing.T) {
	codex := &agenttest.Fake{Name: "codex", Started: make(chan *agenttest.FakeSession, 4)}
	r := newRig(t, codex)
	id, _ := r.changed()
	if _, err := r.w.reviews.AIReview(context.Background(), hostapi.AIReviewReq{Session: id, Provider: "codex"}); err != nil {
		t.Fatal(err)
	}
	rv := reviewer(t, codex)
	rv.Call(t, "finding", map[string]any{"severity": "high", "title": "Ties round away from zero", "file": "round.go", "line": 3})
	rv.Emit(agent.TurnEnd{})
	se := r.eventually(id, "the finding", func(se core.SessionState) bool { return len(se.Findings) == 1 })
	f := se.Findings[0]
	tid, err := r.w.run.Comment(context.Background(), hostapi.CommentReq{Session: id, Anchor: &core.Anchor{Project: f.Project, File: f.File, Line: f.Line},
		Title: f.Title, Body: "Fix this", Severity: f.Severity, Finding: f.ID})
	if err != nil {
		t.Fatal(err)
	}
	se = r.session(id)
	th, _ := se.Thread(tid)
	if th.Origin != core.OriginAIReview || th.Comments[0].Severity != "high" || th.Anchor.Line != 3 {
		t.Errorf("thread: %+v", th)
	}
	if got, _ := se.Finding(f.ID); got.Thread != tid {
		t.Errorf("the finding's thread: %+v", got)
	}
	if !se.FindingOpen(se.Findings[0]) {
		t.Error("a finding whose thread is open isn't open")
	}
	if err := r.w.run.SetThread(hostapi.ThreadReq{Session: id, Thread: tid, Status: core.ThreadResolved}); err != nil {
		t.Fatal(err)
	}
	if se := r.session(id); se.FindingOpen(se.Findings[0]) {
		t.Error("a finding whose thread is resolved is still open")
	}
	if _, err := r.w.run.Comment(context.Background(), hostapi.CommentReq{Session: id, Body: "x", Finding: "nope"}); err == nil {
		t.Error("a thread from a finding that isn't there")
	}
}

// panicky is a provider whose Start panics.
type panicky struct{ *agenttest.Fake }

func (panicky) Start(context.Context, agent.StartSpec) (agent.Session, error) {
	panic("reviewer blew up")
}

// A reviewer that panics ends its review with the failure, and the host carries on.
func TestAIReviewSurvivesAPanic(t *testing.T) {
	r := newRig(t, panicky{&agenttest.Fake{Name: "codex"}})
	id, _ := r.changed()
	if _, err := r.w.reviews.AIReview(context.Background(), hostapi.AIReviewReq{Session: id, Provider: "codex"}); err != nil {
		t.Fatal(err)
	}
	se := r.eventually(id, "the review to end", func(se core.SessionState) bool { l, _ := se.LastAIReview(); return !l.Running })
	if l, _ := se.LastAIReview(); !strings.Contains(l.Error, "reviewer blew up") {
		t.Errorf("the review: %+v", l)
	}
}

// Close waits for a running review to end, so how it ended is in its session's log.
func TestCloseWaitsForAIReview(t *testing.T) {
	codex := &agenttest.Fake{Name: "codex", Started: make(chan *agenttest.FakeSession, 4), HoldClose: make(chan struct{}), Closing: make(chan *agenttest.FakeSession, 4)}
	r := newRig(t, codex)
	release := sync.OnceFunc(func() { close(codex.HoldClose) })
	t.Cleanup(release) // a failure before the release mustn't leave the host's Close waiting
	id, _ := r.changed()
	if _, err := r.w.reviews.AIReview(context.Background(), hostapi.AIReviewReq{Session: id, Provider: "codex"}); err != nil {
		t.Fatal(err)
	}
	reviewer(t, codex)
	closed := make(chan struct{})
	go func() {
		_ = r.w.Close()
		close(closed)
	}()
	select {
	case <-codex.Closing:
	case <-time.After(waitTimeout):
		t.Fatal("the reviewer wasn't closed")
	}
	select {
	case <-closed:
		t.Error("Close returned while the review was still ending")
	default:
	}
	release()
	<-closed
	r.open()
	if l, _ := r.session(id).LastAIReview(); l.Running || l.Error != "Oriel stopped during the review" {
		t.Errorf("the review after a restart: %+v", l)
	}
}
