package gitx

import (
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
	if len(head) >= 40 && strings.Trim(head, "0123456789abcdef") == "" {
		return "HEAD", true
	}
	return "", false
}
