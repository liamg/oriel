package gitui_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/apptest/rig"
	"github.com/liamg/oriel/app/gitui"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/render/headless"
	"github.com/liamg/oriel/ui/layout"
)

// A work session's Changes, beside the conversation, is its whole change: a file the agent changed from the shell,
// with no edit tool to say so, shows there once the work tree is read again. There's no request to pick.
func TestChangesIsTheWholeChange(t *testing.T) {
	r, a, _ := apptest.AgentWindow(t)
	readme := besideReadme(t, r)

	a.Emit(agent.TurnStart{})
	in, _ := json.Marshal(map[string]string{"command": "echo 'Ties round to even.' >> README.md"})
	a.Emit(agent.ToolCall{ID: "c1", Tool: "Bash", Input: in})
	if err := os.WriteFile(readme, []byte("# Pricing\n\nRounds invoice lines.\nTies round to even.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.Emit(agent.ToolResult{ID: "c1"})
	a.Emit(agent.TurnEnd{})
	refresh(t, r)
	f := r.Latest("the shell's change in Changes", func(f headless.Frame) bool { return strings.Contains(f.Text(), "Ties round to even.") })
	if strings.Contains(f.Text(), "THIS REQUEST") || strings.Contains(f.Text(), "View diff") {
		t.Error("Changes or the request still offers a request's own changes")
	}
}

// Changes beside the request isn't closed from its tab: its › shrinks it to a strip at the side that reads its name,
// still open, and a click on the strip puts it back beside the request.
func TestChangesShrinksToItsSide(t *testing.T) {
	r, _, _ := apptest.AgentWindow(t)
	isDiff := func(v layout.ViewRef) bool { return v.ID == gitui.DiffView }
	r.WaitFor("Changes beside the conversation", func() bool { return slices.ContainsFunc(r.Host.Layout().Shown(), isDiff) })
	var shrink *render.AccessNode
	r.WaitAccess("Changes' tab, with a › for its ✕", func(r *apptest.Window) bool {
		shrink = accessStarting(r, "Shrink Changes")
		return shrink != nil && accessStarting(r, "Close Changes") == nil
	})
	r.ClickAccess(shrink.Name)
	r.WaitFor("Changes shrunk to its side, still open", func() bool {
		l := r.Host.Layout()
		return !slices.ContainsFunc(l.Shown(), isDiff) && slices.ContainsFunc(l.All(), isDiff)
	})
	var strip *render.AccessNode
	r.WaitAccess("the strip beside the request", func(r *apptest.Window) bool {
		strip = accessStarting(r, "Show Changes")
		return strip != nil
	})
	r.ClickAccess(strip.Name)
	r.WaitFor("Changes beside the request again", func() bool { return slices.ContainsFunc(r.Host.Layout().Shown(), isDiff) })
}

// Changes beside the request has the half of the main area the split gives it, however long its lines: they scroll
// in it rather than push the request narrower, with a panel docked at the right and the window at any width.
func TestChangesKeepsItsShareBesideTheRequest(t *testing.T) {
	r, _, _ := apptest.AgentWindow(t)
	readme := besideReadme(t, r)
	line := "Ties round to even, so a total is the sum of its rounded lines and never drifts by a cent."
	if err := os.WriteFile(readme, []byte("# Pricing\n\nRounds invoice lines.\n"+line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	refresh(t, r)
	r.Run("view.open", registry.Args{"id": kit.ExplorerView, "place": "dock", "edge": "right", "title": "Files", "size": 320.0})
	for _, w := range []float32{1600, 2000, 2400} {
		r.Win.Move(render.Rect{Max: render.Point{X: w, Y: 900}})
		r.WaitAccess(fmt.Sprintf("the request and Changes halving a %vpx window's main area", w), func(r *apptest.Window) bool {
			bar := accessFind(r, func(n *render.AccessNode) bool { return n.Name == "Status line" }) // as wide as the window
			req := accessFind(r, func(n *render.AccessNode) bool { return n.Role == render.RoleRegion && n.Name == "Request" })
			diff := accessFind(r, func(n *render.AccessNode) bool { return n.Role == render.RoleRegion && n.Name == "Diff" })
			return bar != nil && bar.Bounds.Dx() == w && req != nil && diff != nil && accessStarting(r, line) != nil &&
				req.Bounds.Dx() == diff.Bounds.Dx()
		})
	}
}

// The diff header's buttons sit together at its right, the header's gap apart: a second opinion, Explain this change,
// then folding every file.
func TestTheDiffHeadersButtonsSitTogetherAtItsRight(t *testing.T) {
	r, _, _ := apptest.AgentWindow(t)
	readme := besideReadme(t, r)
	if err := os.WriteFile(readme, []byte("# Pricing\n\nRounds invoice lines, ties to even.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(readme), "NOTES.md"), []byte("Half-even, per finance.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	refresh(t, r)
	var got string
	t.Cleanup(func() {
		if t.Failed() {
			t.Log("the buttons, in the diff:", got)
		}
	})
	near := func(a, b float32) bool { return a-b < .5 && b-a < .5 }
	r.WaitAccess("the header's buttons together at the diff's right", func(r *apptest.Window) bool {
		diff := accessFind(r, func(n *render.AccessNode) bool { return n.Role == render.RoleRegion && n.Name == "Diff" })
		ask, explain := accessStarting(r, "Get a second opinion"), accessStarting(r, "Explain this change")
		fold := accessFind(r, func(n *render.AccessNode) bool { return n.Name == "Fold all" || n.Name == "Expand all" })
		if diff == nil || ask == nil || explain == nil || fold == nil {
			return false
		}
		b := []render.Rect{ask.Bounds, explain.Bounds, fold.Bounds}
		got = fmt.Sprintf("%v in %v", b, diff.Bounds)
		return near(explain.Bounds.Min.X-ask.Bounds.Max.X, 8) && near(fold.Bounds.Min.X-explain.Bounds.Max.X, 8) && near(diff.Bounds.Max.X-fold.Bounds.Max.X, 12)
	})
}

// besideReadme commits a README.md to the session's project, as its base, and waits for Changes beside the request.
func besideReadme(t *testing.T, r *apptest.Window) string {
	t.Helper()
	dir := r.ProjectDir(r.Session)
	readme := filepath.Join(dir, "README.md")
	if err := os.WriteFile(readme, []byte("# Pricing\n\nRounds invoice lines.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rig.Git(t, dir, "add", "-A")
	rig.Git(t, dir, "-c", "user.name=Ada", "-c", "user.email=ada@example.com", "commit", "-qm", "base")
	rig.Git(t, dir, "update-ref", "refs/heads/main", "HEAD")
	shown := func(id string) bool { // on the loop, inside WaitFor
		return slices.ContainsFunc(r.Host.Layout().Shown(), func(v layout.ViewRef) bool { return v.ID == id })
	}
	r.WaitFor("Changes beside the conversation", func() bool { return shown(gitui.DiffView) && shown(kit.RequestView) })
	return readme
}

// refresh reads the work tree again, as git.refresh does.
func refresh(t *testing.T, r *apptest.Window) {
	t.Helper()
	if err := r.Do(func() error { return r.Host.Run(context.Background(), "git.refresh", nil) }); err != nil {
		t.Fatal(err)
	}
}

// accessStarting is the node on screen whose name starts with prefix, or nil.
func accessStarting(r *apptest.Window, prefix string) *render.AccessNode {
	return accessFind(r, func(n *render.AccessNode) bool { return strings.HasPrefix(n.Name, prefix) })
}

// accessFind is the first node on screen ok takes, or nil.
func accessFind(r *apptest.Window, ok func(*render.AccessNode) bool) *render.AccessNode {
	var found *render.AccessNode
	var find func(n *render.AccessNode)
	find = func(n *render.AccessNode) {
		if found == nil && ok(n) {
			found = n
		}
		for _, k := range n.Children {
			find(k)
		}
	}
	if tr := r.Win.Access(); tr != nil {
		find(tr)
	}
	return found
}
