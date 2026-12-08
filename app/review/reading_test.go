package review_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/app/review"
	"github.com/liamg/oriel/core"
	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/integ/github/ghtest"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui/widget"
)

// readingFiles are a PR's source, its test and its doc.
var readingFiles = []prFile{
	{"bucket.go", "package ratelimit\n\nfunc Take() int { return 1 }\n"},
	{"bucket_test.go", "package ratelimit\n\nfunc TestTake(t *testing.T) {}\n"},
	{"docs/ratelimit.md", "# Rate limits\n\nEach key gets 60 requests a minute.\n"},
}

// A review reads in order: the navigator's Files lists the PR's files, sources first until the agent sets its order,
// then in the agent's order, each with why it comes there. ⌘⏎ takes the review a step on from what's in front: from
// the Brief into the diff at the first file not read, from the diff to Submit review, and from there it posts. In the diff,
// files go in reading order; R marks one read and moves on, ]f and [f move between them, ]t goes to the next thread,
// and the brief, pinned over it, unfolds with gb.
func TestReadingTheReviewInOrder(t *testing.T) {
	s, lw, hub, pr, id, _ := prReviewSceneWith(t, false, readingFiles...)
	a := lw.Fake.WaitStarted(t)
	for a.Spec.Pack.Name != "review" {
		a = lw.Fake.WaitStarted(t)
	}
	s.Until("the PR's files in the navigator", func() bool { return s.Has("FILES", "0/3 read", "ratelimit.md", "bucket_test.go") })
	above := func(a, b string) bool {
		return s.Within("Reading order", a).Bounds.Min.Y < s.Within("Reading order", b).Bounds.Min.Y
	}
	if !above("bucket.go", "bucket_test.go") || !above("bucket_test.go", "docs/ratelimit.md") {
		t.Error("before the agent says, the files aren't sources, then tests, then docs")
	}
	s.WantFrame("From bucket.go, in reading order")

	a.Call(t, "reading_order", map[string]any{"files": []any{
		map[string]any{"path": "docs/ratelimit.md", "why": "what it promises"},
		map[string]any{"path": "bucket.go", "why": "the bucket itself"},
		map[string]any{"path": "bucket_test.go"},
	}})
	s.Until("the agent's order, with why", func() bool {
		return s.Has("what it promises", "the bucket itself", "From ratelimit.md, in the agent's order")
	})
	if !above("docs/ratelimit.md", "bucket.go") || !above("bucket.go", "bucket_test.go") {
		t.Error("the files aren't in the agent's order")
	}

	// ⌘⏎ on the Brief: the diff, on the first file not read.
	selected := func(path string) func() bool {
		return func() bool {
			n := s.FindRole(render.RoleButton, path)
			return s.Showing(kit.DiffView) && n != nil && n.Selected
		}
	}
	s.Press("<D-CR>")
	s.Until("the diff on the doc, first", selected("docs/ratelimit.md"))
	s.Until("the doc's lines", func() bool { return s.Has("Each key gets 60 requests a minute.") })
	diffY := func(path string) float32 { return s.NodeRole(render.RoleButton, path).Bounds.Min.Y }
	if !(diffY("docs/ratelimit.md") < diffY("bucket.go") && diffY("bucket.go") < diffY("bucket_test.go")) {
		t.Error("the diff's files aren't in reading order")
	}

	// The brief, pinned over the diff, unfolds with gb and folds again.
	if s.Find("The pull request's brief") == nil || s.Has("Adds a token bucket") {
		t.Fatal("no brief folded over the diff")
	}
	s.Press("gb")
	s.Until("the brief unfolded", func() bool { return s.Has("Adds a token bucket") })
	s.Press("gb")
	s.Until("the brief folded", func() bool { return !s.Has("Adds a token bucket") })

	// R marks the doc read and moves on; ]f and [f move between files.
	s.Press("R")
	s.UntilState("the doc read", func(st core.State) bool {
		sess, _ := st.Session(id)
		se := sess.Snapshot()
		p, _ := review.PRProject(se)
		return se.ReviewOf(p.Name, "docs/ratelimit.md").Read()
	})
	s.Until("the bucket next, 1 of 3 read", func() bool { return selected("bucket.go")() && s.Has("1/3 read", "1 of 3 read") })
	s.Press("]f")
	s.Until("the test after it", selected("bucket_test.go"))
	s.Press("[f")
	s.Until("the bucket before it", selected("bucket.go"))

	// ]t: the next thread on the diff's lines, the agent's finding on the test.
	a.Call(t, "comment", map[string]any{"file": "bucket_test.go", "line": 3, "severity": "high", "category": "tests", "body": "No test covers a bucket at zero.", "outgoing": "Test an empty bucket."})
	s.Until("the finding in the diff", func() bool { return s.Has("Test an empty bucket.") })
	s.Press("]t")
	s.Until("the finding's file", selected("bucket_test.go"))

	// ⌘⏎ from the diff: Submit review; from there, it posts.
	s.Press("<D-CR>")
	s.Until("Submit review", func() bool {
		return s.Showing(prui.PRView) && s.Has("AS THE AUTHOR WILL SEE IT", "Post: Request changes")
	})
	s.Press("<D-CR>")
	s.Until("the review on GitHub", func() bool { return len(hub.Reviews("acme/api", pr.Number)) == 1 })
	if r := hub.Reviews("acme/api", pr.Number)[0]; r.State != gh.ReviewChangesRequested {
		t.Errorf("posted %+v", r)
	}
}

