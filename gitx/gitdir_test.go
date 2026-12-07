package gitx_test

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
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

// Branches, remote branches, origin's HEAD and HEAD's commit are read from loose ref files and packed-refs, in a clone
// and its worktree, without running git; they agree with git.
// spec/git-docs/gitrepository-layout.txt: "records the same information as refs/heads/, refs/tags/, and friends
// record in a more efficient way."
func TestRefsReadWithoutGit(t *testing.T) {
	ctx := context.Background()
	up := gittest.New(t)
	up.Write(map[string]string{"a": "a\n"})
	up.Commit("You", "first")
	clone := &gittest.Repo{T: t, Dir: filepath.Join(t.TempDir(), "clone"), When: up.When}
	up.Git("clone", "-q", up.Dir, clone.Dir)
	clone.Git("branch", "packed")
	clone.Git("pack-refs", "--all")
	clone.Git("branch", "loose")
	wt := filepath.Join(t.TempDir(), "wt")
	clone.Git("worktree", "add", "-q", "-b", "feat", wt)
	head := strings.TrimSpace(clone.Git("rev-parse", "HEAD"))
	runs := gittest.CountGit(t)
	for _, dir := range []string{clone.Dir, wt} {
		r := gitx.Repo{Dir: dir}
		for _, b := range []string{"main", "packed", "loose", "feat"} {
			if !r.HasBranch(ctx, b) {
				t.Errorf("%s: no branch %s", dir, b)
			}
		}
		if r.HasBranch(ctx, "nope") || r.Verify(ctx, "refs/remotes/origin/nope") {
			t.Errorf("%s: a ref that isn't there is", dir)
		}
		if !r.Verify(ctx, "refs/remotes/origin/main") || !r.Verify(ctx, "HEAD") {
			t.Errorf("%s: origin/main or HEAD isn't there", dir)
		}
		if got := r.DefaultBranch(ctx); got != "origin/main" {
			t.Errorf("%s: default branch %q", dir, got)
		}
		if got, err := r.Head(ctx); err != nil || got != head {
			t.Errorf("%s: HEAD %q, %v; want %s", dir, got, err, head)
		}
	}
	if n := runs(); n != 0 {
		t.Errorf("ran git %d times", n)
	}
}

// A reftable repo's refs aren't files: git is asked.
func TestRefsInAReftableRepoAskGit(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	g := &gittest.Repo{T: t, Dir: dir}
	if _, err := exec.Command("git", "init", "-q", "--ref-format=reftable", "-b", "main", dir).CombinedOutput(); err != nil {
		t.Skip("this git has no reftable")
	}
	g.Write(map[string]string{"a": "a\n"})
	g.Commit("You", "first")
	r := gitx.Repo{Dir: dir}
	if b, _ := r.Branch(ctx); b != "main" {
		t.Errorf("branch %q", b)
	}
	if !r.HasBranch(ctx, "main") || r.HasBranch(ctx, "nope") || !r.Verify(ctx, "HEAD") {
		t.Error("reftable refs read wrong")
	}
	if got, err := r.Head(ctx); err != nil || got != strings.TrimSpace(g.Git("rev-parse", "HEAD")) {
		t.Errorf("HEAD %q, %v", got, err)
	}
}
