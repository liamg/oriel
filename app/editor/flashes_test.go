package editor_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/theme"
)

// flashScene is a file of 300 lines open with motion on, the clock at a time of the test's own, settled.
func flashScene(t *testing.T) *apptest.Scene {
	root := t.TempDir()
	var b strings.Builder
	for i := range 300 {
		fmt.Fprintf(&b, "func f%d() int { return %d }\n", i, i)
	}
	if err := os.WriteFile(filepath.Join(root, "long.go"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	s := apptest.New(t, apptest.Options{WorkDir: root})
	o := s.UI().Options()
	o.ReducedMotion = false
	s.UI().SetOptions(o)
	s.SetNow(time.Unix(1000, 0))
	s.Run("editor.open", registry.Args{"path": filepath.Join(root, "long.go")})
	waitHighlights(s)
	settleFrames(s, 60)
	return s
}

// settleFrames draws n frames 1/120 s apart.
func settleFrames(s *apptest.Scene, n int) {
	for range n {
		s.SetNow(s.Now().Add(time.Second / 120))
		s.Frame()
	}
}

// A yank fires TextYankPost with what it copied, and the copied text washes in the accent and fades back to the
// frame it was, with editor.yank_flash off, it doesn't.
func TestYankFlash(t *testing.T) {
	s := flashScene(t)
	var got []kit.TextYankPost
	s.Registry().Hook(registry.Hook{Event: "TextYankPost", Kind: registry.Observe, Fn: func(_ registry.Ctx, ev any) (registry.Verdict, error) {
		got = append(got, *ev.(*kit.TextYankPost))
		return registry.Verdict{}, nil
	}})
	accent := s.UI().Theme().C(theme.Accent)
	keys(s, "3G0")
	settleFrames(s, 60)
	before := s.Washes(accent)

	keys(s, "yw")
	if len(got) != 1 || got[0].StartLine != 2 || got[0].StartCol != 0 || got[0].EndLine != 2 || got[0].EndCol == 0 || got[0].Linewise {
		t.Fatalf("yw fired %+v, want one charwise yank from 3:1 on that line", got)
	}
	settleFrames(s, 3)
	if n := s.Washes(accent); n <= before {
		t.Errorf("just after yw, %d accent washes, want more than the %d before", n, before)
	}
	settleFrames(s, 60)
	if n := s.Washes(accent); n != before {
		t.Errorf("settled after yw, %d accent washes, want the %d before", n, before)
	}

	keys(s, "yj")
	if len(got) != 2 || !got[1].Linewise || got[1].EndLine != 3 {
		t.Fatalf("yj fired %+v, want a linewise yank of lines 3 and 4", got[1:])
	}
	settleFrames(s, 3)
	if n := s.Washes(accent); n < before+2 {
		t.Errorf("just after yj, %d accent washes, want both lines washed over the %d before", n, before)
	}
	settleFrames(s, 60)

	if err := s.Registry().Options().Set("editor.yank_flash", registry.LayerUser, registry.At{}, false); err != nil {
		t.Fatal(err)
	}
	keys(s, "yw")
	settleFrames(s, 3)
	if n := s.Washes(accent); n != before {
		t.Errorf("with editor.yank_flash off, %d accent washes after yw, want the %d before", n, before)
	}
}

// After a jump of more than a screen the line the cursor lands on flashes once; a step of a line doesn't.
func TestJumpLanding(t *testing.T) {
	s := flashScene(t)
	accent := s.UI().Theme().C(theme.Accent)
	before := s.Washes(accent)

	keys(s, "j")
	settleFrames(s, 2)
	if n := s.Washes(accent); n != before {
		t.Errorf("after j, %d accent washes, want the %d before", n, before)
	}
	keys(s, "G")
	settleFrames(s, 3)
	if n := s.Washes(accent); n != before+1 {
		t.Errorf("just after G, %d accent washes, want the landed line's over the %d before", n, before)
	}
	settleFrames(s, 80)
	if n := s.Washes(accent); n != before {
		t.Errorf("settled after G, %d accent washes, want the %d before", n, before)
	}

	o := s.UI().Options()
	o.ReducedMotion = true
	s.UI().SetOptions(o)
	keys(s, "gg")
	s.Frame()
	if n := s.Washes(accent); n != before {
		t.Errorf("with reduced motion, %d accent washes after gg, want the %d before", n, before)
	}
}
