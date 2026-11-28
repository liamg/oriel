package gitx

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Flight is a branch on its way to a pull request: what it hasn't committed, how far its base has moved
// on, and what its push remote hasn't got.
type Flight struct {
	Branch      string
	Base        string      // the ref it's compared with: origin/main, else main
	Uncommitted []FileState // one per path: Working (staged and unstaged together, ± against HEAD) or Untracked
	Behind      int         // commits on Base that HEAD lacks
	Conflicts   []string    // files a rebase onto Base would conflict in
	Commits     []Commit    // HEAD's since Base, newest first
	Unpushed    []Commit    // of those, what the push remote's branch lacks: all of them before the first push
	Pushed      bool        // the push remote has the branch
	Replaced    int         // commits on the push remote's branch HEAD lacks: a rebase since the push rewrote them
}

// ErrConflict is a rebase that stopped on conflicts; it was undone.
var ErrConflict = errors.New("the rebase conflicts")

// FlightBase is the ref a branch based on base is compared with: its PR remote's, else origin's, when there is one.
func (r Repo) FlightBase(ctx context.Context, base string) string {
	base = strings.TrimPrefix(base, "origin/")
	br, _ := r.Branch(ctx)
	if base == "" {
		return r.defaultBase(ctx, br)
	}
	for _, remote := range slices.Compact([]string{r.PRRemote(ctx, br), "origin"}) {
		if r.Verify(ctx, "refs/remotes/"+remote+"/"+base) {
			return remote + "/" + base
		}
	}
	if r.Verify(ctx, "refs/heads/"+base) {
		return base
	}
	return ""
}

// defaultBase is the base a branch with none named is compared with: the worktree's set base, else its PR remote's
// default branch (that remote's HEAD, else the branch origin's default is named), else BaseRef's.
func (r Repo) defaultBase(ctx context.Context, branch string) string {
	ref := r.BaseRef(ctx, branch)
	pr := r.PRRemote(ctx, branch)
	if pr == "origin" || r.setBase(ctx) != "" {
		return ref
	}
	if out, err := r.git(ctx, "rev-parse", "--abbrev-ref", pr+"/HEAD"); err == nil {
		if got := strings.TrimSpace(string(out)); got != "" && got != pr+"/HEAD" {
			return got
		}
	}
	if name, ok := strings.CutPrefix(ref, "origin/"); ok && r.Verify(ctx, "refs/remotes/"+pr+"/"+name) {
		return pr + "/" + name
	}
	return ref
}

// Flight reads the branch's way to a pull request against base ("main"; "" for origin's default).
func (r Repo) Flight(ctx context.Context, base string) (*Flight, error) {
	f := &Flight{}
	var err error
	if f.Branch, err = r.Branch(ctx); err != nil {
		return nil, err
	}
	st, err := r.Status(ctx)
	if err != nil {
		return nil, err
	}
	counts, _ := r.numstat(ctx, "diff", "HEAD", "--numstat", "-z")
	for _, fs := range st.Files(Uncommitted) {
		if i := slices.IndexFunc(f.Uncommitted, func(o FileState) bool { return o.Path == fs.Path }); i >= 0 {
			if fs.Area == Staged {
				f.Uncommitted[i].Code = fs.Code
			}
			continue
		}
		if fs.Area != Untracked {
			fs.Add, fs.Del, fs.Area = 0, 0, Working
			counts.fill(&fs)
		}
		f.Uncommitted = append(f.Uncommitted, fs)
	}
	slices.SortFunc(f.Uncommitted, func(a, b FileState) int { return strings.Compare(a.Path, b.Path) })
	f.Base = r.FlightBase(ctx, base)
	if f.Base == "" || !r.Verify(ctx, "HEAD") {
		return f, nil
	}
	if out, err := r.git(ctx, "rev-list", "--count", "HEAD.."+f.Base); err == nil {
		f.Behind, _ = strconv.Atoi(strings.TrimSpace(string(out)))
	}
	if f.Behind > 0 {
		f.Conflicts = r.conflicts(ctx, f.Base)
	}
	f.Commits, _ = r.log(ctx, f.Base+"..HEAD")
	f.Unpushed = f.Commits
	push := r.trackedPushRemote(ctx, f.Branch)
	pushed := push + "/" + f.Branch
	if push != "" && r.Verify(ctx, "refs/remotes/"+pushed) {
		f.Pushed = true
		f.Unpushed, _ = r.log(ctx, pushed+"..HEAD")
		if out, err := r.git(ctx, "rev-list", "--count", "HEAD.."+pushed); err == nil {
			f.Replaced, _ = strconv.Atoi(strings.TrimSpace(string(out)))
		}
	}
	return f, nil
}

