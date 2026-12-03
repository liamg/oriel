package review_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/apptest/rig"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/app/review"
	"github.com/liamg/oriel/core"
	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/integ/github/ghtest"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui/layout"
)

// prReviewScene is the Reviews page's scene with the ratelimit PR's head pushed to a repo whose origin has it, and a
// review of it started with the fake agent: in front, its window opened on it, or in the background. push pushes
// bucket.go's next version to the PR and answers its head.
func prReviewScene(t *testing.T, background bool) (s *apptest.Scene, lw *rig.Host, hub *ghtest.Server, pr gh.PR, id core.SessionID, push func(string) string) {
	return prReviewSceneOf(t, background, firstBucket)
}

// firstBucket is bucket.go as the scene's PR first adds it.
const firstBucket = "package ratelimit\n\nfunc Take() int { return 1 }\n"

// prReviewSceneOf is prReviewScene with body bucket.go's first version.
func prReviewSceneOf(t *testing.T, background bool, body string) (s *apptest.Scene, lw *rig.Host, hub *ghtest.Server, pr gh.PR, id core.SessionID, push func(string) string) {
	return prReviewSceneWith(t, background, prFile{"bucket.go", body})
}

// prFile is a file a scene's PR adds: its path in the repo, and what it holds.
type prFile struct{ path, body string }

// prReviewSceneWith is prReviewScene on a PR adding files; push changes bucket.go's.
func prReviewSceneWith(t *testing.T, background bool, files ...prFile) (s *apptest.Scene, lw *rig.Host, hub *ghtest.Server, pr gh.PR, id core.SessionID, push func(string) string) {
	s, lw, hub, pr, push = prSceneWith(t, files...)
	return s, lw, hub, pr, startReview(t, s, lw, pr, background), push
}

// prSceneWith is the scene's PR adding files, pushed, with no review started on it yet.
func prSceneWith(t *testing.T, files ...prFile) (s *apptest.Scene, lw *rig.Host, hub *ghtest.Server, pr gh.PR, push func(string) string) {
	s, lw, hub, prs := reviewScene(t)
	pr = prs["ratelimit"]
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", lw.Repo}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	push = func(body string) string {
		t.Helper()
		var changed []gh.PRFile
		adds := 0
		git("checkout", "-q", "-B", "mk/search-ratelimit")
		for i, f := range files {
			if f.path == "bucket.go" && body != "" {
				files[i].body, f.body = body, body
			}
			p := filepath.Join(lw.Repo, filepath.FromSlash(f.path))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(f.body), 0o644); err != nil {
				t.Fatal(err)
			}
			git("add", f.path)
			n := strings.Count(f.body, "\n")
			changed, adds = append(changed, gh.PRFile{Path: f.path, Additions: n}), adds+n
		}
		git("-c", "user.name=mkhan", "-c", "user.email=mk@acme.dev", "commit", "-q", "-m", "bucket")
		head := git("rev-parse", "HEAD")
		git("checkout", "-q", "-")
		git("update-ref", fmt.Sprintf("refs/pull/%d/head", pr.Number), head)
		hub.SetPRSize("acme/api", pr.Number, ghtest.PRSize{Author: "mkhan", HeadSHA: head, Additions: adds, Files: changed})
		return head
	}
	git("remote", "add", "origin", lw.Repo)
	push("")
	var lines []string
	for _, f := range files {
		for n := range strings.Count(f.body, "\n") {
			lines = append(lines, fmt.Sprintf("%s:%d", f.path, n+1))
		}
	}
	hub.DiffLines("acme/api", pr.Number, lines...)
	return s, lw, hub, pr, push
}

// startReview starts a review session on pr, in front or behind, and waits for it.
func startReview(t *testing.T, s *apptest.Scene, lw *rig.Host, pr gh.PR, background bool) (id core.SessionID) {
	done := make(chan error, 1)
	go func() {
		var err error
		ses, _ := registry.SessionsOf(s.Registry())
		id, err = ses.Start(context.Background(), registry.Args{"kind": string(core.KindReview), "pr": pr.URL,
			"repos": []string{lw.Repo}, "provider": "fake", "background": background})
		done <- err
	}()
	s.Until("the review session", func() bool {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
			return true
		default:
			return false
		}
	})
	if !background {
		s.UntilState("the review in front", func(st core.State) bool { return st.Focus == id })
		s.Until("the window on the review", s.Reopen)
	}
	return id
}

