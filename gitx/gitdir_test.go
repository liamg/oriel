package gitx_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/liamg/oriel/gitx"
	"github.com/liamg/oriel/gitx/gittest"
)

// The branch is read from HEAD's file without running git, in a clone, a worktree (whose .git is a file naming its
// git dir) and with GIT_DIR set; a detached HEAD is "HEAD", and an unborn branch is named.
// spec/git-docs/gitrepository-layout.txt: "A symref (see glossary) to the `refs/heads/` namespace describing the
// currently active branch."
func TestBranchReadsHEADWithoutGit(t *testing.T) {
	ctx := context.Background()
	g := gittest.New(t)
	g.Write(map[string]string{"a": "a\n"})
	g.Commit("You", "first")
	wt := filepath.Join(t.TempDir(), "wt")
	g.Git("worktree", "add", "-q", "-b", "feat", wt)
	g.Git("switch", "-q", "-c", "two")
	moved := t.TempDir()
	g.Git("clone", "-q", "--bare", g.Dir, filepath.Join(moved, "bare.git"))
	runs := gittest.CountGit(t)
	for _, c := range []struct {
		name string
		repo gitx.Repo
		want string
	}{
		{"a clone", gitx.Repo{Dir: g.Dir}, "two"},
		{"a worktree", gitx.Repo{Dir: wt}, "feat"},
		{"GIT_DIR", gitx.Repo{Dir: t.TempDir(), Env: []string{"GIT_DIR=" + filepath.Join(moved, "bare.git")}}, "two"},
	} {
		if got, err := c.repo.Branch(ctx); err != nil || got != c.want {
			t.Errorf("%s: branch %q, %v; want %q", c.name, got, err, c.want)
		}
	}
	if n := runs(); n != 0 {
		t.Errorf("ran git %d times", n)
	}
	g.Git("switch", "-q", "--detach")
	if got, _ := (gitx.Repo{Dir: g.Dir}).Branch(ctx); got != "HEAD" {
		t.Errorf("detached: %q", got)
	}
	fresh := gittest.New(t)
	if got, _ := (gitx.Repo{Dir: fresh.Dir}).Branch(ctx); got != "main" {
		t.Errorf("a repo with no commits: %q", got)
	}
}
