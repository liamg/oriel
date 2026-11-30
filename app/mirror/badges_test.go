package mirror_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
)

// In a session on more than one repo, each review comment mirrored from a PR is marked in the Requests list with its
// PR ("PR #3") and its repo, so one repo's comments can be told from another's; the threads picker finds them by repo.
func TestMirroredRequestsShowTheirPRAndRepo(t *testing.T) {
	s, _, hub, se, _ := apptest.ShipScene(t)
	x := mirrorOf(s)
	prs := map[string]int{}
	for _, p := range se.Projects {
		pr := hub.AddPR("acme/"+p.Name, gh.PR{Title: "feat: " + p.Name, Head: p.Branch, Base: "main"})
		hub.AddReviewComment("acme/"+p.Name, pr.Number, gh.ReviewComment{User: "priya-k", Association: "MEMBER", Body: "A note on " + p.Name + map[string]string{"search-api": ", which runs on long enough that its heading meets its badges in the list"}[p.Name]})
		prs[p.Name] = pr.Number
	}
	s.Run("review.threads.sync", nil)
	s.Until("both repos' threads mirrored", func() bool {
		x.Wait()
		sess, _ := s.Store().State().Session(se.ID)
		n := 0
		for _, th := range sess.Snapshot().Threads {
			if th.Origin == core.OriginCodeHost {
				n++
			}
		}
		return n == 2
	})
	s.Run("view.open", registry.Args{"id": kit.RequestsView, "place": "dock", "edge": "left", "size": 420})
	for name, n := range prs {
		var row *render.AccessNode
		s.Until("the "+name+" request's badges", func() bool {
			row = rowStarting(s, "A note on "+name)
			return row != nil && within(s, row, fmt.Sprintf("PR #%d", n)) && within(s, row, name)
		})
		for other := range prs {
			if other != name && within(s, row, other) {
				t.Errorf("the %s request is badged %s", name, other)
			}
		}
	}
	s.Lint("the badged requests")
	if o := s.UI().Overflowing(); len(o) > 0 {
		t.Errorf("text drawn past its box:\n%s", strings.Join(o, "\n"))
	}

	s.Run("picker.open", registry.Args{"source": "threads"})
	s.TypeText("web-dashboard")
	s.Until("the picker narrowed to web-dashboard's request", func() bool {
		return apptest.HasAll(s.Text(), "1 / 1", "web-dashboard · whole change")
	})
}

// rowStarting is the Requests list's row whose name starts with prefix.
func rowStarting(s *apptest.Scene, prefix string) *render.AccessNode {
	var found *render.AccessNode
	var walk func(n *render.AccessNode)
	walk = func(n *render.AccessNode) {
		if found == nil && n.Role == render.RoleListItem && strings.HasPrefix(n.Name, prefix) {
			found = n
		}
		for _, k := range n.Children {
			walk(k)
		}
	}
	walk(s.UI().AccessTree())
	return found
}

// within says the node named label is drawn inside row.
func within(s *apptest.Scene, row *render.AccessNode, label string) bool {
	var found bool
	var walk func(n *render.AccessNode)
	walk = func(n *render.AccessNode) {
		if n.Name == label {
			found = true
		}
		for _, k := range n.Children {
			walk(k)
		}
	}
	walk(row)
	return found
}
