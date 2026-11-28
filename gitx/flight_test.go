package gitx_test

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/liamg/oriel/gitx"
	"github.com/liamg/oriel/gitx/gittest"
)

// flightFixture is a clone of a bare origin with main pushed, on branch feature cut from it, and a second clone
// ("upstream") that moves main on.
func flightFixture(t *testing.T) (work, upstream *gittest.Repo) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_SYSTEM", "/dev/null")
	t.Setenv("GIT_AUTHOR_NAME", "You")
	t.Setenv("GIT_AUTHOR_EMAIL", "you@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "You")
	t.Setenv("GIT_COMMITTER_EMAIL", "you@example.com")
	origin := filepath.Join(t.TempDir(), "origin.git")
	seed := gittest.New(t)
	seed.Git("init", "-q", "--bare", "-b", "main", origin)
	seed.Write(map[string]string{"limiter.go": "package limiter\n\nfunc Allow() bool {\n\treturn true\n}\n", "README": "hi\n"})
	seed.Commit("Seed", "first")
	seed.Git("remote", "add", "origin", origin)
	seed.Git("push", "-q", "origin", "main")
	work = &gittest.Repo{T: t, Dir: filepath.Join(t.TempDir(), "work"), When: seed.When}
	seed.Git("clone", "-q", origin, work.Dir)
	work.Git("checkout", "-q", "-b", "feature")
	upstream = seed
	return work, upstream
}