// A file with no lines to read (an empty one, here) is read whole: R marks it and moves on, as with any other, and
// the diff says it's reviewed.
func TestAFileWithNoHunksIsReadWhole(t *testing.T) {
	s, _, _, _, id, _ := prReviewSceneWith(t, false, prFile{"bucket.go", "package ratelimit\n\nfunc Take() int { return 1 }\n"},
		prFile{"keep.go", ""})
	s.Until("the Brief", func() bool { return s.Showing(prui.PRView) && s.Has("Start reading") })
	s.Run("review.reading.start", nil)
	s.Until("the PR's diff", func() bool { return s.Showing(kit.DiffView) && s.Has("Take() int") })
	selected := func(path string) bool { n := s.FindRole(render.RoleButton, path); return n != nil && n.Selected }
	for range 3 {
		if selected("keep.go") {
			break
		}
		s.Press("]f")
		s.Frame()
	}
	s.Until("the empty file picked, its diff in", func() bool { return selected("keep.go") && s.Has("No changes.") })
	s.Press("R")
	s.UntilState("the empty file read", func(st core.State) bool {
		sess, _ := st.Session(id)
		se := sess.Snapshot()
		p, _ := review.PRProject(se)
		return se.ReviewOf(p.Name, "keep.go").Read()
	})
	s.Until("the diff says so", func() bool { return s.Has("reviewed") })
	for _, n := range s.Store().State().Notifications {
		if strings.Contains(n.Text, "no hunks") {
			t.Errorf("R on a file with no hunks said %q", n.Text)
		}
	}
}

// Every file read, the Brief's way on is Submit review, and the strip has it as the step the review is on.
func TestBriefGoesOnToSubmitOnceEveryFileIsRead(t *testing.T) {
	s, _, _, _, _, _ := prReviewScene(t, false)
	s.Until("the Brief", func() bool { return s.Showing(prui.PRView) && s.Has("Start reading") })
	s.Run("review.reading.start", nil)
	s.Until("the PR's diff", func() bool { return s.Showing(kit.DiffView) && s.Has("Take() int") })
	s.Run("diff.file.review", registry.Args{"path": "bucket.go", "reviewed": true})
	s.Until("every file read", func() bool { return s.Has("1/1 read") })
	s.Run("review.brief.open", nil)
	s.Until("Submit review, the Brief's way on", func() bool { return s.Showing(prui.PRView) && s.Has("Every file is read", "Submit review…") })
	s.Click(apptest.Centre(s.Within("Next step", "Submit review…").Bounds), 0)
	s.Until("Submit review", func() bool { return s.Has("AS THE AUTHOR WILL SEE IT") })
}

