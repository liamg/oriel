package ship_test

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/core"
	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/render"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/ship"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/ui/layout"
)

// The `pr` tab once the branch has a PR is its overview, read-only, named for it (`PR #790 · admin-ui`, the view's
// own title). Raising a PR from the tab lands on its overview. Edit PR (`ship.pr.open {project, edit: true}`) is the
// form, EDIT PR #790, with Cancel and Update PR: Cancel (`edit: false`) drops what was typed and Update goes back once
// the code host has it, both to the overview. The PR's link opens in the browser (`ship.browse`), and Copy link
// (`ship.link.copy`) puts it on the system clipboard.
func TestPRTabLandsOnTheOverview(t *testing.T) {
	s, _, hub, se, _ := shipScene(t)
	x := shipOf(s)
	writeFiles(t, shipDir(se, "search-api"), map[string]string{"x.go": "package x\n"})
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "the file", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return len(sh.Files) == 1 })
	s.Run("ship.commit", registry.Args{"project": "search-api", "message": "feat: x"})
	shipSettle(s, t, "the commit", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.Commits == 1 })

	s.Run("ship.pr.open", registry.Args{"project": "search-api"})
	s.Until("the Raise PR tab", func() bool { return strings.Contains(s.Text(), "RAISE PR") })
	s.WantFrame("Raise PR · search-api")
	s.ClickOn("Push + raise PR")
	shipSettle(s, t, "the overview", func() bool {
		sh, _ := x.ShipOf(se.ID, "search-api")
		return sh.PR != nil && strings.Contains(s.Text(), "Copy link")
	})
	prs := hub.PRs("acme/search-api")
	if len(prs) != 1 {
		t.Fatalf("the PRs on GitHub: %+v", prs)
	}
	pr := prs[0]
	num := fmt.Sprintf("PR #%d", pr.Number)
	s.WantFrame(num, num+" · search-api", "Open", "feat: x", pr.URL, "Copy link", "Edit PR", "CHECKS · NONE YET", "DESCRIPTION",
		"REVIEW", "BEFORE THIS SHIPS")
	if f := s.Text(); strings.Contains(f, "Update PR") || strings.Contains(f, "RAISE PR") {
		t.Errorf("the tab is still the form:\n%s", f)
	}
	if n := countRefs(s, prui.PRView); n != 1 {
		t.Errorf("%d PR tabs open", n)
	}
	s.Lint("the PR overview")

	s.ClickOn("Copy link")
	if s.Desktop.Text != pr.URL {
		t.Errorf("the clipboard has %q, not the PR's link", s.Desktop.Text)
	}
	s.ClickOn(pr.URL)
	if !slices.Contains(s.Desktop.Opened, pr.URL) {
		t.Errorf("the link opened %v", s.Desktop.Opened)
	}

	// Edit PR is the form; Cancel goes back with nothing sent.
	s.ClickOn("Edit PR")
	s.Frame()
	s.WantFrame(fmt.Sprintf("EDIT PR #%d", pr.Number), "Update PR", "Cancel")
	if v := s.Node("Title").Value; v != "feat: x" {
		t.Errorf("the title field has %q", v)
	}
	s.TypeInto("Title", " (typed)")
	s.ClickOn("Cancel")
	s.Frame()
	s.WantFrame("Copy link", "Edit PR")
	if strings.Contains(s.Text(), "Update PR") {
		t.Error("Cancel left the form up")
	}
	if got := hub.PRs("acme/search-api")[0].Title; got != "feat: x" {
		t.Errorf("Cancel changed the PR: %q", got)
	}

	// Again, and Update PR: back to the overview once GitHub has it.
	s.ClickOn("Edit PR")
	s.Frame()
	if v := s.Node("Title").Value; v != "feat: x" {
		t.Errorf("after Cancel the title field has %q", v)
	}
	s.TypeInto("Title", "!")
	s.ClickOn("Update PR")
	shipSettle(s, t, "the update", func() bool {
		sh, _ := x.ShipOf(se.ID, "search-api")
		return hub.PRs("acme/search-api")[0].Title == "feat: x!" && sh.PR != nil && sh.PR.Title == "feat: x!"
	})
	s.WantFrame("feat: x!", "Copy link", "Edit PR")
	if strings.Contains(s.Text(), "Update PR") {
		t.Error("Update PR left the form up")
	}

	// The Ship page's Edit PR opens the form; the dock's View PR the overview.
	s.Run("ship.pr.open", registry.Args{"project": "search-api", "edit": true})
	s.Frame()
	s.WantFrame("Update PR", "Cancel")
	s.Run("ship.pr.open", registry.Args{"project": "search-api", "edit": false})
	s.Frame()
	s.WantFrame("Copy link")
	s.Run("navigator.tool.open", registry.Args{"name": "pull-request"})
	s.Frame()
	s.WantFrame("View PR")
}

