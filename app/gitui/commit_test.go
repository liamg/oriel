package gitui_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/liamg/oriel/registry"
)

// The commit dialog stays up, Committing, until the work tree's status has been read after the commit: no frame shows
// the dialog gone with the file still uncommitted, though the watchers never see the commit.
func TestTheCommitDialogStaysBusyUntilTheCommitShows(t *testing.T) {
	t.Setenv("GIT_AUTHOR_NAME", "You")
	t.Setenv("GIT_AUTHOR_EMAIL", "you@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "You")
	t.Setenv("GIT_COMMITTER_EMAIL", "you@example.com")
	s, repo := scriptedGitScene(t)
	s.WriteFiles(repo.Dir, map[string]string{"new.go": "package main\n"})
	waitGit(t, s, "new.go", func() bool { _, ok := gitOf(s).State().File("new.go"); return ok })
	s.Run("git.commit", registry.Args{"all": true})
	s.Until("the dialog", func() bool { return s.Find("Commit message") != nil })
	s.TypeInto("Commit message", "feat: new")
	uncommitted := func() bool { _, ok := gitOf(s).State().File("new.go"); return ok }
	s.Submits("the commit", func() { s.ClickOn("Commit ⌘↵") },
		func() bool { return s.Find("Commit message") == nil && uncommitted() },
		func() bool { return s.Find("Commit message") == nil && !uncommitted() })
}

// The commit dialog names the branch the commit goes on: the one checked out, not the branch it's compared with.
func TestTheCommitDialogNamesTheBranchItCommitsOn(t *testing.T) {
	s, repo := scriptedGitScene(t)
	repo.Git("checkout", "-q", "-b", "liam/feature")
	git := filepath.Join(repo.Dir, ".git")
	s.FilesChanged(filepath.Join(git, "HEAD"), filepath.Join(git, "refs", "heads", "liam/feature"), filepath.Join(git, "logs", "HEAD"))
	waitGit(t, s, "the branch change", func() bool { return gitOf(s).State().Branch == "liam/feature" })
	s.WriteFiles(repo.Dir, map[string]string{"new.go": "package main\n"})
	waitGit(t, s, "new.go", func() bool { _, ok := gitOf(s).State().File("new.go"); return ok })
	s.Run("git.commit", registry.Args{"all": true})
	s.Until("the dialog", func() bool { return s.Find("Commit message") != nil })
	s.WantFrame(filepath.Base(repo.Dir) + " · on liam/feature")
	if text := s.Text(); strings.Contains(text, "on main") || strings.Contains(text, "→ main") {
		t.Errorf("the dialog names main, the branch it isn't committing on:\n%s", text)
	}
}

// Committing straight onto the default branch, the dialog says so.
func TestTheCommitDialogSaysItCommitsOnTheDefaultBranch(t *testing.T) {
	s, repo := scriptedGitScene(t)
	s.WriteFiles(repo.Dir, map[string]string{"new.go": "package main\n"})
	waitGit(t, s, "new.go", func() bool { _, ok := gitOf(s).State().File("new.go"); return ok })
	s.Run("git.commit", registry.Args{"all": true})
	s.Until("the dialog", func() bool { return s.Find("Commit message") != nil })
	s.WantFrame(filepath.Base(repo.Dir) + " · on main, the default branch")
}