// A review session is a request in Requests, and has its own tab in place of Raise PR's checklist; it
// opens on the Explorer's Changed and its tab, where the review's comments and the user's own are triaged (with keys,
// or on their cards in the diff), reworded by hand or by the agent, summed up by the agent, previewed and posted with
// severity badges. The posted comments come back as GitHub threads; resolving one resolves it on GitHub; the author's
// reply is a notice; a push brings a re-review; a merged PR says so; and gc in a review is a comment for the author.
func TestReviewSessionPRTab(t *testing.T) {
	s, lw, hub, pr, id, push := prReviewScene(t, false)
	sess, _ := s.Store().State().Session(id)
	se := sess.Snapshot()
	ref := fmt.Sprintf("api#%d", pr.Number)
	if se.Name != ref || len(se.Threads) != 1 || se.Threads[0].Title != "Review "+ref ||
		!strings.Contains(se.Threads[0].Comments[0].Body, "mk/search-ratelimit into main") {
		t.Fatalf("the review's name %q and request %+v", se.Name, se.Threads)
	}
	// A review has the navigator's Outline, Search and Workspace, and none of what changes code.
	for _, tool := range uireg.NavTools(s.Registry(), se) {
		if tool.Name != "search" && tool.Name != "workspace" {
			t.Errorf("%s is a tool in a review", tool.Name)
		}
	}

	// It opens on its Brief, read top to bottom: what the PR is, in its author's words, then what the agent made of it,
	// and Start reading. Not on the diff, nor Requests (a section of the navigator, beside it); the navigator has the
	// PR's files in reading order, none read.
	inLayout := func(id string) bool {
		return slices.ContainsFunc(s.Host().Layout().Visible(), func(v layout.ViewRef) bool { return v.ID == id })
	}
	s.Until("the Brief", func() bool {
		return s.Showing(prui.PRView) && !s.Showing(kit.DiffView) && !inLayout(kit.RequestsView) && s.Has("Adds a token bucket", "Start reading", "0/1 read")
	})
	desc, _ := s.TextStart("Adds a token bucket")
	if next := s.Within("Next step", "Start reading").Bounds; desc.Y >= next.Min.Y {
		t.Errorf("the description (y %v) isn't above Start reading (y %v)", desc.Y, next.Min.Y)
	}
	s.ClickText("Start reading")
	s.Until("the PR's diff", func() bool { return s.Showing(kit.DiffView) && s.Has("Take() int") })
	s.Run("review.send.open", nil)
	a := lw.Fake.WaitStarted(t)
	for a.Spec.Pack.Name != "review" {
		a = lw.Fake.WaitStarted(t)
	}
	a.Call(t, "comment", map[string]any{"file": "bucket.go", "line": 3, "severity": "high", "category": "correctness", "body": "Take ignores n: checked every caller.", "outgoing": "Takes one whatever the cost."})
	a.Call(t, "comment", map[string]any{"file": "bucket.go", "line": 1, "severity": "nit", "category": "style", "body": "The name says nothing of rate limits.", "outgoing": "Name the package for what it limits."})
	s.Run("request.comment", registry.Args{"file": "bucket.go", "line": 2, "body": "Say why it's 1.", "outgoing": true})
	s.Until("Submit review, with the comments", func() bool {
		return s.Has("KEPT · 2 of 3 comments", "Takes one whatever", "0 of 3 findings triaged", "is still the PR's head", "AS THE AUTHOR WILL SEE IT")
	})
	s.WantFrame("CORRECTNESS: HIGH", "STYLE: NIT") // each comment's chip says its kind with its severity
	thread := func(st core.State, body string) core.Thread {
		sess, _ := st.Session(id)
		for _, th := range sess.Snapshot().Threads {
			if len(th.Comments) > 0 && (th.Comments[0].Body == body || th.Comments[0].Outgoing == body) {
				return th
			}
		}
		return core.Thread{}
	}
	pick := func(body string) core.ReviewPick {
		st := s.Store().State()
		sess, _ := st.Session(id)
		if r := review.ReviewDraft(sess.Snapshot()); r != nil {
			return r.Picks[string(thread(st, body).ID)]
		}
		return core.ReviewPick{}
	}
	if th := thread(s.Store().State(), "Say why it's 1."); !th.Outgoing || th.WaitsOnAgent() {
		t.Fatalf("the user's comment for the author went to the agent: %+v", th)
	}

	// Triage with keys: a click selects a row, 2 rates it, y keeps it, e edits its words; a click on a row's place shows it.
	s.Click(apptest.Centre(s.Node("Select bucket.go:1").Bounds), 0)
	s.WantFrame("j k", "keep", "drop", "severity", "reword", "show in diff")
	if m := s.KeyModes()[0]; m != review.PRReviewKeyMode {
		t.Fatalf("the selected comment takes keys in %q", m)
	}
	s.Press("2")
	s.Press("y") // and on to the next undecided
	s.UntilState("the nit kept and rated high, in the session", func(core.State) bool {
		p := pick("Name the package for what it limits.")
		return p.State == core.PickKeep && p.Severity == "high"
	})
	s.Click(apptest.Centre(s.Node("Select bucket.go:1").Bounds), 0)
	s.Press("e")
	s.Until("its words open to edit", func() bool { return strings.Contains(s.Text(), "The reviewer's words") })
	s.TypeInto("What the author gets", " Ratelimit, say.")
	s.ClickText("Save")
	s.UntilState("the words the author gets", func(core.State) bool {
		return pick("Name the package for what it limits.").Body == "Name the package for what it limits. Ratelimit, say."
	})
	s.Click(apptest.Centre(s.Within("Your review", "Show bucket.go:3").Bounds), 0)
	s.Until("the comment's line in the diff", func() bool { return strings.Contains(s.Text(), "hunks reviewed") })

	// In the diff, each comment's card says where it stands in the review, and drops (or keeps) it there; it's already
	// at its code, so it has no jump to it.
	s.WantFrame("YOUR REVIEW", "In the review ↗")
	if strings.Contains(s.Text(), "Jump to code") {
		t.Error("a comment's card in the diff offers to jump to its code")
	}
	s.ClickText("Drop")
	var dropped core.Thread
	s.UntilState("a comment dropped from its card, its thread resolved", func(st core.State) bool {
		sess, _ := st.Session(id)
		se := sess.Snapshot()
		for k, p := range review.ReviewDraft(se).Picks {
			if th, ok := se.Thread(core.ThreadID(k)); ok && p.State == core.PickDrop && th.Status == core.ThreadResolved {
				dropped = th
				return true
			}
		}
		return false
	})
	s.Run("review.pr.pick", registry.Args{"item": string(dropped.ID), "state": core.PickKeep})
	s.UntilState("kept again, its thread open", func(st core.State) bool {
		th := thread(st, dropped.Comments[0].Body)
		return th.Open() && pick(dropped.Comments[0].Body).State == core.PickKeep
	})

	// In Requests, a comment's card jumps to its code.
	s.Run("request.open", registry.Args{"thread": string(dropped.ID)})
	s.Until("the comment in Requests", func() bool { return strings.Contains(s.Text(), "anchored · follows edits") })
	s.ClickText("Jump to code")
	s.Until("its line in the diff", func() bool {
		return !strings.Contains(s.Text(), "anchored · follows edits") && strings.Contains(s.Text(), "hunks reviewed")
	})

	// The strip's steps go to the tab's Brief, and on to Submit review.
	s.Click(apptest.Centre(s.Within("Steps", "Brief").Bounds), 0)
	s.Until("the Brief, from the strip", func() bool { return s.Showing(prui.PRView) && s.Has("Start reading") })
	s.Click(apptest.Centre(s.Within("Steps", "Submit review").Bounds), 0)
	s.Until("Submit review, from the strip", func() bool { return s.Showing(prui.PRView) && s.Has("AS THE AUTHOR WILL SEE IT") })

	// The agent rewords the high one, and its rewording is used.
	high := thread(s.Store().State(), "Takes one whatever the cost.")
	reworking := func() bool { return strings.Contains(s.Text(), "The agent is rewording it") }
	s.Submits("the rework ask", func() { s.Run("review.pr.rework", registry.Args{"item": string(high.ID), "how": "friendlier"}) },
		func() bool { return !reworking() },
		func() bool { return pick("Takes one whatever the cost.").Rework != "" })
	s.UntilState("the agent asked to reword it, in its thread", func(st core.State) bool {
		c, ok := thread(st, "Takes one whatever the cost.").Last()
		return ok && c.Author == core.AuthorYou && strings.Contains(c.Body, "rework request") && strings.Contains(c.Body, "> Takes one whatever the cost.")
	})
	a.Emit(agent.TurnEnd{})
	s.UntilState("the rework asked of the agent", func(st core.State) bool { return len(thread(st, "Takes one whatever the cost.").Undelivered()) == 0 })
	a.Call(t, "reply", map[string]any{"thread": string(high.ID), "body": "Friendlier: it asks now.", "outgoing": "Could Take charge the request's cost rather than 1?"})
	s.Until("the rewording", func() bool { return strings.Contains(s.Text(), "THE AGENT'S REWORDING") })
	s.ClickText("Use it")
	s.UntilState("the rewording used", func(core.State) bool {
		return pick("Takes one whatever the cost.").Body == "Could Take charge the request's cost rather than 1?"
	})

	// The agent drafts the summary into the box.
	drafting := func() bool { return strings.Contains(s.Text(), "The agent is drafting it") }
	s.Submits("the summary ask", func() { s.ClickText("Draft summary") }, func() bool { return !drafting() },
		func() bool {
			sess, _ := s.Store().State().Session(id)
			return slices.ContainsFunc(sess.Snapshot().Threads, func(th core.Thread) bool { return th.Title == "Draft the review summary" })
		})
	var ask core.Thread
	s.UntilState("the summary asked for", func(st core.State) bool {
		sess, _ := st.Session(id)
		for _, th := range sess.Snapshot().Threads {
			if th.Title == "Draft the review summary" {
				ask = th
				return true
			}
		}
		return false
	})
	a.Emit(agent.TurnEnd{})
	s.UntilState("the summary asked of the agent", func(st core.State) bool {
		sess, _ := st.Session(id)
		th, _ := sess.Snapshot().Thread(ask.ID)
		return len(th.Undelivered()) == 0
	})
	a.Call(t, "reply", map[string]any{"thread": string(ask.ID), "outgoing": "the cost isn't charged yet; the rest is optional."})
	s.Until("the summary in the box", func() bool { return strings.Contains(s.Text(), "the cost isn't charged yet") })

	// The agent's done; Request changes, the suggested verdict, previews the review, and Post sends it.
	a.Call(t, "reply", map[string]any{"thread": string(se.Threads[0].ID), "body": "Looks fine bar the cost.", "no_outgoing": true})
	s.Until("the review done", func() bool {
		for _, n := range s.Store().State().Notifications {
			if n.Title == "Review done" && strings.Contains(n.Text, "3 comments to triage") {
				return true
			}
		}
		return false
	})
	s.Run("notice.dismiss", registry.Args{"id": "review.pr.done." + string(id)})
	s.Until("Request changes picked, what's kept calling for it", func() bool { return strings.Contains(s.Text(), "Post: Request changes") })
	badge, styleBadge := "![correctness: high](https://img.shields.io/badge/correctness-high-EF6C00)\n\n", "![style: high](https://img.shields.io/badge/style-high-EF6C00)\n\n"
	s.WantFrame("Could Take charge the request's cost rather than 1?", "Say why it's 1.") // as the author will see them
	s.ClickText("Post: Request changes")
	s.Until("the review on GitHub", func() bool { return len(hub.Reviews("acme/api", pr.Number)) == 1 })
	rs, cs := hub.Reviews("acme/api", pr.Number), hub.ReviewComments("acme/api", pr.Number)
	bodies := map[string]bool{}
	for _, c := range cs {
		bodies[c.Body] = true
	}
	if rs[0].State != gh.ReviewChangesRequested || rs[0].Body != "the cost isn't charged yet; the rest is optional." || len(cs) != 3 ||
		!bodies[badge+"Could Take charge the request's cost rather than 1?"] || !bodies[styleBadge+"Name the package for what it limits. Ratelimit, say."] ||
		!bodies["Say why it's 1."] {
		t.Fatalf("posted %+v with %+v", rs, cs)
	}

	// The posted comments come back as GitHub's threads, and resolving one in Oriel resolves it there.
	s.UntilState("the posted comments linked", func(st core.State) bool {
		th := thread(st, "Takes one whatever the cost.")
		return th.Hosted != nil && th.Hosted.Host == "github" && th.Hosted.Key != ""
	})
	s.Until("the sent card", func() bool {
		return strings.Contains(s.Text(), "SENT  3") && strings.Contains(s.Text(), "WAITING ON AUTHOR")
	})
	high = thread(s.Store().State(), "Takes one whatever the cost.")
	s.Run("request.resolve", registry.Args{"id": string(id), "thread": string(high.ID)})
	root, _ := strconv.ParseInt(high.Hosted.Key, 10, 64)
	s.Until("resolved on GitHub", func() bool { return hub.Resolved(root) })

	// The author's reply on GitHub is a notice.
	nit := thread(s.Store().State(), "Name the package for what it limits.")
	nitRoot, _ := strconv.ParseInt(nit.Hosted.Key, 10, 64)
	hub.AddReviewComment("acme/api", pr.Number, gh.ReviewComment{User: "mkhan", InReplyTo: nitRoot, Body: "Renamed it to ratelimit."})
	s.Run("review.threads.sync", registry.Args{"id": string(id)})
	s.Until("the author's reply, told", func() bool {
		for _, n := range s.Store().State().Notifications {
			if n.Title == "mkhan replied" && strings.Contains(n.Text, "Renamed it to ratelimit.") {
				return true
			}
		}
		return false
	})

	// A push is seen by the next sync: the checkout moves to it, and the agent's asked to review it.
	head := push("package ratelimit\n\nfunc Take(cost int) int { return cost }\n")
	s.Run("review.threads.sync", registry.Args{"id": string(id)})
	s.UntilState("the re-review asked", func(st core.State) bool {
		sess, _ := st.Session(id)
		se := sess.Snapshot()
		if p, _ := review.PRProject(se); p.Commit != head {
			return false
		}
		for _, th := range se.Threads {
			if th.Title == "Review the new commits" && strings.Contains(th.Comments[0].Body, "waiting on author") {
				return true
			}
		}
		return false
	})

	// Once the PR is merged, the tab says so and offers to archive the review; nothing more can be posted.
	hub.Merge("acme/api", pr.Number)
	s.Run("review.threads.sync", registry.Args{"id": string(id)})
	s.Run("ship.pr.open", nil)
	s.Until("the merged PR", func() bool { return s.Has("This pull request was merged", "Archive this review") })
	s.Run("review.send.open", registry.Args{"id": string(id)})
	s.Until("nothing to post to", func() bool { return s.Has("It's no longer open") })

	// gc on a line of a review is a comment for the author, and asking the agent is a click (or ga) away.
	sess, _ = s.Store().State().Session(id)
	file := filepath.Join(sess.Snapshot().Projects[0].Dir, "bucket.go")
	s.Run("editor.open", registry.Args{"path": file})
	s.Run("thread.new", registry.Args{"file": file, "line": 2})
	s.Until("the composer, for the author", func() bool { return strings.Contains(s.Text(), "Comment for the author") })
	s.ClickText("Ask the agent")
	s.Until("the composer, asking the agent", func() bool { return strings.Contains(s.Text(), "New thread") })
}

