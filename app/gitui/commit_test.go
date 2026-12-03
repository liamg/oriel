package gitui_test

import (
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
