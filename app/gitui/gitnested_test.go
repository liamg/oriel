package gitui_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/gitx/gittest"
	"github.com/liamg/oriel/registry"
)

// A repo inside another (a session's workspace and its project) holds its own files: the diff of one of them is
// against the inner repo's base, never the outer one's, whichever tree the app found first.
func TestARepoInsideAnotherHoldsItsFiles(t *testing.T) {
	s, _ := gitScene(t)
	outer := gittest.New(t)
	outer.Write(map[string]string{".gitignore": "repos/\n", "AGENTS.md": "workspace\n"})
	outer.Commit("Ada", "workspace")
	innerDir := filepath.Join(outer.Dir, "repos", "runner")
	if err := os.MkdirAll(innerDir, 0o755); err != nil {
		t.Fatal(err)
	}
	inner := &gittest.Repo{T: t, Dir: innerDir, When: outer.When}
	inner.Git("init", "-q", "-b", "main")
	inner.Write(map[string]string{"main.go": "package main\n"})
	inner.Commit("Ada", "first")
	inner.Write(map[string]string{"main.go": "package main\n\nfunc main() {}\n"})

	trees := kit.Git(s.Registry())
	trees.Tree(outer.Dir)
	trees.Tree(inner.Dir)
	s.Until("both trees' roots found", func() bool {
		s.Frame()
		return trees.Tree(outer.Dir).Root() != "" && trees.Tree(inner.Dir).Root() != ""
	})
	file := filepath.Join(inner.Dir, "main.go")
	for range 64 {
		if got := trees.Holding(file).Root(); got != trees.Tree(inner.Dir).Root() {
			t.Fatalf("main.go is held by %s, not its own repo %s", got, inner.Dir)
		}
	}

	s.Run("diff.open", registry.Args{"root": inner.Dir, "file": "main.go"})
	s.Quiet()
	if got, ok := diffOf(s).SelectedFile(trees.Tree(inner.Dir).Root()); !ok || got != "main.go" {
		t.Errorf("the diff selected %q (open: %v), want main.go in the inner repo", got, ok)
	}
}

// diff.open is told its repo: a file that isn't a path in it is refused, not looked for.
func TestDiffOpenRefusesAFileOutsideItsRoot(t *testing.T) {
	s, repo := gitScene(t)
	for _, file := range []string{filepath.Join(repo.Dir, "main.go"), "../main.go"} {
		if err := s.Registry().Run(context.Background(), "diff.open", registry.Args{"root": repo.Dir, "file": file}); err == nil {
			t.Errorf("diff.open took file %q", file)
		}
	}
}
