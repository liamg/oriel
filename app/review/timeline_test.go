package review_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest"
	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/script"
)

// oriel.code.host's timeline (docs/api.md) is a plugin's code host's PR history: its events, times as RFC 3339 or
// seconds, grouped as every host's are.
func TestLuaCodeHostTimeline(t *testing.T) {
	s, _, _, _ := reviewScene(t)
	m, err := plugin.ParseManifest([]byte("id = \"acme/gitlab\"\nversion = \"0.1.0\"\ndescription = \"A GitLab-like source\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	g := plugin.NewGrants()
	g.Grant(m.ID, m.Permissions)
	vm := s.PluginVM(plugin.Caller{ID: m.ID, Dir: t.TempDir(), Guard: g})
	src := `oriel.code.host{ name = "gitlab", title = "GitLab", order = 20, takes = [[/-/merge_requests/\d+]],
  sites = { { host = "gitlab.com", api = "https://gitlab.com/api/v4" } }, path = [[^/?(.+?)(?:\.git)?/?$]],
  timeline = function(site, url, done)
    done({ { kind = "opened", who = "rlopez", at = "2026-10-18T09:00:00Z" },
      { kind = "push", who = "rlopez", at = 1792400000, ref = "c1" }, { kind = "push", who = "rlopez", at = 1792400060, ref = "c2" },
      { kind = "ci", state = "failed", count = 2, ref = "c2", at = 1792400600 }, { kind = "merged", who = "ana", text = "main", at = 1792404000 } })
  end }`
	if err := vm.Load(script.Chunk{Name: "init.lua", Source: []byte(src)}); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	lab, ok := registry.HostByName(s.Registry(), "gitlab")
	if !ok {
		t.Fatal("no gitlab host")
	}
	var got []registry.PREvent
	done := make(chan error, 1)
	go func() {
		var err error
		got, err = registry.PRTimeline(context.Background(), registry.HostSite{CodeHost: lab, Site: lab.Sites[0]}, "https://gitlab.com/acme/gateway/-/merge_requests/57")
		done <- err
	}()
	s.Until("the timeline", func() bool {
		select {
		case err = <-done:
			return true
		default:
			return false
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 || got[0].Kind != registry.PREventOpened || got[1].Count != 2 || got[1].Ref != "c2" || got[2].State != "failed" || got[2].Count != 2 ||
		got[3].Text != "main" || got[1].At.Unix() != 1792400060 || got[0].At.IsZero() {
		t.Errorf("the timeline: %+v", got)
	}
}

// A review's Brief shows the PR's timeline at its side, as the PR tab does for your own: what happened to it, oldest
// first, a run of one person's pushes as one ("pushed 3 commits"), CI once per head, the reviews and the merge (by
// whom, into what), in plain words. It's read again when the PR is, as the status line's reviews are.
func TestBriefShowsTheTimeline(t *testing.T) {
	for _, v := range []string{"GIT_AUTHOR_DATE", "GIT_COMMITTER_DATE"} {
		t.Setenv(v, "2026-10-14T09:00:00Z") // the PR's head the same commit each run, for the golden
	}
	s, _, hub, pr, _, _ := prReviewScene(t, false)
	s.Quiet()
	s.WantFrame("Start reading", "TIMELINE", "opened this")
	if strings.Contains(s.TimelineText(), "requested changes") {
		t.Fatalf("a review in the timeline before any:\n%s", s.TimelineText())
	}

	hub.EditPR("acme/api", pr.Number, func(p *gh.PR) { p.Created = s.Now().Add(-3 * time.Hour) })
	apptest.PRStory(hub, "acme/api", pr.Number, s.Now().Add(-2*time.Hour))
	hub.Merge("acme/api", pr.Number)
	prReviewOf(s).RefreshPR(pr.URL)
	s.Run("review.threads.sync", nil) // the status line's reviews read after the story too, not by a poll some time
	s.Run("reviews.refresh", nil)     // and the requests waiting on you, counted on Home's tab
	s.Idle()
	s.Until("the requests waiting on you", func() bool { return s.Has("2 need you") })
	s.WantFrame("merged this into main", "PR 1 approved")
	s.Lint("the Brief with its timeline")
	tl := s.TimelineText()
	apptest.WantInOrder(t, tl, append(append([]string{"opened this"}, apptest.PRStoryLines...), "merged this into main"))
	if strings.Contains(tl, "pushed 4 commits") || strings.Count(tl, "CI failed") != 1 {
		t.Errorf("the pushes or CI aren't grouped as they happened:\n%s", tl)
	}
	s.Golden("review-brief-timeline")
}
