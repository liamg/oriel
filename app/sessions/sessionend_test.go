package sessions_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/services"
	"github.com/liamg/oriel/render"
)

// endScene is a work session on the host's repo, in front, its tab drawn.
func endScene(t *testing.T) (*apptest.Scene, core.SessionState) {
	s, lw := apptest.HostScene(t)
	s.Run("session.start", registry.Args{"kind": "work", "name": "rounding", "repos": []string{lw.Repo}})
	s.UntilState("the session in front", func(st core.State) bool { return apptest.FocusedOn(st, "rounding") })
	s.Until("its tab", func() bool { return s.Node("rounding") != nil })
	se, _ := s.Store().State().Session(apptest.Named(s.Store().State(), "rounding"))
	return s, se.Snapshot()
}

// Ending a session: the session tab's right-click menu has Delete session, Archive session and End session…, which
// opens the dialog; it starts on Delete, and ⌘↵ deletes it.
func TestEndSessionFromItsTab(t *testing.T) {
	s, _ := endScene(t)
	text := s.RightClick(apptest.Centre(s.Node("rounding").Bounds))
	if !strings.Contains(text, "End session…") || !strings.Contains(text, "Delete session") || !strings.Contains(text, "Archive session") {
		t.Fatalf("the tab's menu:\n%s", text)
	}
	s.ClickText("End session…")
	s.WaitFor("Nothing unsaved is lost.")
	s.WantFrame("END SESSION", "Its worktrees, local branches, workspace and log go")
	s.Lint("the End session dialog")
	wantHow(s, "Delete")
	s.Press("<D-CR>")
	s.UntilState("the session gone", func(st core.State) bool { _, ok := st.Session(apptest.Named(st, "rounding")); return !ok })
}

// hasBranch is whether se's project's repo still has its local branch.
func hasBranch(t *testing.T, se core.SessionState) bool {
	t.Helper()
	p := se.Projects[0]
	out, err := exec.Command("git", "-C", p.Repo, "branch", "--list", p.Branch).CombinedOutput()
	if err != nil {
		t.Fatalf("git branch: %v\n%s", err, out)
	}
	return strings.TrimSpace(string(out)) != ""
}

// Archive session on a tab's menu archives it without asking, keeping its local branches, and offers Undo.
func TestArchivingASessionKeepsItsBranches(t *testing.T) {
	s, se := endScene(t)
	s.RightClick(apptest.Centre(s.NodeRole(render.RoleTab, se.Name).Bounds))
	s.ClickText("Archive session")
	s.UntilState("the session archived", func(st core.State) bool { return archived(st, se.ID) })
	s.WaitFor("Archived rounding.")
	s.WantFrame("Undo")
	if s.Has("END SESSION") {
		t.Error("archiving asked first")
	}
	if !hasBranch(t, se) {
		t.Error("archiving deleted its local branch")
	}
}

// Uncommitted work is shown, file by file, and Archive offers to discard it rather than refusing.
func TestEndSessionDiscardsAndArchives(t *testing.T) {
	s, se := endScene(t)
	if err := os.WriteFile(filepath.Join(se.Projects[0].Dir, "notes.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.Run("session.end", registry.Args{"id": string(apptest.Named(s.Store().State(), "rounding"))})
	s.WaitFor("1 file uncommitted, lost: notes.txt")
	s.ClickText("Archive")
	s.WantFrame("Discard and archive")
	s.Press("<D-CR>")
	s.UntilState("the session archived", func(st core.State) bool {
		se, ok := st.Session(apptest.Named(st, "rounding"))
		return ok && se.Snapshot().Archived
	})
	if _, err := os.Stat(se.Projects[0].Dir); err == nil {
		t.Error("the worktree is still there")
	}
	s.WaitFor("Archived rounding.")
	s.WantFrame("Undo")
}

// closeByTab hovers the session's tab and clicks its ✕.
func closeByTab(s *apptest.Scene, se core.SessionState) {
	s.T.Helper()
	s.Until("its tab", func() bool { return s.FindRole(render.RoleTab, se.Name) != nil })
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: apptest.Centre(s.NodeRole(render.RoleTab, se.Name).Bounds)})
	s.ClickOn("Close " + se.Name)
}