// What others said on the PR is its Conversation, in the navigator: each thread a click from its own tab. A comment
// headed by a review's badges reads with them as chips, not as their markdown.
func TestReviewConversationListsOthersThreads(t *testing.T) {
	s, _, hub, pr, id, _ := prReviewScene(t, false)
	s.Until("the Brief, nobody else heard from", func() bool { return s.Has("CONVERSATION", "Nobody else has said anything on the PR yet.") })
	hub.AddReviewComment("acme/api", pr.Number, gh.ReviewComment{User: "priya", Path: "bucket.go", Line: 3, Body: "Why 1?"})
	hub.AddReviewComment("acme/api", pr.Number, gh.ReviewComment{User: "sam", Path: "bucket.go", Line: 3,
		Body: "![security: high](https://img.shields.io/badge/security-high-EF6C00)\n\nCheck the key before **taking** one."})
	s.Run("review.threads.sync", registry.Args{"id": string(id)})
	s.Until("priya's thread in Conversation", func() bool { return s.Has("priya: Why 1?", "bucket.go:3") })
	s.Until("sam's with its badge as a chip", func() bool { return s.Has("sam:", "SECURITY: HIGH", "Check the key") })
	if text := s.Text(); strings.Contains(text, "img.shields.io") || strings.Contains(text, "**taking**") {
		t.Errorf("Conversation shows a comment's markdown:\n%s", text)
	}
	s.Click(apptest.Centre(s.Within("What others said on the PR", "priya: Why 1?").Bounds), 0)
	s.Until("the thread in its tab", func() bool { return s.Showing(kit.RequestView) && s.Has("Why 1?") })
}