// log is the commits in a range, newest first.
func (r Repo) log(ctx context.Context, rng string) ([]Commit, error) {
	out, err := r.git(ctx, "log", "--format=%h%x00%an%x00%ct%x00%s%x00%b%x1e", rng)
	if err != nil {
		return nil, err
	}
	var cs []Commit
	for _, l := range strings.Split(string(out), "\x1e") {
		f := strings.SplitN(strings.TrimLeft(l, "\n"), "\x00", 5)
		if len(f) != 5 {
			continue
		}
		n, _ := strconv.ParseInt(f[2], 10, 64)
		cs = append(cs, Commit{Hash: f[0], Author: f[1], When: time.Unix(n, 0), Subject: f[3], Body: strings.TrimSpace(f[4])})
	}
	return cs, nil
}

// conflicts are the files merging onto would conflict in, read without touching the work tree (git merge-tree).
func (r Repo) conflicts(ctx context.Context, onto string) []string {
	_, files, _ := r.mergeTree(ctx, "HEAD", onto)
	return files
}

// CommitOpts say what a commit takes: what's staged when they name nothing, else Paths' changes or All of them.
type CommitOpts struct {
	Paths    []string // these paths' changes, staged or not, untracked files among them
	All      bool     // every change, untracked files too
	Trailers []string // "Verified-By: quiz", added as git commit --trailer adds them
}

// Commit commits what o says with message, as the repo's git identity has it (signed if git signs), and returns the
// new commit's hash.
func (r Repo) Commit(ctx context.Context, message string, o CommitOpts) (string, error) {
	if strings.TrimSpace(message) == "" {
		return "", errors.New("a commit needs a message")
	}
	if o.All || len(o.Paths) > 0 {
		add := []string{"add", "-A"}
		if !o.All {
			add = append(append(add, "--"), o.Paths...)
		}
		if _, err := r.git(ctx, add...); err != nil {
			return "", err
		}
	}
	paths := o.Paths
	if o.All {
		paths = nil
	}
	return r.commit(ctx, message, o.Trailers, paths)
}

// Push pushes HEAD to the branch on its push remote, and tracks it. A branch rebased since its last push replaces
// the remote's, with a lease: only while the remote's is still what was last fetched, and HEAD was made from it.
func (r Repo) Push(ctx context.Context, branch string) error {
	if branch == "" || branch == "HEAD" {
		return errors.New("nothing to push: no branch is checked out")
	}
	_, err := r.git(ctx, "push", "--quiet", "-u", "--force-with-lease=refs/heads/"+branch, "--force-if-includes", r.PushRemote(ctx, branch), "HEAD:refs/heads/"+branch)
	return err
}

// PushRemote is the remote branch is pushed to, as git chooses it: branch.<name>.pushRemote, then
// remote.pushDefault, then origin. A fork's checkout sets one so its branches go to the fork while origin stays
// the repo its PRs are raised on.
func (r Repo) PushRemote(ctx context.Context, branch string) string {
	for _, key := range []string{"branch." + branch + ".pushRemote", "remote.pushDefault"} {
		if out, err := r.git(ctx, "config", "--get", key); err == nil {
			if name := strings.TrimSpace(string(out)); name != "" {
				return name
			}
		}
	}
	return "origin"
}

// PushURL is the URL branch is pushed to when that isn't the remote its PR is raised on, as a fork's is: the PR's
// head is then named by that repo's owner. "" when they're the same.
func (r Repo) PushURL(ctx context.Context, branch string) string {
	push := r.PushRemote(ctx, branch)
	if push == r.PRRemote(ctx, branch) {
		return ""
	}
	if !r.HasRemote(ctx, push) {
		return push // a URL
	}
	// Read as configured: get-url would rewrite it by url.<base>.insteadOf, hiding the host it names.
	for _, key := range []string{"remote." + push + ".pushurl", "remote." + push + ".url"} {
		if out, err := r.git(ctx, "config", "--get", key); err == nil {
			return strings.TrimSpace(string(out))
		}
	}
	return ""
}

// PRRemote is the remote branch's pull request is raised on: branch.<name>.orielPrRemote when it names one of the
// repo's remotes (a fork, for a PR on its own main), else origin. Git has no setting of its own for it.
func (r Repo) PRRemote(ctx context.Context, branch string) string {
	if branch != "" && branch != "HEAD" {
		if out, err := r.git(ctx, "config", "--get", "branch."+branch+".orielPrRemote"); err == nil {
			if name := strings.TrimSpace(string(out)); name != "" && r.HasRemote(ctx, name) {
				return name
			}
		}
	}
	return "origin"
}

// SetBranchRemotes sets where branch is pushed and where its PR is raised, each one of the repo's remotes; "" leaves
// one as it is. A choice git's defaults already make (remote.pushDefault, origin) is left to them, not written down.
func (r Repo) SetBranchRemotes(ctx context.Context, branch, push, pr string) error {
	if branch == "" || branch == "HEAD" {
		return errors.New("no branch is checked out")
	}
	for _, set := range []struct {
		key, remote string
		resolve     func(context.Context, string) string
	}{{"pushRemote", push, r.PushRemote}, {"orielPrRemote", pr, r.PRRemote}} {
		if set.remote == "" {
			continue
		}
		if !r.HasRemote(ctx, set.remote) {
			return fmt.Errorf("there's no remote called %s", set.remote)
		}
		key := "branch." + branch + "." + set.key
		_, _ = r.git(ctx, "config", "--unset", key) // a key that isn't set is fine
		if set.resolve(ctx, branch) == set.remote {
			continue
		}
		if _, err := r.git(ctx, "config", key, set.remote); err != nil {
			return err
		}
	}
	return nil
}

