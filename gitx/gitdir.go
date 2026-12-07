package gitx

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// gitDir is the repo's own git dir (a worktree's, not the clone's), found without running git: $GIT_DIR, else
// Dir/.git, else the dir a .git file names. ok is false when it can't be told so; ask git then.
func (r Repo) gitDir() (string, bool) {
	if dir, set := r.envVar("GIT_DIR"); set {
		return dir, filepath.IsAbs(dir)
	}
	dot := filepath.Join(r.Dir, ".git")
	fi, err := os.Stat(dot)
	if err != nil {
		return "", false
	}
	if fi.IsDir() {
		return dot, true
	}
	b, err := os.ReadFile(dot)
	if err != nil {
		return "", false
	}
	dir, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: ")
	if !ok || dir == "" {
		return "", false
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(r.Dir, dir)
	}
	return dir, true
}

// envVar is name as git run for r sees it: r.Env's last setting, else the process's.
func (r Repo) envVar(name string) (string, bool) {
	for i := len(r.Env) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(r.Env[i], name+"="); ok {
			return v, true
		}
	}
	return os.LookupEnv(name)
}

// headFile is the branch HEAD names, read from its file: "HEAD" when it's detached. ok is false for anything git
// should be asked about instead, such as a reftable repo's placeholder HEAD.
func (r Repo) headFile() (string, bool) {
	dir, ok := r.gitDir()
	if !ok {
		return "", false
	}
	b, err := os.ReadFile(filepath.Join(dir, "HEAD"))
	if err != nil {
		return "", false
	}
	head := strings.TrimSpace(string(b))
	if ref, ok := strings.CutPrefix(head, "ref: refs/heads/"); ok {
		return ref, ref != "" && ref != ".invalid"
	}
	if fullHash(head) {
		return "HEAD", true
	}
	return "", false
}

// commonDir is the clone's git dir, which a worktree shares: where its refs are kept.
func (r Repo) commonDir() (string, bool) {
	if dir, set := r.envVar("GIT_COMMON_DIR"); set {
		return dir, filepath.IsAbs(dir)
	}
	dir, ok := r.gitDir()
	if !ok {
		return "", false
	}
	b, err := os.ReadFile(filepath.Join(dir, "commondir"))
	if errors.Is(err, fs.ErrNotExist) {
		return dir, true
	}
	if err != nil {
		return "", false
	}
	common := strings.TrimSpace(string(b))
	if !filepath.IsAbs(common) {
		common = filepath.Join(dir, common)
	}
	return common, true
}

// refFile is a ref as git's files backend keeps it: a loose file, else a line of packed-refs. val is a hash, or
// "ref: <target>" for a symbolic ref. ok is false when git should be asked instead: a reftable repo, a per-worktree
// ref, or a name git might read differently.
func (r Repo) refFile(ref string) (val string, exists, ok bool) {
	if !plainRef(ref) {
		return "", false, false
	}
	dir, ok := r.commonDir()
	if !ok {
		return "", false, false
	}
	if _, err := os.Stat(filepath.Join(dir, "reftable")); !errors.Is(err, fs.ErrNotExist) {
		return "", false, false
	}
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(ref)))
	if err == nil {
		v := strings.TrimSpace(string(b))
		return v, true, fullHash(v) || strings.HasPrefix(v, "ref: refs/")
	}
	if fi, statErr := os.Stat(filepath.Join(dir, filepath.FromSlash(ref))); statErr == nil && !fi.IsDir() {
		return "", false, false // there, but unreadable
	}
	packed, err := os.ReadFile(filepath.Join(dir, "packed-refs"))
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, true
	}
	if err != nil {
		return "", false, false
	}
	for _, l := range strings.Split(string(packed), "\n") {
		if hash, name, found := strings.Cut(l, " "); found && name == ref && fullHash(hash) {
			return hash, true, true
		}
	}
	return "", false, true
}

// plainRef is a shared ref under refs/ whose name maps to a path as it is.
func plainRef(ref string) bool {
	if !strings.HasPrefix(ref, "refs/heads/") && !strings.HasPrefix(ref, "refs/remotes/") && !strings.HasPrefix(ref, "refs/tags/") {
		return false
	}
	if strings.Contains(ref, "..") || strings.Contains(ref, "//") || strings.HasSuffix(ref, "/") || strings.HasSuffix(ref, ".lock") {
		return false
	}
	for _, c := range ref {
		if c <= ' ' || c == 0x7f || strings.ContainsRune(`~^:?*[\@{`, c) {
			return false
		}
	}
	return true
}

// fullHash says s is a whole object name, as a ref file holds.
func fullHash(s string) bool {
	return (len(s) == 40 || len(s) == 64) && strings.Trim(s, "0123456789abcdef") == ""
}

// refExists says whether ref is there, read from files when it can be: ok is false when git should be asked.
func (r Repo) refExists(ref string) (exists, ok bool) {
	val, exists, ok := r.refFile(ref)
	if !ok || !exists {
		return exists, ok
	}
	if target, sym := strings.CutPrefix(val, "ref: "); sym {
		return r.refExists(target)
	}
	return true, true
}

// headHash is the commit HEAD names, read from files: "" with exists false on a branch with no commits yet. ok is
// false when git should be asked.
func (r Repo) headHash() (hash string, exists, ok bool) {
	dir, ok := r.gitDir()
	if !ok {
		return "", false, false
	}
	b, err := os.ReadFile(filepath.Join(dir, "HEAD"))
	if err != nil {
		return "", false, false
	}
	val := strings.TrimSpace(string(b))
	for range 5 {
		if fullHash(val) {
			return val, true, true
		}
		target, sym := strings.CutPrefix(val, "ref: ")
		if !sym {
			return "", false, false
		}
		if val, exists, ok = r.refFile(target); !ok || !exists {
			return "", exists, ok
		}
	}
	return "", false, false
}