// A repo the agent adds to read what the change reaches is listed under Files, read-only; a click shows its files.
func TestReviewFilesListTheReposTheAgentAdded(t *testing.T) {
	s, _, _, _, id, _ := prReviewScene(t, false)
	client := t.TempDir()
	if err := os.WriteFile(filepath.Join(client, "client.go"), []byte("package client\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "client.go"}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "start"}} {
		if out, err := exec.Command("git", append([]string{"-C", client}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	s.Until("the Brief", func() bool { return s.Showing(prui.PRView) && s.Has("FILES") })
	s.Run("session.repo.add", registry.Args{"id": string(id), "repo": client})
	name := filepath.Base(client)
	s.Until("the added repo under Files", func() bool { return s.Has(name, "read-only · what the change reaches") })
	s.Click(apptest.Centre(s.Node("Show "+name+"'s files").Bounds), 0)
	s.Until("its files in the navigator", func() bool { return s.Has("client.go") && s.Find("Back to the outline") != nil })
}

// The ticket a pull request names, here in its description, is on its Brief as its tracker has it.
func TestBriefShowsTheTicketThePRNames(t *testing.T) {
	s, _, hub, pr, id, _ := prReviewScene(t, false)
	s.Registry().Contribute(registry.TicketTracker{Name: "linear", Title: "Linear", Keys: regexp.MustCompile(`^ENG-\d+$`),
		Lookup: func(_ context.Context, key string) (registry.Ticket, error) {
			return registry.Ticket{Key: key, Title: "One integration's retries starve /search", State: "In Progress", Stage: registry.TicketStarted,
				PriorityLabel: "High", URL: "https://linear.app/acme/issue/" + key}, nil
		}})
	s.Until("the Brief", func() bool { return s.Showing(prui.PRView) && s.Has("Adds a token bucket") })
	if s.Has("TICKET") {
		t.Error("a ticket card for a PR that names none")
	}
	hub.EditPR("acme/api", pr.Number, func(p *gh.PR) { p.Body = "Adds a token bucket per API key.\n\nFixes ENG-2198." })
	s.Run("review.pr.fetch", registry.Args{"id": string(id)})
	s.Until("the ticket on the Brief", func() bool {
		return s.Has("TICKET", "ENG-2198", "One integration's retries starve /search", "IN PROGRESS", "linear · high · named in the description",
			"Open in Linear")
	})
}

// Fetching the pull request again keeps what its host said last on the Brief until it answers.
func TestFetchKeepsTheBriefWhileItReads(t *testing.T) {
	s, _, hub, pr, id, _ := prReviewScene(t, false)
	s.Until("the Brief", func() bool { return s.Showing(prui.PRView) && s.Has("Adds a token bucket") })
	hub.EditPR("acme/api", pr.Number, func(p *gh.PR) { p.Body = "Adds a leaky bucket per API key." })
	asked, release := hub.HoldNextPRRead(t)
	s.Run("review.pr.fetch", registry.Args{"id": string(id)})
	s.Midway(func() {
		s.Until("the PR read again", func() bool { return closed(asked) })
		if !s.Has("Adds a token bucket") || s.Has("for the pull request") {
			t.Errorf("the Brief lost what the host said last while it read again:\n%s", s.Text())
		}
	})
	release()
	s.Until("the new description", func() bool { return s.Has("Adds a leaky bucket") })
}

// A word that only looks like a ticket's key (GPT-4) is no ticket: a tracker that takes every key, as Linear's does,
// hasn't got it, so the Brief lists only the ticket it found, with no error, and its key opens it.
func TestBriefListsOnlyTicketsATrackerFinds(t *testing.T) {
	s, _, hub, pr, id, _ := prReviewScene(t, false)
	s.Registry().Contribute(registry.TicketTracker{Name: "linear", Title: "Linear", Keys: regexp.MustCompile(`^[A-Z][A-Z0-9]*-[0-9]+$`),
		Lookup: func(_ context.Context, key string) (registry.Ticket, error) {
			if key != "ENG-2231" {
				return registry.Ticket{}, fmt.Errorf("Entity not found: Issue - Could not find referenced Issue %s.", key)
			}
			return registry.Ticket{Key: key, Title: "Rate-limit search per API key", State: "In Progress", Stage: registry.TicketStarted,
				Description: "One key sends most of search's traffic."}, nil
		}})
	s.Until("the Brief", func() bool { return s.Showing(prui.PRView) && s.Has("Adds a token bucket") })
	hub.EditPR("acme/api", pr.Number, func(p *gh.PR) {
		p.Title = "Compare GPT-4 with the bucket"
		p.Body = "Adds a token bucket per API key, as GPT-4 suggested.\n\nFixes ENG-2231."
	})
	s.Run("review.pr.fetch", registry.Args{"id": string(id)})
	s.Until("the ticket on the Brief", func() bool { return s.Has("TICKET", "Rate-limit search per API key") })
	s.Quiet()
	card := s.TextIn("Tickets the PR names")
	if !strings.Contains(card, "ENG-2231") || strings.Contains(card, "GPT-4") {
		t.Errorf("the ticket card lists more than the ticket found:\n%s", card)
	}
	if text := s.Text(); strings.Contains(text, "Entity not found") {
		t.Errorf("a word no tracker has shows an error:\n%s", text)
	}
	s.Click(apptest.Centre(s.Within("Tickets the PR names", "ENG-2231").Bounds), 0)
	s.Quiet()
	if !s.Showing(kit.TicketView) {
		t.Fatal("the ticket's key didn't open its tab")
	}
	s.WantFrame("Rate-limit search per API key", "One key sends most of search's traffic.")
}

// A link to a pull request shows its card: its host, number, state and author, its title, size and branches.
func TestALinkToAPullRequestShowsItsCard(t *testing.T) {
	s, _, hub, pr, id, _ := prReviewScene(t, false)
	store := hub.AddPR("acme/api", gh.PR{Title: "Add a per-key bucket store", Author: "jsato", Head: "js/store", Base: "main"})
	hub.SetPRSize("acme/api", store.Number, ghtest.PRSize{Author: "jsato", Additions: 40, Deletions: 2, Files: []gh.PRFile{{Path: "store.go", Additions: 40}}})
	hub.EditPR("acme/api", pr.Number, func(p *gh.PR) { p.Body = "Adds a token bucket per API key, on [the store](" + store.URL + ")." })
	s.Run("review.pr.fetch", registry.Args{"id": string(id)})
	s.Until("the link in the description", func() bool { return s.Find("the store") != nil })
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: apptest.Centre(s.Node("the store").Bounds)})
	s.Frame()
	s.Advance(widget.LinkRest)
	s.Frame()
	s.Until("the pull request's card", func() bool {
		return s.Has(fmt.Sprintf("GITHUB · PR #%d · OPEN · JSATO", store.Number), "Add a per-key bucket store", "+40 −2 in 1 file · js/store → main")
	})
}
