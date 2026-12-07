package editor_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
)

// glyphColour is the colour the frame draws the first run of text reading text in.
func glyphColour(t *testing.T, s *apptest.Scene, text string) render.Color {
	t.Helper()
	for _, op := range s.List().Ops {
		if op.Kind == render.OpGlyphs && op.Run.Text == text {
			return op.Color
		}
	}
	t.Fatalf("no %q in the frame:\n%s", text, s.Text())
	return render.Color{}
}

// A fence's code is highlighted as the language its info string names, by name or as a file extension, in the
// preview and in a thread; a fence with no language is plain.
func TestMarkdownFencesAreHighlighted(t *testing.T) {
	dir := t.TempDir()
	md := "# Notes\n\n```go\nfunc main() {}\n```\n\n```py\ndef serve():\n    pass\n```\n\n```\nfor nothing\n```\n"
	if err := os.WriteFile(filepath.Join(dir, "NOTES.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	s := threadsScene(t, dir, [4]string{"NOTES.md", "1", "# Notes", "Try:\n\n```sh\nif true; then echo hi; fi\n```"})
	s.Run("editor.open", registry.Args{"path": "NOTES.md"})
	s.Frames(3)
	s.Run("markdown.preview", nil)
	s.Quiet()
	th := s.UI().Theme()
	for text, capture := range map[string]string{"func": "@keyword.function", "def": "@keyword.function", "if": "@keyword.conditional"} {
		if got, want := glyphColour(t, s, text), th.Syntax(capture).FG; got != want {
			t.Errorf("%q is drawn in %v, want %s's %v", text, got, capture, want)
		}
	}
	if got := glyphColour(t, s, "for nothing"); got == th.Syntax("@keyword.repeat").FG {
		t.Errorf("a fence with no language is highlighted: %v", got)
	}
}