func countRefs(s *apptest.Scene, id string) int {
	n := 0
	for _, v := range s.Host().Layout().Visible() {
		if v.ID == id {
			n++
		}
	}
	return n
}

// The PR tab's overview: CHECKS, each with its state and time; DESCRIPTION, the PR's body as markdown; and REVIEW, the
// PR's review threads and conversation as they're mirrored into the session's threads (`HostThread`), each with its
// place, the reviewer and where they stand, its comments as markdown and Open (`request.open`).
func TestPROverviewSnapshot(t *testing.T) {
	s, se := shipSession(t)
	s.Run("ship.open", nil)
	s.SettleGit()
	s.Run("view.close", registry.Args{"id": prui.ShipView})
	x := shipOf(s)
	x.Fixture(se.ID, false, func(ships []ship.Read) []ship.Read {
		web := &ships[1]
		web.PR.URL = "https://github.com/acme/web-dashboard/pull/812"
		web.PR.Reviewers = []string{"mchen"}
		web.PR.Body = "## What\n\nThe search page backs off when the API answers 429, for as long as `Retry-After` says.\n\n" +
			"## Why\n\nENG-2231: the retries were hammering the API.\n\n- unit tests for the backoff\n- e2e on chromium\n"
		web.CodeHost = withTimeline(web.CodeHost, fixtureTimeline(s.Now(), false))
		return ships
	})
	said := s.Now().Add(-2 * time.Hour)
	se.Threads = append(se.Threads,
		core.Thread{ID: "gh1", Origin: core.OriginCodeHost, Status: core.ThreadOpen,
			Anchor: &core.Anchor{Project: "web-dashboard", File: "src/search/backoff.ts", Line: 42},
			Hosted: &core.HostThread{Host: "github", Project: "web-dashboard", Repo: "acme/web-dashboard", PR: 812, Key: "9001", Reviewer: "mchen",
				State: string(registry.ReviewChanges)},
			Comments: []core.Comment{{ID: "c1", Author: core.AuthorHost, Name: "mchen", Time: said,
				Body: "Cap the wait: a `Retry-After` of an hour shouldn't freeze the page."}}},
		core.Thread{ID: "gh2", Origin: core.OriginCodeHost, Status: core.ThreadOpen,
			Hosted: &core.HostThread{Host: "github", Project: "web-dashboard", Repo: "acme/web-dashboard", PR: 812},
			Comments: []core.Comment{{ID: "c2", Author: core.AuthorHost, Name: "jkowalski", Time: said.Add(30 * time.Minute),
				Body: "Looks good once the cap's in."}}},
		core.Thread{ID: "other", Origin: core.OriginCodeHost, Status: core.ThreadOpen,
			Hosted:   &core.HostThread{Host: "github", Project: "search-api", Repo: "acme/search-api", PR: 811},
			Comments: []core.Comment{{ID: "c3", Author: core.AuthorHost, Name: "mchen", Body: "Not this PR's."}}})
	if err := s.Store().Apply(core.SessionSynced{Session: se}); err != nil {
		t.Fatal(err)
	}
	s.Run("ship.pr.open", registry.Args{"project": "web-dashboard"})
	s.Golden("ship-pr-overview")
	s.WantFrame("PR #812 · web-dashboard", "PR #812", "Draft", "rethink/search-endpoint → main · 3 commits",
		"feat(search): back off on 429 using Retry-After", "https://github.com/acme/web-dashboard/pull/812", "Copy link", "Ready for review",
		"Edit PR", "CHECKS · 5 OF 7", "running 3m", "queued", "DESCRIPTION", "What", "Retry-After", "REVIEW · 2 THREADS",
		"src/search/backoff.ts:42", "@MCHEN", "CHANGES REQUESTED", "Cap the wait", "conversation", "jkowalski", "Looks good once the cap's in.",
		"BEFORE THIS SHIPS")
	s.Run("navigator.section.toggle", registry.Args{"name": "requests"}) // the session's every request is listed there
	s.Frame()
	if strings.Contains(s.Text(), "Not this PR's.") {
		t.Error("another PR's thread is on the overview")
	}
	s.Lint("the PR overview")

	s.Click(apptest.Centre(s.Within("Thread src/search/backoff.ts:42", "Open").Bounds), 0)
	s.Frame()
	if !slices.ContainsFunc(s.Host().Layout().Visible(), func(v layout.ViewRef) bool { return v.ID == kit.RequestView }) {
		t.Errorf("Open didn't open the request: %+v", s.Host().Layout().Visible())
	}
}

