package kit

import (
	"path/filepath"

	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/internal/pathx"
	"github.com/liamg/oriel/registry"
)

// AnchorPath is where an anchor's file is.
func AnchorPath(se core.SessionState, a *core.Anchor) string {
	if filepath.IsAbs(a.File) {
		return a.File
	}
	if a.Project == core.DocsProject {
		return filepath.Join(se.Dir, filepath.FromSlash(a.File))
	}
	return filepath.Join(ProjectDirOf(se, a.Project), filepath.FromSlash(a.File))
}

// ProjectDirOf is the work tree of a session's project by name: the primary project's when none has that name.
func ProjectDirOf(se core.SessionState, name string) string {
	p, _ := se.Primary()
	for _, q := range se.Projects {
		if q.Name == name && name != "" {
			p = q
		}
	}
	return p.Dir
}

// DiffArgs are diff.open's args for a file of a session's project, and its line when line isn't 0.
func DiffArgs(se core.SessionState, project, file string, line int) registry.Args {
	a := registry.Args{"root": ProjectDirOf(se, project), "file": file}
	if line > 0 {
		a["line"] = line
	}
	return a
}

// ProjectFileOf is the session's project work tree that holds path, and path in it; ok is false when none does.
func ProjectFileOf(se core.SessionState, path string) (root, file string, ok bool) {
	for _, p := range se.Projects {
		if rel, in := pathx.Rel(path, p.Dir); in && rel != "." {
			return p.Dir, filepath.ToSlash(rel), true
		}
	}
	return "", "", false
}