// A review session leaves its PR alone: no reaction goes on it unless review.start_reaction names one.
func TestReviewSessionLeavesNoReactionByDefault(t *testing.T) {
	s, _, hub, pr, _, _ := prReviewScene(t, true)
	s.Quiet()
	if got := hub.PRReactions("acme/api", pr.Number); len(got) != 0 {
		t.Errorf("the PR's reactions %v, want none", got)
	}
}

// With review.start_reaction set to 👀, a review session reacts to its PR as it starts, so the author sees it's being
// read.
func TestReviewSessionReactsToItsPR(t *testing.T) {
	s, hub, pr, _ := reactingReviewScene(t, true)
	s.Until("👀 on the PR", func() bool { return hub.PRReactions("acme/api", pr.Number)["eyes"] == 1 })
}

// Once the review is sent, the 👀 is taken back: the review says it was read. Somebody else's 👀 stays.
func TestSendingTheReviewTakesTheReactionBack(t *testing.T) {
	s, hub, pr, id := reactingReviewScene(t, false)
	s.Until("👀 on the PR", func() bool { return hub.PRReactions("acme/api", pr.Number)["eyes"] == 1 })
	hub.SetPRReactions("acme/api", pr.Number, gh.Reactions{"eyes": 2}) // and now somebody else's too
	s.Run("ship.pr.open", nil)
	s.Until("the Brief", func() bool { return s.Has("Start reading") })
	s.Run("review.pr.preview", registry.Args{"id": string(id), "verdict": "approve"})
	s.Until("Send, on an approval", func() bool { return s.Has("Post: Approve") })
	s.ClickText("Post: Approve")
	s.Until("the approval on GitHub", func() bool { return len(hub.Reviews("acme/api", pr.Number)) == 1 })
	s.Until("the user's 👀 taken back", func() bool { return hub.PRReactions("acme/api", pr.Number)["eyes"] == 1 })
}

