package gitx

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"slices"
	"strings"
)

// Remotes is what the repo's config says of its remotes and branches, read with one git config.
type Remotes struct {
	vals  map[string]string // by key as git prints it: section and name lower-case, subsection as written
	names []string
}

// ReadRemotes reads the repo's remote. and branch. settings.
func (r Repo) ReadRemotes(ctx context.Context) (Remotes, error) {
	c := Remotes{vals: map[string]string{}}
	out, err := r.git(ctx, "config", "-z", "--get-regexp", `^(remote|branch)\.`)
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return c, nil // nothing set
	}
	if err != nil {
		return c, err
	}
	for _, e := range bytes.Split(out, []byte{0}) {
		key, val, _ := strings.Cut(string(e), "\n")
		if key == "" {
			continue
		}
		c.vals[key] = val
		if sub, ok := strings.CutPrefix(key, "remote."); ok {
			if i := strings.LastIndexByte(sub, '.'); i > 0 && !slices.Contains(c.names, sub[:i]) {
				c.names = append(c.names, sub[:i])
			}
		}
	}
	slices.Sort(c.names)
	return c, nil
}

func (c Remotes) get(section, sub, name string) string {
	return strings.TrimSpace(c.vals[section+"."+sub+"."+strings.ToLower(name)])
}

// Names are the remotes' names, sorted as git remote lists them.
func (c Remotes) Names() []string { return c.names }

// Has reports whether there's a remote of this name.
func (c Remotes) Has(name string) bool { return slices.Contains(c.names, name) }

// URL is a remote's URL as configured: url.<base>.insteadOf would rewrite it, hiding the host it names.
func (c Remotes) URL(name string) string { return c.get("remote", name, "url") }

// PushRemote is the remote branch is pushed to, as git chooses it: branch.<name>.pushRemote, then
// remote.pushDefault, then origin. A fork's checkout sets one so its branches go to the fork while origin stays
// the repo its PRs are raised on.
func (c Remotes) PushRemote(branch string) string {
	if name := c.get("branch", branch, "pushRemote"); name != "" {
		return name
	}
	if name := strings.TrimSpace(c.vals["remote.pushdefault"]); name != "" {
		return name
	}
	return "origin"
}

// PRRemote is the remote branch's pull request is raised on: branch.<name>.orielPrRemote when it names one of the
// repo's remotes (a fork, for a PR on its own main), else origin. Git has no setting of its own for it.
func (c Remotes) PRRemote(branch string) string {
	if branch != "" && branch != "HEAD" {
		if name := c.get("branch", branch, "orielPrRemote"); name != "" && c.Has(name) {
			return name
		}
	}
	return "origin"
}

// PushURL is the URL branch is pushed to when that isn't the remote its PR is raised on, as a fork's is: the PR's
// head is then named by that repo's owner. "" when they're the same.
func (c Remotes) PushURL(branch string) string {
	push := c.PushRemote(branch)
	if push == c.PRRemote(branch) {
		return ""
	}
	if !c.Has(push) {
		return push // a URL
	}
	if url := c.get("remote", push, "pushurl"); url != "" {
		return url
	}
	return c.URL(push)
}

// trackedPushRemote is branch's push remote when it's a remote of the repo's, so it has tracking refs to read; else
// "". A URL is a push remote git takes, but it has no refs here.
func (c Remotes) trackedPushRemote(branch string) string {
	if branch == "" || branch == "HEAD" {
		return ""
	}
	if push := c.PushRemote(branch); c.Has(push) {
		return push
	}
	return ""
}
