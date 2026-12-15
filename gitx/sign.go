package gitx

import (
	"context"
	"fmt"
	"strings"
)

// SignsCommits says git signs commits here: commit.gpgSign is true.
func (r Repo) SignsCommits(ctx context.Context) bool {
	out, _ := r.git(ctx, "config", "--type=bool", "--get", "commit.gpgSign")
	return strings.TrimSpace(string(out)) == "true"
}

// Unpushed are HEAD's commits that no remote-tracking branch has, nor a local branch but branch, newest first, each
// with whether it's signed.
func (r Repo) Unpushed(ctx context.Context, branch string) ([]SignedCommit, error) {
	out, err := r.git(ctx, "log", "--format=raw", "--no-decorate", "HEAD", "--not", "--remotes", "--exclude="+branch, "--branches", "--")
	if err != nil {
		return nil, err
	}
	return parseRawLog(string(out)), nil
}

// SignedCommit is a commit's hash and subject, and whether it carries a signature.
type SignedCommit struct {
	Hash, Subject string
	Signed        bool
}

// parseRawLog reads git log --format=raw: each commit's headers, a blank line, then its message indented.
func parseRawLog(out string) []SignedCommit {
	var cs []SignedCommit
	headers := false
	for line := range strings.SplitSeq(out, "\n") {
		if h, ok := strings.CutPrefix(line, "commit "); ok {
			cs = append(cs, SignedCommit{Hash: strings.TrimSpace(h)})
			headers = true
			continue
		}
		if len(cs) == 0 {
			continue
		}
		c := &cs[len(cs)-1]
		switch {
		case headers && line == "":
			headers = false
		case headers:
			if strings.HasPrefix(line, "gpgsig ") || strings.HasPrefix(line, "gpgsig-sha256 ") {
				c.Signed = true
			}
		case c.Subject == "" && strings.TrimSpace(line) != "":
			c.Subject = strings.TrimSpace(line)
		}
	}
	return cs
}

// UnsignedError is a push refused because git signs commits and some of what it would push aren't signed.
type UnsignedError struct{ Commits []SignedCommit }

func (e *UnsignedError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "not pushed: git signs commits here (commit.gpgSign), and %d of the branch's unpushed commits aren't signed:", len(e.Commits))
	for i, c := range e.Commits {
		if i == 5 {
			fmt.Fprintf(&b, " and %d more", len(e.Commits)-5)
			break
		}
		fmt.Fprintf(&b, " %s %s;", c.Hash[:min(7, len(c.Hash))], c.Subject)
	}
	return strings.TrimSuffix(b.String(), ";")
}

// CheckSigned is an UnsignedError when git signs commits here and any of branch's unpushed commits (Unpushed) isn't
// signed.
func (r Repo) CheckSigned(ctx context.Context, branch string) error {
	if !r.SignsCommits(ctx) {
		return nil
	}
	cs, err := r.Unpushed(ctx, branch)
	if err != nil {
		return err
	}
	var bad []SignedCommit
	for _, c := range cs {
		if !c.Signed {
			bad = append(bad, c)
		}
	}
	if len(bad) == 0 {
		return nil
	}
	return &UnsignedError{Commits: bad}
}