// With no agent draft, Raise PR starts from the branch's first commit, pushed or not: its subject is the title and
// its body sits above the template.
func TestPRFormStartsFromThePushedCommit(t *testing.T) {
	s, _, hub, se, _ := shipScene(t)
	x := shipOf(s)
	writeFiles(t, shipDir(se, "search-api"), map[string]string{"x.go": "package x\n"})
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "the file", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return len(sh.Files) == 1 })
	s.Run("ship.commit", registry.Args{"project": "search-api", "message": "feat: x\n\nAdds x."})
	shipSettle(s, t, "the commit", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.Commits == 1 })
	s.Run("ship.push", registry.Args{"project": "search-api"})
	shipSettle(s, t, "the push", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.Pushed && len(sh.Unpushed) == 0 })

	s.Run("ship.pr.open", registry.Args{"project": "search-api"})
	s.Until("the Raise PR tab", func() bool { return strings.Contains(s.Text(), "RAISE PR") })
	s.ClickOn("Push + raise PR")
	shipSettle(s, t, "the PR", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.PR != nil })
	if got := hub.PRs("acme/search-api"); len(got) != 1 || got[0].Title != "feat: x" || got[0].Body != "Adds x.\n\n## What\n\n## Why\n" {
		t.Errorf("raised from the pushed commit's message and the template: %+v", got)
	}
}

// Raised, the PR shows at once, though the code host's search doesn't find it yet: the form doesn't come back.
func TestARaisedPRShowsWhileTheCodeHostCatchesUp(t *testing.T) {
	s, _, hub, se, _ := shipScene(t)
	x := shipOf(s)
	writeFiles(t, shipDir(se, "search-api"), map[string]string{"x.go": "package x\n"})
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "the file", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return len(sh.Files) == 1 })
	s.Run("ship.commit", registry.Args{"project": "search-api", "message": "feat: x"})
	shipSettle(s, t, "the commit", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.Commits == 1 })
	s.Run("ship.pr.open", registry.Args{"project": "search-api"})
	s.Until("the Raise PR tab", func() bool { return strings.Contains(s.Text(), "RAISE PR") })
	hub.Lag()
	s.ClickOn("Push + raise PR")
	shipSettle(s, t, "the raise done", func() bool { return !strings.Contains(s.Text(), "Creating") && len(hub.PRs("acme/search-api")) == 1 })
	shipQuiet(s)
	if sh, _ := x.ShipOf(se.ID, "search-api"); sh.PR == nil {
		t.Fatal("raised, the project has no PR while the code host's search catches up")
	}
	if strings.Contains(s.Text(), "Push + raise PR") {
		t.Errorf("raised, the form came back:\n%s", s.Text())
	}
	hub.CatchUp()
	s.Run("ship.refresh", nil)
	shipQuiet(s)
	if sh, _ := x.ShipOf(se.ID, "search-api"); sh.PR == nil || sh.PR.Number != hub.PRs("acme/search-api")[0].Number {
		t.Errorf("once found, the PR is %+v", sh.PR)
	}
}

