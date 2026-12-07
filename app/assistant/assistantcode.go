package assistant

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/liamg/oriel/gitx"
	"github.com/liamg/oriel/internal/pathx"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/search"
)

// Ori reads code, never changes it: a registered checkout as it is on disk, or a session's worktree, confined to its
// root, without what git ignores or what looks like a secret.

const (
	maxReadLines  = 400
	maxCodeFiles  = 500
	maxCodeSearch = 100
)

// secretNames are files Ori never reads, by base name.
var secretNames = []string{".env", ".env.*", "*.pem", "*.key", "*.p12", "id_rsa*", "id_ed25519*", "id_ecdsa*", ".netrc", ".npmrc",
	".pypirc", "secrets.json", "credentials", "credentials.json", "*.keystore"}

func secretFile(p string) bool {
	base := path.Base(filepath.ToSlash(p))
	return slices.ContainsFunc(secretNames, func(g string) bool { ok, _ := path.Match(g, base); return ok })
}

func (x *Assistant) codeTools() []registry.AgentTool {
	where := "repo is a name from repos (its checkout as it is on disk); session is from sessions (its worktree, with its agent's work in progress); with neither, the session in front."
	return []registry.AgentTool{
		{Name: "code_search", ReadOnly: true, Reads: "code", Params: map[string]string{"query": "string", "repo": "string?", "session": "string?", "regex": "boolean?", "limit": "number?"},
			Run:  x.toolCodeSearch,
			Desc: "Search code for text (or a regular expression with regex), as Oriel's search does: the matching lines, with path and line. " + where},
		{Name: "code_read", ReadOnly: true, Reads: "code", Params: map[string]string{"path": "string", "repo": "string?", "session": "string?", "from": "number?", "lines": "number?"},
			Run:  x.toolCodeRead,
			Desc: fmt.Sprintf("Read a file's lines, from line from (1 by default), at most %d a call. path is relative to the root. ", maxReadLines) + where},
		{Name: "code_files", ReadOnly: true, Reads: "code", Params: map[string]string{"repo": "string?", "session": "string?", "glob": "string?"},
			Run:  x.toolCodeFiles,
			Desc: fmt.Sprintf("The files under the root that git doesn't ignore, at most %d; glob keeps those matching it (*.go, internal/**). ", maxCodeFiles) + where},
	}
}

// codeRoots are the directories a call reads: a repo's checkout, or a session's projects.
func (x *Assistant) codeRoots(ctx context.Context, p registry.Args) ([]codeRoot, error) {
	if name := p.Trimmed("repo"); name != "" {
		r, err := x.repo(ctx, name)
		if err != nil {
			return nil, err
		}
		return []codeRoot{{name: r.Name, dir: r.Path}}, nil
	}
	s, err := x.sessionOr(p.Trimmed("session"))
	if err != nil {
		return nil, err
	}
	var out []codeRoot
	for _, pr := range s.Projects {
		if pr.Dir != "" {
			out = append(out, codeRoot{name: pr.Name, dir: pr.Dir})
		}
	}
	if len(out) == 0 {
		return nil, errors.New("that session has no files yet")
	}
	return out, nil
}

type codeRoot struct{ name, dir string }

// prefix is how a path under the root is named when there's more than one root.
func prefix(roots []codeRoot, r codeRoot, rel string) string {
	if len(roots) == 1 {
		return rel
	}
	return r.name + "/" + rel
}

type codeMatch struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

func (x *Assistant) toolCodeSearch(ctx registry.Ctx, p registry.Args) (any, error) {
	q := p.Trimmed("query")
	if q == "" {
		return nil, errors.New("what should I search for?")
	}
	roots, err := x.codeRoots(ctx, p)
	if err != nil {
		return nil, err
	}
	if regex, _ := p["regex"].(bool); !regex {
		q = quoteMeta(q)
	}
	n := min(cmp.Or(p.Int("limit"), 50), maxCodeSearch)
	tools := cmp.Or(x.Tools, search.NewTools())
	out := []codeMatch{}
	for _, r := range roots {
		err := tools.Run(ctx, search.Query{Pattern: q, Dir: r.dir, IgnoreCase: true, Max: n - len(out)}, func(ms []search.Match) {
			for _, m := range ms {
				if len(out) < n && !secretFile(m.Path) {
					out = append(out, codeMatch{Path: prefix(roots, r, m.Path), Line: m.Line, Text: clip(m.Text, 240)})
				}
			}
		})
		if err != nil {
			return nil, err
		}
		if len(out) >= n {
			break
		}
	}
	return out, nil
}

