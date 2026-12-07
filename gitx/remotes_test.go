package gitx_test

import (
	"context"
	"slices"
	"testing"

	"github.com/liamg/oriel/gitx"
	"github.com/liamg/oriel/gitx/gittest"
)

// One git config answers every remote question: names as git remote lists them, keys in any case, pushurl over url,
// and a PR remote that names no remote is origin.
// spec/git-docs/branch.txt: "branch.<name>.pushRemote:: When on branch <name>, it overrides `branch.<name>.remote`
// for pushing."
func TestReadRemotes(t *testing.T) {
	ctx := context.Background()
	work, _ := flightFixture(t)
	work.Git("remote", "add", "zfork", "https://github.com/you/z.git")
	work.Git("remote", "add", "fork", "https://github.com/you/blog.git")
	work.Git("config", "remote.fork.pushurl", "https://github.com/you/blog-push.git")
	work.Git("config", "branch.feature.pushRemote", "fork")
	work.Git("config", "branch.feature.orielPrRemote", "gone")
	runs := gittest.CountGit(t)
	c, err := gitx.Repo{Dir: work.Dir}.ReadRemotes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n := runs(); n != 1 {
		t.Errorf("read with %d gits, want 1", n)
	}
	if got := c.Names(); !slices.Equal(got, []string{"fork", "origin", "zfork"}) {
		t.Errorf("names %v", got)
	}
	if got := c.PushRemote("feature"); got != "fork" {
		t.Errorf("feature pushes to %q", got)
	}
	if got := c.PRRemote("feature"); got != "origin" {
		t.Errorf("a PR remote that isn't one is %q, want origin", got)
	}
	if got := c.PushURL("feature"); got != "https://github.com/you/blog-push.git" {
		t.Errorf("push URL %q", got)
	}
	if got := c.PushRemote("main"); got != "origin" {
		t.Errorf("main pushes to %q", got)
	}
	work.Git("config", "remote.pushDefault", "zfork")
	if got := (gitx.Repo{Dir: work.Dir}).PushRemote(ctx, "main"); got != "zfork" {
		t.Errorf("with remote.pushDefault, main pushes to %q", got)
	}
}