// Raised, the PR stays shown though looking it up fails just after (the code host erring a moment after it made it):
// the failed lookup doesn't take the PR it answered with away, and the form doesn't come back.
func TestARaisedPRStaysThoughTheLookupAfterFails(t *testing.T) {
	s, _, hub, se, _ := shipScene(t)
	x := shipOf(s)
	writeFiles(t, shipDir(se, "search-api"), map[string]string{"x.go": "package x\n"})
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "the file", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return len(sh.Files) == 1 })
	s.Run("ship.commit", registry.Args{"project": "search-api", "message": "feat: x"})
	shipSettle(s, t, "the commit", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.Commits == 1 })
	s.Run("ship.pr.open", registry.Args{"project": "search-api"})
	s.Until("the Raise PR tab", func() bool { return strings.Contains(s.Text(), "RAISE PR") })

	release := hub.HoldCreates(t)
	s.ClickOn("Push + raise PR")
	s.Midway(func() {
		s.Until("the create sent", func() bool { return slices.Contains(hub.Calls(), "POST /repos/acme/search-api/pulls") })
		hub.Fail("GET /repos/acme/search-api/pulls", &gh.Error{Status: 502, Message: "Bad Gateway"})
	})
	release()
	shipSettle(s, t, "the raise done", func() bool { return len(hub.PRs("acme/search-api")) == 1 && x.Doing(se.ID, "search-api") == "" })
	shipQuiet(s)
	if sh, _ := x.ShipOf(se.ID, "search-api"); sh.PR == nil {
		t.Fatal("raised, the project has no PR once looking it up fails")
	}
	if strings.Contains(s.Text(), "Push + raise PR") {
		t.Errorf("raised, the form came back once looking the PR up failed:\n%s", s.Text())
	}
}

// A merged PR's overview leads with its purple Merged badge.
func TestPROverviewMergedSnapshot(t *testing.T) {
	s, se := shipSession(t)
	s.Run("ship.open", nil)
	s.SettleGit()
	s.Run("view.close", registry.Args{"id": prui.ShipView})
	x := shipOf(s)
	x.Fixture(se.ID, false, func(ships []ship.Read) []ship.Read {
		web := &ships[1]
		web.PR.URL = "https://github.com/acme/web-dashboard/pull/812"
		web.PR.State, web.PR.Merged, web.PR.Draft = "closed", true, false
		web.CodeHost = withTimeline(web.CodeHost, fixtureTimeline(s.Now(), true))
		return ships
	})
	s.Run("ship.pr.open", registry.Args{"project": "web-dashboard"})
	s.Until("the merged badge", func() bool { return s.Find("Pull request: Merged") != nil })
	s.Golden("ship-pr-merged")
}

// withTimeline is h with a Timeline answering events, as a code host that tells a PR's history does.
func withTimeline(h *registry.CodeHost, events []registry.PREvent) *registry.CodeHost {
	c := *h
	c.Timeline = func(context.Context, registry.Site, string) ([]registry.PREvent, error) { return events, nil }
	return &c
}