// reactingReviewScene is prReviewScene with review.start_reaction set to 👀 before the review starts.
func reactingReviewScene(t *testing.T, background bool) (*apptest.Scene, *ghtest.Server, gh.PR, core.SessionID) {
	s, lw, hub, pr, _ := prSceneWith(t, prFile{"bucket.go", firstBucket})
	if err := s.Registry().Options().Set("review.start_reaction", registry.LayerUser, registry.At{}, "👀"); err != nil {
		t.Fatal(err)
	}
	return s, hub, pr, startReview(t, s, lw, pr, background)
}

// A review the assistant started behind the one in front opens as one started in front does, the first time it's
// brought to the front: on its Brief, the navigator on its files.
func TestReviewStartedBehindOpensWhenShown(t *testing.T) {
	s, _, _, _, id, _ := prReviewScene(t, true)
	if s.Store().State().Focus == id {
		t.Fatal("a review started in the background came to the front")
	}
	s.Run("session.open", registry.Args{"id": string(id)})
	s.Until("the window on the review", s.Reopen)
	s.Until("its Brief, the navigator on its files", func() bool {
		return s.Showing(prui.PRView) && s.Has("Start reading", "FILES", "0/1 read")
	})
}

// With nothing kept the summary starts as LGTM, on an approval; picking anything else asks first.
func TestLGTMOnAReviewThatIsntAnApprovalAsks(t *testing.T) {
	s, lw, _, _, id, _ := prReviewScene(t, false)
	a := lw.Fake.WaitStarted(t)
	for a.Spec.Pack.Name != "review" {
		a = lw.Fake.WaitStarted(t)
	}
	s.Until("the Brief", func() bool { return s.Showing(prui.PRView) && s.Has("Start reading") })
	s.Run("review.send.open", registry.Args{"id": string(id)})
	s.Until("Send, its summary LGTM, on an approval", func() bool { return s.Has("YOUR REVIEW", "LGTM", "Post: Approve") })
	if s.Has("Are you sure?") {
		t.Error("an approval's LGTM asked")
	}
	s.Click(apptest.Centre(s.Within("Your verdict", "Comment").Bounds), 0)
	s.Until("the question", func() bool {
		return s.Has("Are you sure? The summary says LGTM, but this isn't an approval.", "Post anyway")
	})
	s.Click(apptest.Centre(s.Within("Your verdict", "Approve").Bounds), 0)
	s.Until("an approval again, which doesn't ask", func() bool { return s.Has("Post: Approve") && !s.Has("Are you sure?") })
}

