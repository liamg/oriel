package host

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/gitx/gittest"
	"github.com/liamg/oriel/host/hostapi"
)

// githubRepo is a fixture checkout whose origin is https://github.com/acme/<name>.git, answered by a bare repo on
// disk (git's url.insteadOf), with main pushed; upstream is another clone that moves main on.
func githubRepo(t *testing.T, name string, files map[string]string) (checkout, upstream *gittest.Repo) {
	t.Helper()
	root := t.TempDir()
	bare := filepath.Join(root, "origins", "acme", name+".git")
	checkout = &gittest.Repo{T: t, Dir: filepath.Join(root, name), When: time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)}
	if err := os.MkdirAll(checkout.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	checkout.Git("init", "-q", "--bare", "-b", "main", bare)
	checkout.Git("init", "-q", "-b", "main")
	checkout.Write(files)
	checkout.Commit("Ada", "first")
	checkout.Git("remote", "add", "origin", "https://github.com/acme/"+name+".git")
	checkout.Git("config", "url."+filepath.Join(root, "origins", "acme")+"/.insteadOf", "https://github.com/acme/")
	checkout.Git("push", "-q", "origin", "main")
	checkout.Git("fetch", "-q", "origin")
	checkout.Git("remote", "set-head", "origin", "main")
	upstream = &gittest.Repo{T: t, Dir: filepath.Join(root, "upstream-"+name), When: checkout.When}
	checkout.Git("clone", "-q", bare, upstream.Dir)
	return checkout, upstream
}

func (r *rig) ship(id core.SessionID, fresh bool) map[string]hostapi.Ship {
	r.t.Helper()
	ss, err := r.w.code.ShipRead(context.Background(), hostapi.ShipReq{Session: id, Fresh: fresh})
	if err != nil {
		r.t.Fatal(err)
	}
	out := map[string]hostapi.Ship{}
	for _, s := range ss {
		out[s.Project] = s
	}
	return out
}

