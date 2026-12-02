package gitui_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/gitx/gittest"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui"
)

// A long file's diff builds only the lines in view, not every line of the file each frame, and a line far down is
// still reached by scrolling to it.
func TestALongDiffBuildsOnlyTheLinesInView(t *testing.T) {
	const n = 3000
	r := gittest.New(t)
	r.Write(map[string]string{"go.mod": "module x\n"})
	r.Commit("Ada", "base")
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "long line %04d\n", i)
	}
	r.Write(map[string]string{"long.txt": b.String()})
	s := apptest.New(t, apptest.Options{WorkDir: r.Dir, Size: render.Point{X: 1200, Y: 800}})
	s.Run("diff.open", registry.Args{"root": r.Dir, "file": "long.txt"})
	s.Until("the diff drawn", func() bool { return s.Find("long line 0001") != nil })
	s.Quiet()
	if got := s.CountPrefix("long line "); got > 80 {
		t.Fatalf("%d of the file's %d lines are built; only those in view (about 35) should be", got, n)
	}

	list := s.NodeRole(render.RoleList, "Changes")
	s.UI().ScrollTo(ui.ID(list.ID), render.Point{Y: 1e7})
	s.Until("the last line drawn", func() bool { return s.Find(fmt.Sprintf("long line %04d", n)) != nil })
	s.Quiet()
	if s.Find("long line 0001") != nil {
		t.Error("scrolled to the end, the first line is still built")
	}
	if got := s.CountPrefix("long line "); got > 80 {
		t.Errorf("scrolled to the end, %d lines are built", got)
	}
}