// fixtureTimeline is the fixture's PR's history to now, merged at the end or not.
func fixtureTimeline(now time.Time, merged bool) []registry.PREvent {
	ago := func(m int) time.Time { return now.Add(-time.Duration(m) * time.Minute) }
	url := "https://github.com/acme/web-dashboard/pull/812"
	events := []registry.PREvent{
		{Kind: registry.PREventOpened, Who: "you", At: ago(200), URL: url},
		{Kind: registry.PREventPush, Who: "you", At: ago(199), Ref: "4be1d07", Text: "feat(search): back off on 429", URL: url},
		{Kind: registry.PREventPush, Who: "you", At: ago(198), Ref: "9c02aa1", Text: "test: the backoff", URL: url},
		{Kind: registry.PREventCI, At: ago(190), State: "failed", Count: 1, Ref: "9c02aa1", URL: url},
		{Kind: registry.PREventReview, Who: "mchen", At: ago(120), State: "changes", URL: url},
		{Kind: registry.PREventPush, Who: "you", At: ago(100), Ref: "e7d3f50", Text: "fix: cap the wait at a minute", URL: url},
		{Kind: registry.PREventComment, Who: "jkowalski", At: ago(90), URL: url},
	}
	if merged {
		events = append(events, registry.PREvent{Kind: registry.PREventCI, At: ago(80), State: "ok", Ref: "e7d3f50", URL: url},
			registry.PREvent{Kind: registry.PREventReview, Who: "mchen", At: ago(30), State: "approved", URL: url},
			registry.PREvent{Kind: registry.PREventMerged, Who: "you", At: ago(5), Text: "main", URL: url})
	}
	return events
}

// While the PR is being created, the form is what's being sent: locked, with what's under way said beside a spinner,
// and the raise button busy. Once the code host answers, the tab is the PR's.
func TestTheFormIsLockedWhileThePRIsCreated(t *testing.T) {
	s, _, hub, se, _ := shipScene(t)
	x := shipOf(s)
	writeFiles(t, shipDir(se, "search-api"), map[string]string{"x.go": "package x\n"})
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "the file", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return len(sh.Files) == 1 })
	s.Run("ship.commit", registry.Args{"project": "search-api", "message": "feat: x"})
	shipSettle(s, t, "the commit", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.Commits == 1 })
	s.Run("ship.pr.open", registry.Args{"project": "search-api"})
	s.Until("the Raise PR tab", func() bool { return strings.Contains(s.Text(), "RAISE PR") })
	release := hub.HoldCreates(t)
	s.ClickOn("Push + raise PR")
	s.Midway(func() {
		s.Until("the form locked", func() bool { return strings.Contains(s.Text(), "Creating the PR on GitHub…") })
		for _, field := range []string{"Title", "Body", "Add a reviewer"} {
			if n := s.FindRole(render.RoleTextBox, field); n == nil || !n.Disabled {
				t.Errorf("%s can be edited while the PR is created", field)
			}
		}
	})
	release()
	shipSettle(s, t, "the PR's overview", func() bool { return len(hub.PRs("acme/search-api")) == 1 && !strings.Contains(s.Text(), "RAISE PR") })
	if strings.Contains(s.Text(), "Creating the PR") {
		t.Errorf("raised, the tab still says it's creating:\n%s", s.Text())
	}
}

// Raised, the PR stays shown while the step's own read of it is still coming, though another read of the project
// answers first from what the code host said before the raise (its git changed: the push, a file saved): the form
// doesn't come back.
func TestARaisedPRStaysThoughAReadFromBeforeAnswersFirst(t *testing.T) {
	s, _, hub, se, _ := shipScene(t)
	x := shipOf(s)
	dir := shipDir(se, "search-api")
	writeFiles(t, dir, map[string]string{"x.go": "package x\n"})
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "the file", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return len(sh.Files) == 1 })
	s.Run("ship.commit", registry.Args{"project": "search-api", "message": "feat: x"})
	shipSettle(s, t, "the commit", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.Commits == 1 })
	s.Run("ship.pr.open", registry.Args{"project": "search-api"})
	s.Until("the Raise PR tab", func() bool { return strings.Contains(s.Text(), "RAISE PR") })

	releaseCreate := hub.HoldCreates(t)
	s.ClickOn("Push + raise PR")
	var releaseOwn func()
	s.Midway(func() {
		s.Until("the create sent", func() bool { return slices.Contains(hub.Calls(), "POST /repos/acme/search-api/pulls") })
		var own <-chan struct{}
		own, releaseOwn = hub.HoldNextList(t) // the step's own read, once the PR's raised
		releaseCreate()
		s.Until("the PR raised", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.PR != nil })
		<-own
		writeFiles(t, dir, map[string]string{"y.go": "package x\n"})
		s.FilesChanged(filepath.Join(dir, "y.go"))
		s.ReadDue()
		s.Until("the project read again", func() bool {
			sh, _ := x.ShipOf(se.ID, "search-api")
			return len(sh.Files) == 1 && sh.Files[0].Path == "y.go"
		})
		s.Frames(2)
		if sh, _ := x.ShipOf(se.ID, "search-api"); sh.PR == nil {
			t.Error("raised, the PR went once the project was read again from what the code host said before")
		}
		if strings.Contains(s.Text(), "Push + raise PR") {
			t.Errorf("raised, the form came back once the project was read again:\n%s", s.Text())
		}
	})
	releaseOwn()
	shipSettle(s, t, "the raise done", func() bool { return x.Doing(se.ID, "search-api") == "" })
	shipQuiet(s)
	if sh, _ := x.ShipOf(se.ID, "search-api"); sh.PR == nil {
		t.Error("raised, the project has no PR once every read is in")
	}
}

