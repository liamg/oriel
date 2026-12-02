package gitui_test

import (
	"context"
	"encoding/json"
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
	"github.com/liamg/oriel/render/headless"
	"github.com/liamg/oriel/ui/layout"
)

// A work session's Changes, beside the conversation, is its whole change: a file the agent changed from the shell,
// with no edit tool to say so, shows there once the work tree is read again. There's no request to pick.
func TestChangesIsTheWholeChange(t *testing.T) {
	r, a, _ := apptest.AgentWindow(t)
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

	a.Emit(agent.TurnStart{})
	in, _ := json.Marshal(map[string]string{"command": "echo 'Ties round to even.' >> README.md"})
	a.Emit(agent.ToolCall{ID: "c1", Tool: "Bash", Input: in})
	if err := os.WriteFile(readme, []byte("# Pricing\n\nRounds invoice lines.\nTies round to even.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.Emit(agent.ToolResult{ID: "c1"})
	a.Emit(agent.TurnEnd{})
	if err := r.Do(func() error { return r.Host.Run(context.Background(), "git.refresh", nil) }); err != nil {
		t.Fatal(err)
	}
	f := r.Latest("the shell's change in Changes", func(f headless.Frame) bool { return strings.Contains(f.Text(), "Ties round to even.") })
	if strings.Contains(f.Text(), "THIS REQUEST") || strings.Contains(f.Text(), "View diff") {
		t.Error("Changes or the request still offers a request's own changes")
	}
}