// quoteMeta escapes q for PCRE2.
func quoteMeta(q string) string {
	var b strings.Builder
	for _, r := range q {
		if strings.ContainsRune(`\.+*?()|[]{}^$`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// resolve is path under one of roots, refused outside them, ignored or secret.
func (x *Assistant) resolve(ctx context.Context, roots []codeRoot, p string) (string, error) {
	p = filepath.ToSlash(strings.TrimPrefix(p, "./"))
	for _, r := range roots {
		rel := p
		if len(roots) > 1 {
			var ok bool
			if rel, ok = strings.CutPrefix(p, r.name+"/"); !ok {
				continue
			}
		}
		abs := filepath.Join(r.dir, filepath.FromSlash(rel))
		if filepath.IsAbs(p) {
			abs = filepath.Clean(p)
		}
		if !pathx.InsideResolved(abs, r.dir) {
			continue
		}
		if secretFile(abs) {
			return "", fmt.Errorf("%s looks like a secret: I don't read those", p)
		}
		files, err := gitx.Repo{Dir: r.dir}.Files(ctx)
		if err == nil {
			relp, _ := filepath.Rel(r.dir, abs)
			if !slices.Contains(files, filepath.ToSlash(relp)) {
				return "", fmt.Errorf("there's no %s, or git ignores it: read code_files", p)
			}
		}
		return abs, nil
	}
	return "", fmt.Errorf("%s isn't under the root: paths are relative to it", p)
}

type codeLines struct {
	Path  string `json:"path"`
	From  int    `json:"from"`
	To    int    `json:"to"`
	Total int    `json:"total"`
	Text  string `json:"text"`
}

func (x *Assistant) toolCodeRead(ctx registry.Ctx, p registry.Args) (any, error) {
	roots, err := x.codeRoots(ctx, p)
	if err != nil {
		return nil, err
	}
	abs, err := x.resolve(ctx, roots, p.Trimmed("path"))
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	if slices.Contains(b[:min(len(b), 8000)], 0) {
		return nil, errors.New("that's a binary file")
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	from := max(1, p.Int("from"))
	n := min(cmp.Or(p.Int("lines"), maxReadLines), maxReadLines)
	to := min(len(lines), from+n-1)
	if from > len(lines) {
		return nil, fmt.Errorf("it has %d lines", len(lines))
	}
	var sb strings.Builder
	for i := from; i <= to; i++ {
		fmt.Fprintf(&sb, "%d\t%s\n", i, lines[i-1])
	}
	return codeLines{Path: p.Trimmed("path"), From: from, To: to, Total: len(lines), Text: sb.String()}, nil
}

func (x *Assistant) toolCodeFiles(ctx registry.Ctx, p registry.Args) (any, error) {
	roots, err := x.codeRoots(ctx, p)
	if err != nil {
		return nil, err
	}
	glob := p.Trimmed("glob")
	out := []string{}
	for _, r := range roots {
		files, err := gitx.Repo{Dir: r.dir}.Files(ctx)
		if err != nil {
			return nil, fmt.Errorf("couldn't list %s: %w", r.name, err)
		}
		for _, f := range files {
			if secretFile(f) || glob != "" && !globMatch(glob, f) {
				continue
			}
			if out = append(out, prefix(roots, r, f)); len(out) == maxCodeFiles {
				return out, nil
			}
		}
	}
	return out, nil
}

// globMatch matches a path to a glob by its base name, or its whole path where ** is any number of directories.
func globMatch(glob, p string) bool {
	if !strings.Contains(glob, "/") {
		ok, _ := path.Match(glob, path.Base(p))
		return ok
	}
	if pre, post, ok := strings.Cut(glob, "**"); ok {
		if !strings.HasPrefix(p, pre) {
			return false
		}
		post = strings.TrimPrefix(post, "/")
		if post == "" {
			return true
		}
		rest := strings.TrimPrefix(p, pre)
		for {
			if globMatch(post, rest) {
				return true
			}
			_, after, ok := strings.Cut(rest, "/")
			if !ok {
				return false
			}
			rest = after
		}
	}
	ok, _ := path.Match(glob, p)
	return ok
}