// A new PR raised from a branch whose last PR was closed shows as soon as it's raised, though the code host's listing
// still has only the closed one: the tab doesn't fall back to the closed PR.
func TestANewPROverAClosedOneShowsOnceRaised(t *testing.T) {
	s, _, hub, se, _ := shipScene(t)
	x := shipOf(s)
	writeFiles(t, shipDir(se, "search-api"), map[string]string{"x.go": "package x\n"})
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "the file", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return len(sh.Files) == 1 })
	s.Run("ship.commit", registry.Args{"project": "search-api", "message": "feat: x"})
	shipSettle(s, t, "the commit", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.Commits == 1 })
	s.Run("ship.pr.open", registry.Args{"project": "search-api"})
	s.ClickOn("Push + raise PR")
	shipSettle(s, t, "the first PR", func() bool {
		sh, _ := x.ShipOf(se.ID, "search-api")
		return sh.PR != nil && x.Doing(se.ID, "search-api") == ""
	})
	first, _ := x.ShipOf(se.ID, "search-api")
	hub.ClosePR("acme/search-api", first.PR.Number)
	s.Run("ship.refresh", nil)
	shipSettle(s, t, "the PR closed", func() bool { sh, _ := x.ShipOf(se.ID, "search-api"); return sh.PR != nil && sh.PR.State == "closed" })

	hub.Lag()
	s.ClickOn("Raise a new PR…")
	s.ClickOn("Push + raise PR")
	shipSettle(s, t, "the new PR", func() bool { return len(hub.PRs("acme/search-api")) == 2 && x.Doing(se.ID, "search-api") == "" })
	shipQuiet(s)
	sh, _ := x.ShipOf(se.ID, "search-api")
	if sh.PR == nil || sh.PR.Number == first.PR.Number || !sh.PR.Open() {
		t.Fatalf("raised again, the project's PR is %+v, not the new one", sh.PR)
	}
	if strings.Contains(s.Text(), "Raise a new PR…") {
		t.Errorf("raised again, the closed PR's overview is back:\n%s", s.Text())
	}
}

// The Raise PR form names both branches in the code host's order, head into base, whole and apart from the header's
// buttons: in a window too narrow for the header to hold them too.
func TestRaisePRFormShowsHeadIntoBase(t *testing.T) {
	s, _ := apptest.ShipSession(t)
	s.Resize(render.Point{X: 1000, Y: 800})
	s.Run("ship.open", nil)
	s.SettleGit()
	s.Run("view.close", registry.Args{"id": prui.ShipView})
	s.Run("ship.pr.open", registry.Args{"project": "search-api"})
	s.Until("the Raise PR tab", func() bool { return strings.Contains(s.Text(), "RAISE PR") })
	s.WantFrame("rethink/search-endpoint → main")
	if n := s.Find("Merges rethink/search-endpoint into main"); n == nil {
		t.Error("the form doesn't say which branch merges into which")
	}
}