// A review comes back as it was left after another session's been in front: its navigator as it was, and its
// opening views not opened again.
func TestReviewComesBackAsLeft(t *testing.T) {
	s, lw, _, _, id, _ := prReviewScene(t, false)
	s.Until("its Brief", func() bool { return s.Showing(prui.PRView) && s.Has("Start reading", "FILES") })
	s.ClickText("Start reading")
	s.Until("the PR's diff", func() bool { return s.Showing(kit.DiffView) })
	s.Run("view.close", registry.Args{"id": kit.DiffView})
	s.Run("view.close", registry.Args{"id": prui.PRView})
	s.Until("the main area empty", func() bool { return !s.Showing(kit.DiffView) && !s.Showing(prui.PRView) })

	s.Run("session.dir.open", registry.Args{"dir": lw.Repo})
	s.Until("the window on the repo", s.Reopen)
	s.Run("session.open", registry.Args{"id": string(id)})
	s.Until("its navigator, on its files and findings", func() bool {
		s.Reopen()
		return s.Has("FILES", "FINDINGS", "bucket.go")
	})
	if s.Showing(kit.DiffView) || s.Showing(prui.PRView) {
		t.Error("the review's opening views opened again")
	}
}

// ⌘G (or Suggest a change) in a comment for the author adds a suggestion block holding the commented line, to edit into
// the change; it's sent in the comment as GitHub reads it.
func TestCommentForTheAuthorSuggestsAChange(t *testing.T) {
	s, _, _, _, id, _ := prReviewScene(t, false)
	sess, _ := s.Store().State().Session(id)
	file := filepath.Join(sess.Snapshot().Projects[0].Dir, "bucket.go")
	s.Run("editor.open", registry.Args{"path": file})
	s.Run("thread.new", registry.Args{"file": file, "line": 3})
	s.Until("the composer, for the author, offering a suggestion", func() bool { return s.Has("Comment for the author", "Suggest a change") })
	s.Press("<D-g>")
	s.Until("the suggestion in the field", func() bool { return s.Has("```suggestion", "func Take() int { return 1 }") })
	s.Press("<CR>")
	want := "```suggestion\nfunc Take() int { return 1 }\n```"
	s.UntilState("the comment, with its suggestion", func(st core.State) bool {
		sess, _ := st.Session(id)
		for _, th := range sess.Snapshot().Threads {
			for _, c := range th.Comments {
				if strings.Contains(c.Body, want) {
					return true
				}
			}
		}
		return false
	})
}