// A flight checklist per project: uncommitted → behind base → unpushed → PR. Read against a fixture repo.
func TestFlightReadsEachStep(t *testing.T) {
	ctx := context.Background()
	work, upstream := flightFixture(t)
	r := gitx.Repo{Dir: work.Dir}

	f, err := r.Flight(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	if f.Branch != "feature" || f.Base != "origin/main" || len(f.Uncommitted) != 0 || f.Behind != 0 || len(f.Commits) != 0 || f.Pushed {
		t.Fatalf("a fresh branch: %+v", f)
	}

	work.Write(map[string]string{"limiter.go": "package limiter\n\nfunc Allow() bool {\n\treturn false\n}\n", "new.go": "package limiter\n\nvar x = 1\n"})
	work.Git("add", "limiter.go")
	work.Write(map[string]string{"limiter.go": "package limiter\n\nfunc Allow() bool {\n\treturn false // now\n}\n\nfunc Take() {}\n"})
	f, _ = r.Flight(ctx, "main")
	var got []string
	for _, fs := range f.Uncommitted {
		got = append(got, fs.Path+" "+string(fs.Code)+" +"+itoa(fs.Add)+" -"+itoa(fs.Del))
	}
	// Staged and unstaged count once, against HEAD, as git diff HEAD --numstat counts them.
	ns := strings.Fields(work.Git("diff", "HEAD", "--numstat", "--", "limiter.go"))
	if want := []string{"limiter.go M +" + ns[0] + " -" + ns[1], "new.go ? +3 -0"}; !slices.Equal(got, want) {
		t.Fatalf("uncommitted = %q, want %q", got, want)
	}

	if _, err := r.Commit(ctx, "feat: take\n\nTakes one.\nThen another.", gitx.CommitOpts{Paths: []string{"limiter.go"}}); err != nil {
		t.Fatal(err)
	}
	f, _ = r.Flight(ctx, "main")
	if len(f.Uncommitted) != 1 || f.Uncommitted[0].Path != "new.go" {
		t.Fatalf("committing one path left %+v", f.Uncommitted)
	}
	if len(f.Commits) != 1 || f.Commits[0].Subject != "feat: take" || f.Commits[0].Body != "Takes one.\nThen another." || len(f.Unpushed) != 1 || f.Pushed {
		t.Fatalf("one commit, not pushed: %+v", f)
	}

	if err := r.Push(ctx, "feature"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Commit(ctx, "test: more", gitx.CommitOpts{All: true}); err != nil {
		t.Fatal(err)
	}
	f, _ = r.Flight(ctx, "main")
	if !f.Pushed || len(f.Commits) != 2 || len(f.Unpushed) != 1 || f.Unpushed[0].Subject != "test: more" || len(f.Uncommitted) != 0 {
		t.Fatalf("pushed one, then another: %+v", f)
	}

	// main moves on: a change that doesn't touch the branch's lines, then one that does.
	upstream.Write(map[string]string{"README": "hello\n"})
	upstream.Commit("Other", "docs")
	upstream.Git("push", "-q", "origin", "main")
	if err := r.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	f, _ = r.Flight(ctx, "main")
	if f.Behind != 1 || len(f.Conflicts) != 0 {
		t.Fatalf("behind by a clean commit: %d, conflicts %q", f.Behind, f.Conflicts)
	}
	upstream.Write(map[string]string{"limiter.go": "package limiter\n\nfunc Allow() bool {\n\treturn !true\n}\n"})
	upstream.Commit("Other", "fix")
	upstream.Git("push", "-q", "origin", "main")
	if err := r.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	f, _ = r.Flight(ctx, "main")
	if f.Behind != 2 || !slices.Equal(f.Conflicts, []string{"limiter.go"}) {
		t.Fatalf("behind by a conflicting commit: %d, conflicts %q", f.Behind, f.Conflicts)
	}

	// The rebase conflicts, says where, and is undone.
	head, _ := r.Head(ctx)
	err = r.Rebase(ctx, f.Base)
	if !errors.Is(err, gitx.ErrConflict) || !strings.Contains(err.Error(), "limiter.go") {
		t.Fatalf("rebase = %v", err)
	}
	if now, _ := r.Head(ctx); now != head {
		t.Fatalf("a conflicting rebase wasn't undone: %s → %s", head, now)
	}
	if dirty, err := r.Dirty(ctx); dirty || err != nil {
		t.Fatalf("a conflicting rebase left the tree dirty %v, %v", dirty, err)
	}
}

// Sync: a clean rebase carries uncommitted work over and leaves the branch up to date.
func TestRebaseCarriesWorkOver(t *testing.T) {
	ctx := context.Background()
	work, upstream := flightFixture(t)
	r := gitx.Repo{Dir: work.Dir}
	work.Write(map[string]string{"a.go": "package a\n"})
	work.Commit("You", "feat: a")
	work.Write(map[string]string{"b.go": "package b\n"})
	upstream.Write(map[string]string{"README": "hello\n"})
	upstream.Commit("Other", "docs")
	upstream.Git("push", "-q", "origin", "main")
	if err := r.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.Rebase(ctx, "origin/main"); err != nil {
		t.Fatal(err)
	}
	f, _ := r.Flight(ctx, "main")
	if f.Behind != 0 || len(f.Commits) != 1 || len(f.Uncommitted) != 1 || f.Uncommitted[0].Path != "b.go" {
		t.Fatalf("after the rebase: %+v", f)
	}
}

// A rebase replaces what origin's branch has; Push then replaces it too, with a lease: only while origin still has
// what the branch was rebased from, so a push from elsewhere since is never lost.
func TestPushAfterRebase(t *testing.T) {
	ctx := context.Background()
	work, upstream := flightFixture(t)
	r := gitx.Repo{Dir: work.Dir}
	work.Write(map[string]string{"a.go": "package a\n"})
	work.Commit("You", "feat: a")
	if err := r.Push(ctx, "feature"); err != nil {
		t.Fatal(err)
	}
	upstream.Write(map[string]string{"README": "hello\n"})
	upstream.Commit("Other", "docs")
	upstream.Git("push", "-q", "origin", "main")
	if err := r.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.Rebase(ctx, "origin/main"); err != nil {
		t.Fatal(err)
	}
	f, _ := r.Flight(ctx, "main")
	if f.Replaced != 1 || len(f.Unpushed) != 2 {
		t.Fatalf("after the rebase: replaced %d, unpushed %d; want 1 and 2 (the rebased commit and main's)", f.Replaced, len(f.Unpushed))
	}
	if err := r.Push(ctx, "feature"); err != nil {
		t.Fatalf("pushing the rebased branch: %v", err)
	}
	if f, _ = r.Flight(ctx, "main"); f.Replaced != 0 || len(f.Unpushed) != 0 {
		t.Fatalf("after the push: replaced %d, unpushed %d", f.Replaced, len(f.Unpushed))
	}

	// Someone else pushes to the branch, and a fetch brings it in unseen: the branch, rewritten again, isn't pushed over it.
	upstream.Git("fetch", "-q", "origin")
	upstream.Git("checkout", "-q", "-b", "feature", "origin/feature")
	upstream.Write(map[string]string{"theirs.go": "package theirs\n"})
	upstream.Commit("Other", "feat: theirs")
	upstream.Git("push", "-q", "origin", "feature")
	work.Git("commit", "-q", "--amend", "-m", "feat: a, amended")
	if err := r.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.Push(ctx, "feature"); err == nil {
		t.Fatal("pushed over a commit the branch never had")
	}
	if got := strings.TrimSpace(upstream.Git("log", "-1", "--format=%s", "origin/feature")); got != "feat: theirs" {
		t.Fatalf("origin's branch is %q", got)
	}
}

// spec/git-docs/remote.txt: "remote.pushDefault:: The remote to push to by default. Overrides `branch.<name>.remote`
// for all branches, and is overridden by `branch.<name>.pushRemote` for specific branches."
func TestPushGoesToThePushRemote(t *testing.T) {
	ctx := context.Background()
	work, upstream := flightFixture(t)
	r := gitx.Repo{Dir: work.Dir}
	if got := r.PushRemote(ctx, "feature"); got != "origin" {
		t.Fatalf("with no push remote set: %q", got)
	}
	if got := r.PushURL(ctx, "feature"); got != "" {
		t.Fatalf("pushing to origin has no push URL of its own: %q", got)
	}
	fork := filepath.Join(t.TempDir(), "fork.git")
	upstream.Git("init", "-q", "--bare", "-b", "main", fork)
	work.Git("remote", "add", "fork", fork)
	work.Git("config", "remote.pushDefault", "fork")
	if got := r.PushRemote(ctx, "feature"); got != "fork" {
		t.Fatalf("remote.pushDefault=fork: %q", got)
	}
	if got := r.PushURL(ctx, "feature"); got != fork {
		t.Fatalf("the fork's URL is %q, want %q", got, fork)
	}

	work.Write(map[string]string{"a.go": "package a\n"})
	work.Commit("You", "feat: a")
	if err := r.Push(ctx, "feature"); err != nil {
		t.Fatal(err)
	}
	forkRepo := &gittest.Repo{T: t, Dir: fork}
	if got := strings.TrimSpace(forkRepo.Git("log", "-1", "--format=%s", "feature")); got != "feat: a" {
		t.Fatalf("the fork's branch is %q", got)
	}
	upstream.Git("fetch", "-q", "origin")
	if strings.Contains(upstream.Git("branch", "-r"), "origin/feature") {
		t.Fatal("pushed to origin, not the fork")
	}
	f, err := r.Flight(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	if !f.Pushed || len(f.Unpushed) != 0 || f.Base != "origin/main" {
		t.Fatalf("after pushing to the fork: %+v", f)
	}

	// A commit pushed to the fork's branch from elsewhere is seen after a fetch.
	other := &gittest.Repo{T: t, Dir: filepath.Join(t.TempDir(), "other"), When: upstream.When}
	upstream.Git("clone", "-q", "-b", "feature", fork, other.Dir)
	other.Write(map[string]string{"b.go": "package b\n"})
	other.Commit("Other", "feat: b")
	other.Git("push", "-q", "origin", "feature")
	if err := r.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	if out := work.Git("rev-list", "--count", "HEAD..fork/feature"); strings.TrimSpace(out) != "1" {
		t.Fatalf("the fork's new commit wasn't fetched: %s", out)
	}

	// spec/git-docs/branch.txt: "branch.<name>.pushRemote:: When on branch <name>, it overrides
	// `branch.<name>.remote` for pushing. It also overrides `remote.pushDefault` for pushing from branch <name>."
	work.Git("config", "branch.feature.pushRemote", "origin")
	if got := r.PushRemote(ctx, "feature"); got != "origin" {
		t.Fatalf("branch.feature.pushRemote=origin over remote.pushDefault=fork: %q", got)
	}
}

// A branch can raise its PR on a remote other than origin (a fork's own main): Oriel keeps that remote in
// branch.<name>.orielPrRemote, beside git's branch.<name>.pushRemote, and the branch is compared with that remote's
// base.
func TestTheBranchsPRRemote(t *testing.T) {
	ctx := context.Background()
	work, upstream := flightFixture(t)
	r := gitx.Repo{Dir: work.Dir}
	if got := r.PRRemote(ctx, "feature"); got != "origin" {
		t.Fatalf("with none set: %q", got)
	}
	fork := filepath.Join(t.TempDir(), "fork.git")
	upstream.Git("init", "-q", "--bare", "-b", "main", fork)
	work.Git("remote", "add", "fork", fork)
	work.Git("push", "-q", "fork", "origin/main:refs/heads/main")
	forkSeed := &gittest.Repo{T: t, Dir: filepath.Join(t.TempDir(), "seed"), When: upstream.When}
	upstream.Git("clone", "-q", fork, forkSeed.Dir)
	forkSeed.Write(map[string]string{"FORK": "only on the fork\n"})
	forkSeed.Commit("You", "fork only")
	forkSeed.Git("push", "-q", "origin", "main")

	if err := r.SetBranchRemotes(ctx, "feature", "fork", "fork"); err != nil {
		t.Fatal(err)
	}
	if push, pr := r.PushRemote(ctx, "feature"), r.PRRemote(ctx, "feature"); push != "fork" || pr != "fork" {
		t.Fatalf("after setting both to fork: push %q, PR %q", push, pr)
	}
	if got := r.RemoteURL(ctx, "fork"); got != fork {
		t.Fatalf("fork's URL is %q", got)
	}
	if err := r.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	f, err := r.Flight(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	if f.Base != "fork/main" || f.Behind != 1 {
		t.Fatalf("against the fork's main: base %q, behind %d", f.Base, f.Behind)
	}
	if f, err = r.Flight(ctx, ""); err != nil || f.Base != "fork/main" {
		t.Fatalf("with no base named, against the fork's default: %+v, %v", f, err)
	}
	// A base set for the worktree (a review's PR base) stands over the PR remote's default.
	if err := r.SetBase(ctx, "origin/main"); err != nil {
		t.Fatal(err)
	}
	if f, err = r.Flight(ctx, ""); err != nil || f.Base != "origin/main" {
		t.Fatalf("with a base set: %+v, %v", f, err)
	}
	if err := r.SetBase(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if got := r.PushURL(ctx, "feature"); got != "" {
		t.Fatalf("pushed where its PR is raised, the push URL is %q", got)
	}
	// Pushed to origin, PR on the fork: the PR's head is origin's branch, so its URL is named.
	if err := r.SetBranchRemotes(ctx, "feature", "origin", ""); err != nil {
		t.Fatal(err)
	}
	if got, want := r.PushURL(ctx, "feature"), r.RemoteURL(ctx, "origin"); got != want {
		t.Fatalf("pushed to origin for a PR on the fork: push URL %q, want %q", got, want)
	}

	// Back to origin for both: the settings are taken off, so git's own defaults apply again.
	if err := r.SetBranchRemotes(ctx, "feature", "origin", "origin"); err != nil {
		t.Fatal(err)
	}
	if out := work.Git("config", "--list"); strings.Contains(out, "branch.feature.pushremote") || strings.Contains(out, "branch.feature.orielprremote") {
		t.Fatalf("settings left behind:\n%s", out)
	}
	if f, _ = r.Flight(ctx, "main"); f == nil || f.Base != "origin/main" {
		t.Fatalf("back on origin: %+v", f)
	}
	// With remote.pushDefault on the fork, origin has to be written down for the branch.
	work.Git("config", "remote.pushDefault", "fork")
	if err := r.SetBranchRemotes(ctx, "feature", "origin", ""); err != nil {
		t.Fatal(err)
	}
	if got := r.PushRemote(ctx, "feature"); got != "origin" {
		t.Fatalf("origin picked over remote.pushDefault=fork: %q", got)
	}
	if err := r.SetBranchRemotes(ctx, "feature", "gone", ""); err == nil {
		t.Fatal("set a push remote the repo hasn't got")
	}
}

// A push remote that isn't a remote's name (one that's gone, or a URL) leaves origin's fetch working.
func TestABadPushRemoteStillFetchesOrigin(t *testing.T) {
	for _, push := range []string{"gone", filepath.Join(t.TempDir(), "elsewhere.git")} {
		t.Run(filepath.Base(push), func(t *testing.T) {
			ctx := context.Background()
			work, upstream := flightFixture(t)
			r := gitx.Repo{Dir: work.Dir}
			work.Git("config", "remote.pushDefault", push)
			upstream.Write(map[string]string{"README": "hello\n"})
			upstream.Commit("Other", "docs")
			upstream.Git("push", "-q", "origin", "main")
			if err := r.Fetch(ctx); err != nil {
				t.Fatalf("fetch with push remote %q: %v", push, err)
			}
			f, err := r.Flight(ctx, "main")
			if err != nil {
				t.Fatal(err)
			}
			if f.Behind != 1 || f.Pushed {
				t.Fatalf("origin's commit wasn't fetched, or a branch with no remote counted as pushed: %+v", f)
			}
		})
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

// A draft is stale once the code moved on. The fingerprint follows the work tree's code, untracked files
// included, and one taken from the merge base holds still when that work is committed.
func TestFingerprintFollowsTheCode(t *testing.T) {
	ctx := context.Background()
	work, _ := flightFixture(t)
	r := gitx.Repo{Dir: work.Dir}
	fp := func(since string) string {
		t.Helper()
		s, err := r.Fingerprint(ctx, since)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	clean := fp("HEAD")
	work.Write(map[string]string{"limiter.go": "package limiter\n\nfunc Allow() bool {\n\treturn false\n}\n"})
	edited := fp("HEAD")
	if edited == clean || fp("HEAD") != edited {
		t.Fatalf("an edit: %s → %s (and again %s)", clean, edited, fp("HEAD"))
	}
	work.Write(map[string]string{"new.go": "package limiter\n"})
	untracked := fp("HEAD")
	work.Write(map[string]string{"new.go": "package limiter\n\nvar x = 1\n"})
	if untracked == edited || fp("HEAD") == untracked {
		t.Fatal("an untracked file's content doesn't count")
	}
	base := r.ForkPoint(ctx, "origin/main")
	if base == "" {
		t.Fatal("no merge base with origin/main")
	}
	before := fp(base)
	if _, err := r.Commit(ctx, "feat: x", gitx.CommitOpts{All: true}); err != nil {
		t.Fatal(err)
	}
	if after := fp(base); after != before {
		t.Errorf("committing moved the branch's fingerprint: %s → %s", before, after)
	}
	if fp("HEAD") != clean {
		t.Errorf("a clean tree after the commit fingerprints %s, want %s", fp("HEAD"), clean)
	}
}

// A repo with no commits yet (just git init, files written) is on its branch all the same: Branch names it, and
// Flight reads it with everything in it uncommitted, rather than failing on a HEAD with nothing to point at.
func TestARepoWithNoCommitsYetIsOnItsBranch(t *testing.T) {
	gittest.Isolate(t)
	g := gittest.New(t)
	g.Write(map[string]string{"main.go": "package main\n"})
	r := gitx.Repo{Dir: g.Dir}
	ctx := context.Background()
	if b, err := r.Branch(ctx); err != nil || b != "main" {
		t.Fatalf("Branch = %q, %v; want main", b, err)
	}
	f, err := r.Flight(ctx, "")
	if err != nil {
		t.Fatalf("Flight: %v", err)
	}
	if f.Branch != "main" || !slices.ContainsFunc(f.Uncommitted, func(fs gitx.FileState) bool { return fs.Path == "main.go" }) {
		t.Errorf("flight on %q with uncommitted %+v, want main.go on main", f.Branch, f.Uncommitted)
	}
	// Detached, it's still "HEAD", as it was.
	g.Commit("Ada", "first")
	g.Git("checkout", "-q", "--detach")
	if b, err := r.Branch(ctx); err != nil || b != "HEAD" {
		t.Errorf("detached: Branch = %q, %v; want HEAD", b, err)
	}
}