// Flows tested against fixture repos and a fake GitHub: a flight checklist per project (uncommitted → behind base →
// unpushed → PR → checks), and multiple projects side by side, with a merge order.
func TestShipFlowAcrossProjects(t *testing.T) {
	r := newRig(t)
	api, apiUp := githubRepo(t, "api", map[string]string{
		"limiter.go":                       "package limiter\n\nfunc Allow() bool {\n\treturn true\n}\n",
		".github/CODEOWNERS":               "*  @acme/platform-team\n*.go  @jkowalski\n",
		".github/pull_request_template.md": "## What\n\n## Why\n",
	})
	web, _ := githubRepo(t, "web", map[string]string{"index.html": "<html></html>\n"})
	id := r.start(core.SessionSpec{Kind: core.KindWork, Prompt: "Back off on 429", Ticket: "ENG-2231", Provider: "fake",
		Repos: []core.RepoID{core.RepoID(api.Dir), core.RepoID(web.Dir)}})
	se := r.session(id)
	dirs := map[string]string{}
	for _, p := range se.Projects {
		dirs[p.Name] = p.Dir
	}
	ctx := context.Background()

	s := r.ship(id, true)
	a := s["api"]
	if a.Origin != "https://github.com/acme/api.git" || !a.HasOrigin || a.Base != "main" || a.Branch != se.Branch || len(a.Files) != 0 || a.Commits != 0 {
		t.Fatalf("a fresh project: %+v", a)
	}
	if a.Dir != dirs["api"] {
		t.Errorf("dir %q, want %q", a.Dir, dirs["api"])
	}

	// The agent drafts a commit message; it shows with who drafted it.
	ag := r.agent()
	ag.Call(t, "commit_draft", map[string]any{"message": "feat(api): back off on 429", "project": "api"})
	ag.Call(t, "pr_draft", map[string]any{"title": "feat(search): back off on 429", "body": "## What\nRetry-After.\n", "project": "api"})
	s = r.ship(id, false)
	if d := s["api"].CommitDraft; d.Body != "feat(api): back off on 429" || d.By != "fake" {
		t.Errorf("commit draft %+v", d)
	}
	if d := s["api"].PRDraft; d.Title != "feat(search): back off on 429" || d.Body != "## What\nRetry-After." || d.By != "fake" {
		t.Errorf("PR draft %+v", d)
	}

	// Uncommitted → committed: the draft it used goes.
	if err := os.WriteFile(filepath.Join(dirs["api"], "limiter.go"), []byte("package limiter\n\nfunc Allow() bool {\n\treturn false\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirs["api"], "retry.go"), []byte("package limiter\n\nconst Retry = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s = r.ship(id, false)
	if fs := s["api"].Files; len(fs) != 2 || fs[0].Path != "limiter.go" || fs[0].Add != 1 || fs[0].Del != 1 || fs[1].Code != "?" {
		t.Fatalf("uncommitted %+v", fs)
	}
	if _, err := r.w.code.ShipCommit(ctx, hostapi.ShipCommitReq{Session: id, Project: "api", Message: "feat(api): back off on 429", Files: []string{"limiter.go"}}); err != nil {
		t.Fatal(err)
	}
	s = r.ship(id, false)
	a = s["api"]
	if len(a.Files) != 1 || a.Commits != 1 || len(a.Unpushed) != 1 || a.Unpushed[0].Subject != "feat(api): back off on 429" || !a.CommitDraft.Empty() {
		t.Fatalf("after committing one file: %+v", a)
	}
	if !slices.Equal(a.Changed, []string{"limiter.go"}) {
		t.Errorf("the branch's change: %q", a.Changed)
	}
	if _, err := r.w.code.ShipCommit(ctx, hostapi.ShipCommitReq{Session: id, Project: "api", Message: "test(api): retry"}); err != nil {
		t.Fatal(err)
	}

	// Behind its base: a fresh read fetches, and Sync rebases.
	apiUp.Write(map[string]string{"README": "docs\n"})
	apiUp.Commit("Bo", "docs")
	apiUp.Git("push", "-q", "origin", "main")
	if a = r.ship(id, true)["api"]; a.Behind != 1 || len(a.Conflicts) != 0 {
		t.Fatalf("behind main: %d, conflicts %q", a.Behind, a.Conflicts)
	}
	if err := r.w.code.ShipSync(ctx, hostapi.ShipRef{Session: id, Project: "api"}); err != nil {
		t.Fatal(err)
	}
	if a = r.ship(id, false)["api"]; a.Behind != 0 || a.Commits != 2 || !a.Synced.Equal(r.now()) {
		t.Fatalf("after Sync: %+v", a)
	}

	// Push, then raise as a draft with the reviewers CODEOWNERS names.
	if err := r.w.code.ShipPush(ctx, hostapi.ShipRef{Session: id, Project: "api"}); err != nil {
		t.Fatal(err)
	}
	if a = r.ship(id, false)["api"]; !a.Pushed || len(a.Unpushed) != 0 {
		t.Fatalf("after Push: %+v", a)
	}
	if out := apiUp.Git("ls-remote", "origin", se.Branch); !strings.Contains(out, se.Branch) {
		t.Fatalf("origin hasn't got %s: %q", se.Branch, out)
	}
	// A PR is raised from the session's branch, which the host names for every code host.
	if b, err := r.w.code.ShipBranch(ctx, hostapi.ShipRef{Session: id, Project: "api"}); err != nil || b != se.Branch {
		t.Fatalf("api raises from %q, %v; want %s", b, err, se.Branch)
	}

	// Only the session's branch is pushed.
	(&gittest.Repo{T: t, Dir: dirs["web"]}).Git("checkout", "-q", "-b", "elsewhere")
	if err := r.w.code.ShipPush(ctx, hostapi.ShipRef{Session: id, Project: "web"}); err == nil || !strings.Contains(err.Error(), "only pushes") {
		t.Errorf("pushing another branch: %v", err)
	}
	if _, err := r.w.code.ShipBranch(ctx, hostapi.ShipRef{Session: id, Project: "web"}); err == nil || !strings.Contains(err.Error(), "raises PRs") {
		t.Errorf("raising from another branch: %v", err)
	}

	// A draft the user writes is theirs.
	if err := r.w.code.ShipDraft(ctx, hostapi.DraftReq{Session: id, Project: "web", Kind: "commit", Body: "fix(web): mine"}); err != nil {
		t.Fatal(err)
	}
	if d := r.ship(id, false)["web"].CommitDraft; d.Body != "fix(web): mine" || d.By != "you" {
		t.Errorf("the user's draft: %+v", d)
	}
}

// A rebase that would conflict is predicted, and Sync undoes it and says where.
func TestShipSyncConflicts(t *testing.T) {
	r := newRig(t)
	api, up := githubRepo(t, "api", map[string]string{"limiter.go": "package limiter\n\nvar n = 1\n"})
	id := r.start(core.SessionSpec{Kind: core.KindWork, Prompt: "n", Repos: []core.RepoID{core.RepoID(api.Dir)}})
	p, _ := r.session(id).Primary()
	if err := os.WriteFile(filepath.Join(p.Dir, "limiter.go"), []byte("package limiter\n\nvar n = 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := r.w.code.ShipCommit(ctx, hostapi.ShipCommitReq{Session: id, Project: p.Name, Message: "two"}); err != nil {
		t.Fatal(err)
	}
	up.Write(map[string]string{"limiter.go": "package limiter\n\nvar n = 3\n"})
	up.Commit("Bo", "three")
	up.Git("push", "-q", "origin", "main")
	if a := r.ship(id, true)[p.Name]; a.Behind != 1 || !slices.Equal(a.Conflicts, []string{"limiter.go"}) {
		t.Fatalf("predicted %+v", a)
	}
	err := r.w.code.ShipSync(ctx, hostapi.ShipRef{Session: id, Project: p.Name})
	if err == nil || !strings.Contains(err.Error(), "conflicts in limiter.go") {
		t.Fatalf("sync = %v", err)
	}
	if a := r.ship(id, false)[p.Name]; a.Behind != 1 || a.Commits != 1 || len(a.Files) != 0 {
		t.Fatalf("a conflicting sync wasn't undone: %+v", a)
	}
}

// A direct session is the user's own checkout: it ships from the branch it's on now, whichever they switched to.
func TestShipDirectFollowsTheCheckout(t *testing.T) {
	r := newRig(t)
	blog, up := githubRepo(t, "blog", map[string]string{"post.md": "# One\n"})
	id := r.start(core.SessionSpec{Kind: core.KindDirect, Dir: blog.Dir})
	p, _ := r.session(id).Primary()
	if p.Branch != "main" {
		t.Fatalf("started on %q", p.Branch)
	}
	blog.Git("switch", "-q", "-c", "two")
	if err := os.WriteFile(filepath.Join(blog.Dir, "post.md"), []byte("# Two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := r.w.code.ShipCommit(ctx, hostapi.ShipCommitReq{Session: id, Project: p.Name, Message: "docs: two"}); err != nil {
		t.Fatal(err)
	}
	if s := r.ship(id, false)[p.Name]; s.Branch != "two" || s.Base != "main" || s.Commits != 1 {
		t.Fatalf("after switching: %+v", s)
	}
	if err := r.w.code.ShipPush(ctx, hostapi.ShipRef{Session: id, Project: p.Name}); err != nil {
		t.Fatal(err)
	}
	if out := up.Git("ls-remote", "origin", "two"); !strings.Contains(out, "refs/heads/two") {
		t.Fatalf("origin hasn't got two: %q", out)
	}
	if b, err := r.w.code.ShipBranch(ctx, hostapi.ShipRef{Session: id, Project: p.Name}); err != nil || b != "two" {
		t.Errorf("raises its PR from %q, %v; want two", b, err)
	}
	blog.Git("switch", "-q", "--detach")
	if err := r.w.code.ShipPush(ctx, hostapi.ShipRef{Session: id, Project: p.Name}); err == nil {
		t.Error("pushed a detached HEAD")
	}
}

// A directory opened as it is, just git init'ed with files in it and no commit yet, reads as its branch with those
// files to commit, not a git error.
func TestShipReadsARepoWithNoCommitsYet(t *testing.T) {
	r := newRig(t)
	g := gittest.New(t)
	g.Write(map[string]string{"main.go": "package main\n"})
	id := r.start(core.SessionSpec{Kind: core.KindDirect, Dir: g.Dir})
	for name, s := range r.ship(id, false) {
		if s.GitError != "" {
			t.Errorf("%s: git error %q", name, s.GitError)
		}
		if s.Branch != "main" || len(s.Files) != 1 || s.Files[0].Path != "main.go" {
			t.Errorf("%s: on %q with files %+v, want main.go to commit on main", name, s.Branch, s.Files)
		}
	}
}

// A repo whose remote isn't named origin reads as having none to push to, with the remotes it has, so the reason
// can say so rather than that it has no remote at all.
func TestShipSaysWhichRemotesARepoHasWithoutOrigin(t *testing.T) {
	r := newRig(t)
	g := gittest.New(t)
	g.Write(map[string]string{"main.go": "package main\n"})
	g.Commit("Ada", "first")
	g.Git("remote", "add", "upstream", "https://github.com/acme/search-api.git")
	id := r.start(core.SessionSpec{Kind: core.KindDirect, Dir: g.Dir})
	for name, s := range r.ship(id, false) {
		if s.HasOrigin || !slices.Equal(s.Remotes, []string{"upstream"}) {
			t.Errorf("%s: remote %v with remotes %v, want none to push to and [upstream]", name, s.HasOrigin, s.Remotes)
		}
	}
}

// A checkout with a fork beside origin lists both, and a branch can be pushed to either and have its PR raised on
// either: a PR on the fork's own main is compared with the fork's main.
// spec/git-docs/branch.txt: "branch.<name>.pushRemote:: When on branch <name>, it overrides `branch.<name>.remote`
// for pushing."
func TestShipPicksWhereABranchIsPushedAndItsPRRaised(t *testing.T) {
	r := newRig(t)
	blog, _ := githubRepo(t, "blog", map[string]string{"post.md": "# One\n"})
	forks := t.TempDir()
	blog.Git("init", "-q", "--bare", "-b", "main", filepath.Join(forks, "blog.git"))
	blog.Git("remote", "add", "fork", "https://github.com/you/blog.git")
	blog.Git("config", "url."+forks+"/.insteadOf", "https://github.com/you/")
	blog.Write(map[string]string{"post.md": "# One, on the fork\n"})
	blog.Commit("You", "fork only")
	blog.Git("push", "-q", "fork", "main")
	blog.Git("switch", "-q", "-c", "two")
	id := r.start(core.SessionSpec{Kind: core.KindDirect, Dir: blog.Dir})
	p, _ := r.session(id).Primary()
	ctx := context.Background()

	s := r.ship(id, false)[p.Name]
	want := []hostapi.ShipRemote{{Name: "fork", URL: "https://github.com/you/blog.git"}, {Name: "origin", URL: "https://github.com/acme/blog.git"}}
	if !slices.Equal(s.Targets, want) || s.PushRemote != "origin" || s.PRRemote != "origin" || s.PRURL != "" {
		t.Fatalf("before picking: targets %v, push %q, PR %q at %q", s.Targets, s.PushRemote, s.PRRemote, s.PRURL)
	}
	if s.BaseAhead != 1 {
		t.Fatalf("main's fork-only commit isn't on origin: base ahead %d", s.BaseAhead)
	}
	if err := r.w.code.ShipSetRemotes(ctx, hostapi.RemotesReq{Session: id, Project: p.Name, Push: "fork", PR: "fork"}); err != nil {
		t.Fatal(err)
	}
	s = r.ship(id, true)[p.Name]
	if s.PushRemote != "fork" || s.PRRemote != "fork" || s.PRURL != "https://github.com/you/blog.git" || s.PushURL != "" {
		t.Fatalf("after picking the fork: %+v", s)
	}
	if s.Base != "main" || s.BaseAhead != 0 {
		t.Fatalf("against the fork's main: base %q, base ahead %d", s.Base, s.BaseAhead)
	}
	if got, err := r.w.code.ProjectRemote(ctx, hostapi.ShipRef{Session: id, Project: p.Name}); err != nil || got != "https://github.com/you/blog.git" {
		t.Errorf("the PR's remote is %q, %v", got, err)
	}
	if err := r.w.code.ShipSetRemotes(ctx, hostapi.RemotesReq{Session: id, Project: p.Name, Push: "gone"}); err == nil {
		t.Error("picked a remote the repo hasn't got")
	}
}