// Undo (⌘Z on macOS, Ctrl+Z elsewhere) takes a suggestion back out of the comment, keeping what was typed before it.
func TestCommentForTheAuthorUndoesASuggestion(t *testing.T) {
	undo := "<C-z>"
	if runtime.GOOS == "darwin" {
		undo = "<D-z>"
	}
	s, _, _, _, id, _ := prReviewScene(t, false)
	sess, _ := s.Store().State().Session(id)
	file := filepath.Join(sess.Snapshot().Projects[0].Dir, "bucket.go")
	s.Run("editor.open", registry.Args{"path": file})
	s.Run("thread.new", registry.Args{"file": file, "line": 3})
	s.Until("the composer, for the author", func() bool { return s.Has("Comment for the author", "Suggest a change") })
	s.TypeText("Return two")
	s.Until("the typing", func() bool { return s.Has("Return two") })
	s.Press("<D-g>")
	s.Until("the suggestion in the field", func() bool { return s.Has("```suggestion") })
	s.Press(undo)
	s.Until("the suggestion gone, the typing kept", func() bool { return s.Has("Return two") && !s.Has("```suggestion") })
}

// The composer's buttons sit under its field, as GitHub's do: Suggest a change at the left, Cancel and Comment at
// the right, each doing what its key does.
func TestCommentForTheAuthorButtons(t *testing.T) {
	const suggest, cancel, send = "Suggest a change ⌘G", "Cancel esc", "Comment ⏎" // a button is named by its label and key
	s, _, _, _, id, _ := prReviewScene(t, false)
	sess, _ := s.Store().State().Session(id)
	file := filepath.Join(sess.Snapshot().Projects[0].Dir, "bucket.go")
	s.Run("editor.open", registry.Args{"path": file})
	s.Run("thread.new", registry.Args{"file": file, "line": 3})
	s.Until("the composer's buttons", func() bool { return s.FindRole(render.RoleButton, send) != nil })
	field := s.NodeRole(render.RoleTextBox, "Comment for the author").Bounds
	for _, b := range []string{suggest, cancel, send} {
		if r := s.NodeRole(render.RoleButton, b).Bounds; r.Min.Y < field.Max.Y {
			t.Errorf("%s at %v, not under the field at %v", b, r, field)
		}
	}
	if s.NodeRole(render.RoleButton, suggest).Bounds.Min.X > s.NodeRole(render.RoleButton, cancel).Bounds.Min.X {
		t.Error("Suggest a change is right of Cancel")
	}
	s.ClickNode(suggest)
	s.Until("the suggestion in the field", func() bool { return s.Has("```suggestion", "func Take() int { return 1 }") })
	s.ClickNode(send)
	s.UntilState("the comment sent", func(st core.State) bool {
		sess, _ := st.Session(id)
		for _, th := range sess.Snapshot().Threads {
			for _, c := range th.Comments {
				if strings.Contains(c.Body, "```suggestion") {
					return true
				}
			}
		}
		return false
	})
	s.Until("the composer gone", func() bool { return s.FindRole(render.RoleButton, send) == nil })

	s.Run("thread.new", registry.Args{"file": file, "line": 3})
	s.Until("a new composer", func() bool { return s.FindRole(render.RoleButton, cancel) != nil })
	s.ClickNode(cancel)
	s.Until("the composer dropped", func() bool { return s.FindRole(render.RoleButton, cancel) == nil })
}