// RemoteURL is a remote's URL as configured: url.<base>.insteadOf would rewrite it, hiding the host it names.
func (r Repo) RemoteURL(ctx context.Context, name string) string {
	out, err := r.git(ctx, "config", "--get", "remote."+name+".url")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// trackedPushRemote is branch's push remote when it's a remote of the repo's, so it has tracking refs to read; else
// "". A URL is a push remote git takes, but it has no refs here.
func (r Repo) trackedPushRemote(ctx context.Context, branch string) string {
	if branch == "" || branch == "HEAD" {
		return ""
	}
	if push := r.PushRemote(ctx, branch); r.HasRemote(ctx, push) {
		return push
	}
	return ""
}

// RenameBranch renames branch old to name, and stops it tracking old's upstream: its next push makes name on its push remote.
func (r Repo) RenameBranch(ctx context.Context, old, name string) error {
	if _, err := r.git(ctx, "check-ref-format", "--branch", name); err != nil {
		return fmt.Errorf("%q isn't a branch name git takes", name)
	}
	if r.Verify(ctx, "refs/heads/"+name) {
		return fmt.Errorf("there's a branch %s already", name)
	}
	if _, err := r.git(ctx, "branch", "-m", old, name); err != nil {
		return err
	}
	_, _ = r.git(ctx, "branch", "--unset-upstream", name)
	return nil
}

// Fetch brings origin's branches up to date, and the checked-out branch's push remote's when that isn't origin.
func (r Repo) Fetch(ctx context.Context) error {
	return r.fetchOrigin(ctx)
}

// FetchPrune is Fetch that also drops the remotes' branches that are gone from them.
func (r Repo) FetchPrune(ctx context.Context) error {
	return r.fetchOrigin(ctx, "--prune")
}

func (r Repo) fetchOrigin(ctx context.Context, flags ...string) error {
	if !r.HasRemote(ctx, "origin") {
		return errors.New("no remote called origin")
	}
	ctx, cancel := context.WithTimeout(ctx, FetchTimeout)
	defer cancel()
	fetch := append([]string{"fetch", "--quiet"}, flags...)
	if _, err := r.git(ctx, append(fetch, "origin")...); err != nil {
		return err
	}
	// The branch's own remotes say whether it's pushed and how far its PR's base has moved: a fork that can't be
	// reached mustn't fail the fetch.
	if branch, err := r.Branch(ctx); err == nil {
		for _, remote := range slices.Compact([]string{r.trackedPushRemote(ctx, branch), r.PRRemote(ctx, branch)}) {
			if remote != "" && remote != "origin" {
				_, _ = r.git(ctx, append(fetch, remote)...)
			}
		}
	}
	return nil
}

// Rebase puts the branch's commits on top of onto, carrying uncommitted work over. One that conflicts is undone,
// and the error wraps ErrConflict, naming the files.
func (r Repo) Rebase(ctx context.Context, onto string) error {
	if _, err := r.git(ctx, "-c", "core.editor=true", "rebase", "--autostash", "--quiet", onto); err != nil {
		files, _ := r.git(ctx, "diff", "--name-only", "--diff-filter=U")
		_, _ = r.git(ctx, "rebase", "--abort")
		if names := strings.Fields(string(files)); len(names) > 0 {
			return fmt.Errorf("%w in %s", ErrConflict, strings.Join(names, ", "))
		}
		return err
	}
	return nil
}

// Fingerprint names the code in the work tree as a change from since (HEAD, or where the branch left its base): each
// path that differs from it, tracked or not, and what it holds now. It moves when the code does; committing doesn't
// move one taken from a merge base.
func (r Repo) Fingerprint(ctx context.Context, since string) (string, error) {
	changed, err := r.git(ctx, "diff", "--name-only", "--no-renames", "-z", since)
	if err != nil {
		return "", err
	}
	untracked, err := r.git(ctx, "ls-files", "-o", "--exclude-standard", "-z")
	if err != nil {
		return "", err
	}
	paths := strings.Split(string(changed)+string(untracked), "\x00")
	slices.Sort(paths)
	h := sha256.New()
	for _, p := range slices.Compact(paths) {
		if p == "" {
			continue
		}
		_, _ = fmt.Fprintf(h, "\x00%s\x00", p)
		f, err := os.Open(filepath.Join(r.Dir, p))
		if err != nil {
			h.Write([]byte("\x00gone"))
			continue
		}
		_, _ = io.Copy(h, f)
		_ = f.Close()
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}