// archived is whether the session is archived.
func archived(st core.State, id core.SessionID) bool {
	se, ok := st.Session(id)
	return ok && se.Snapshot().Archived
}

// A session tab's ✕ ends the session: with nothing to lose it's deleted without asking, its local branches too.
func TestClosingASessionsTabDeletesIt(t *testing.T) {
	s, se := endScene(t)
	closeByTab(s, se)
	s.UntilState("the session deleted", func(st core.State) bool { _, ok := st.Session(se.ID); return !ok })
	if st := s.Store().State(); len(st.Tabs) != 0 {
		t.Errorf("tabs open: %v", st.Tabs)
	}
	s.WaitFor("Deleted rounding.")
	if s.Has("END SESSION") {
		t.Error("closing it asked first, with nothing to lose")
	}
	if hasBranch(t, se) {
		t.Error("deleting kept its local branch")
	}
}

// With something to lose, closing the tab asks first and says what; Cancel leaves the session, its tab open.
func TestClosingASessionsTabWarnsFirst(t *testing.T) {
	s, se := endScene(t)
	if err := os.WriteFile(filepath.Join(se.Projects[0].Dir, "notes.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	closeByTab(s, se)
	s.WaitFor("1 file uncommitted, lost: notes.txt")
	wantHow(s, "Delete")
	s.ClickText("Cancel")
	s.Until("the dialog closed", func() bool { return !s.Has("END SESSION") })
	st := s.Store().State()
	if archived(st, se.ID) || len(st.Tabs) != 1 {
		t.Errorf("cancelling closed it: archived %v, tabs %v", archived(st, se.ID), st.Tabs)
	}
}

// Closing the tab of a session with something to lose that a SessionDone contribution calls done says why it's done.
func TestClosingADoneSessionsTabSaysItsDone(t *testing.T) {
	s, se := endScene(t)
	if err := os.WriteFile(filepath.Join(se.Projects[0].Dir, "notes.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.Registry().Contribute(registry.SessionDone{Name: "test", Done: func(core.SessionState) string { return "It's done." }})
	closeByTab(s, se)
	s.Until("the End session dialog", func() bool { return s.Has("END SESSION", "It's done.", "notes.txt") })
	wantHow(s, "Delete")
	s.ClickText("Cancel")
	s.Until("the dialog closed", func() bool { return !s.Has("END SESSION") })
	if archived(s.Store().State(), se.ID) || len(s.Store().State().Tabs) != 1 {
		t.Error("cancelling ended the session")
	}
}

// wantHow fails unless the End session dialog's choice is how.
func wantHow(s *apptest.Scene, how string) {
	s.T.Helper()
	other := map[string]string{"Delete": "Archive", "Archive": "Delete"}[how]
	s.Quiet()
	if !s.Within("How to end it", how).Selected || s.Within("How to end it", other).Selected {
		s.T.Fatalf("the End session dialog doesn't start on %s:\n%s", how, s.Text())
	}
}

// The dialog starts on Delete whichever way it's reached, even with uncommitted work (Archive loses it too), and ⌘↵
// deletes the session and its worktree.
func TestEndSessionStartsOnDelete(t *testing.T) {
	for _, tc := range []struct {
		name string
		open func(*apptest.Scene, core.SessionState)
	}{
		{"its tab's close", closeByTab},
		{"its tab's End session", func(s *apptest.Scene, se core.SessionState) {
			s.RightClick(apptest.Centre(s.NodeRole(render.RoleTab, se.Name).Bounds))
			s.ClickText("End session…")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, se := endScene(t)
			if err := os.WriteFile(filepath.Join(se.Projects[0].Dir, "notes.txt"), []byte("x\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			tc.open(s, se)
			s.WaitFor("1 file uncommitted, lost: notes.txt")
			wantHow(s, "Delete")
			s.WantFrame("⌘↵")
			s.Press("<D-CR>")
			s.UntilState("the session deleted", func(st core.State) bool { _, ok := st.Session(se.ID); return !ok })
			s.WaitFor("Deleted rounding.")
			if _, err := os.Stat(se.Projects[0].Dir); err == nil {
				t.Error("the worktree is still there")
			}
		})
	}
}

// Commits not pushed would go with a deleted session's local branch, so the dialog starts on Archive, which keeps
// them on it; Delete still says they're lost with it.
func TestEndSessionWithUnpushedCommitsStartsOnArchive(t *testing.T) {
	s, se := endScene(t)
	dir := se.Projects[0].Dir
	if out, err := exec.Command("git", "-C", dir, "-c", "user.name=x", "-c", "user.email=x@x", "commit", "-q", "--allow-empty", "-m", "wip").CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v\n%s", err, out)
	}
	closeByTab(s, se)
	s.WaitFor("1 commit not pushed: they stay on its branch")
	wantHow(s, "Archive")
	s.Click(apptest.Centre(s.Within("How to end it", "Delete").Bounds), 0)
	s.WaitFor("1 commit not pushed: lost with its branch")
	s.ClickText("Cancel")
	s.Until("the dialog closed", func() bool { return !s.Has("END SESSION") })
}

// session.end_default set to archive starts the dialog on Archive instead.
func TestEndSessionDefaultIsAnOption(t *testing.T) {
	s, se := endScene(t)
	if err := s.Registry().Options().Set("session.end_default", registry.LayerUser, registry.At{}, "archive"); err != nil {
		t.Fatal(err)
	}
	s.Run("session.end", registry.Args{"id": string(se.ID)})
	s.WaitFor("Nothing unsaved is lost.")
	wantHow(s, "Archive")
	s.Press("<D-CR>")
	s.UntilState("the session archived", func(st core.State) bool { return archived(st, se.ID) })
}

// What the agent is still running is listed too: its turn, the subagents it started, the background tasks that will
// wake it and the processes it left running all stop with it.
func TestEndSessionListsWhatTheAgentIsStillRunning(t *testing.T) {
	s, se := endScene(t)
	s.Quiet()
	a := se.Agent
	a.Working = true
	a.Background = []core.BackgroundTask{{Kind: "shell", Description: "go test ./... -count=5"}}
	a.Processes = []core.BackgroundTask{{Kind: "terminal", Description: "npm run dev"}, {Kind: "terminal", Description: "make watch"}}
	for _, ev := range []core.Event{
		core.AgentChanged{ID: se.ID, Agent: a},
		core.SubagentChanged{Session: se.ID, Subagent: core.Subagent{ID: "a1", Description: "sweep the flaky tests", Running: true}},
		core.SubagentChanged{Session: se.ID, Subagent: core.Subagent{ID: "a2", Description: "read the old parser", Running: false}},
	} {
		if err := s.Store().Apply(ev); err != nil {
			t.Fatal(err)
		}
	}
	s.Run("session.end", registry.Args{"id": string(apptest.Named(s.Store().State(), "rounding"))})
	s.WaitFor("The agent is mid-turn")
	// Each wraps in the dialog, so its count and what it's running are looked for apart.
	s.WantFrame("1 subagent still running, stopped with the agent: sweep the flaky tests",
		"1 background task still running, stopped with the agent", "go test ./...",
		"2 processes still running, stopped with the agent", "npm run dev, make")
	if strings.Contains(s.Text(), "read the old parser") {
		t.Error("a subagent that's finished is listed")
	}
	if strings.Contains(s.Text(), "Nothing unsaved is lost.") {
		t.Error("the dialog says nothing is lost")
	}
}

// A tab closed just after a file is written waits for the read the close asks for, not the read from before the
// file: it shows the dialog, as the file would be lost.
func TestClosingATabWaitsForAFreshRead(t *testing.T) {
	s, se := endScene(t)
	ships, ok := services.ShipsOf(s.Registry())
	if !ok {
		t.Fatal("no Ships")
	}
	ships.Refresh(se.ID, false)
	s.Quiet()
	if err := os.WriteFile(filepath.Join(se.Projects[0].Dir, "notes.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	closeByTab(s, se)
	s.WaitFor("1 file uncommitted, lost: notes.txt")
	if _, ok := s.Store().State().Session(se.ID); !ok {
		t.Fatal("it was deleted with the file in it")
	}
}