// Once Post is pressed, Submit review says it's being submitted, with a spinner, until the code host answers: Post is
// off meanwhile, so the review can't go twice. Then it's the Brief, with the review sent on it at once.
func TestSubmittingAReviewSaysSo(t *testing.T) {
	s, _, hub, pr, id, _ := prReviewScene(t, false)
	s.Until("the Brief", func() bool { return s.Showing(prui.PRView) && s.Has("Start reading") })
	s.Run("review.send.open", registry.Args{"id": string(id)})
	s.Until("Submit review", func() bool { return s.Has("AS THE AUTHOR WILL SEE IT", "Post: Approve") })
	release := hub.HoldReviews(t)
	s.ClickOn("Post: Approve ⌘↵")
	s.Midway(func() {
		s.Until("it says it's submitting", func() bool {
			return s.Has("Submitting your review", "Submitting…") && !s.Has("AS THE AUTHOR WILL SEE IT")
		})
		if n := s.FindRole(render.RoleButton, "Submitting… ⌘↵"); n == nil || !n.Disabled {
			t.Error("Post can be pressed again while the review goes")
		}
	})
	// Posted, it's back on the Brief, which says so at once: the review sent, and where that leaves the PR, before its
	// host has been read again.
	reread := hub.HoldPRReads(t)
	release()
	s.Midway(func() {
		s.Until("the Brief, the review on it, before GitHub's read again", func() bool {
			return s.Has("Brief · ", "SENT") && s.Find("Pull request: Approved") != nil && !s.Has("Submitting your review", "AS THE AUTHOR WILL SEE IT")
		})
	})
	reread()
	s.Until("the review on GitHub", func() bool { return len(hub.Reviews("acme/api", pr.Number)) == 1 })
	if n := len(hub.Reviews("acme/api", pr.Number)); n != 1 {
		t.Errorf("%d reviews posted, want the one", n)
	}
	// Gone in at the PR's commit, the review's way on is to read again, never to start reading, however often its
	// diff is looked at again.
	for range 2 {
		s.Until("Read again, the Brief's way on", func() bool {
			return s.Showing(prui.PRView) && s.Has("Read again", "Your review went in") && !s.Has("Start reading")
		})
		s.Run("review.reading.start", nil)
		s.Until("the PR's diff", func() bool { return s.Showing(kit.DiffView) })
		s.Run("review.brief.open", nil)
	}
}
