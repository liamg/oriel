package gitui_test

import (
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
)

// rightPane is the session's state of the diff's right column.
func rightPane(st core.State) core.Pane {
	se, _ := st.Session(apptest.Named(st, "w"))
	return se.Snapshot().Pane("diff.right")
}

// The diff's right column folds away with its chevron and comes back with the one its strip shows; dragged by its
// edge, it widens. The session keeps both, so they last across diffs and restarts.
func TestDiffRightColumnFoldsAndResizes(t *testing.T) {
	r, _, _, _ := apptest.ReviewWindow(t)
	r.WaitText("Review changes")
	r.ClickAccess("Hide the right column")
	r.WaitGone("Review changes")
	r.UntilState("the column folded", func(st core.State) bool { return rightPane(st).Folded })

	r.ClickAccess("Show the right column")
	r.WaitText("Review changes")
	r.UntilState("the column shown", func(st core.State) bool { return !rightPane(st).Folded })

	r.WaitAccess("the column's edge", func(w *apptest.Window) bool { return w.Access("Resize the right column") != nil })
	from := apptest.Centre(r.Access("Resize the right column").Bounds)
	send := func(k render.PointerKind, dx float32, b render.Buttons) {
		r.Win.Send(render.PointerEvent{Kind: k, Pos: render.Point{X: from.X + dx, Y: from.Y}, Buttons: b})
	}
	send(render.PointerMove, 0, 0)
	send(render.PointerPress, 0, render.ButtonPrimary)
	for dx := float32(-10); dx >= -100; dx -= 10 {
		send(render.PointerMove, dx, render.ButtonPrimary)
	}
	send(render.PointerRelease, -100, render.ButtonPrimary)
	st := r.UntilState("the column widened", func(st core.State) bool { return rightPane(st).Width > 0 })
	if w := rightPane(st).Width; w != 460 {
		t.Errorf("dragged 100 left from 360, the column is %v wide, want 460", w)
	}
}

// diff.right.toggle is offered only with a diff open that has a right column: not before any diff, nor for a tree
// in no session, where no view fills the column.
func TestDiffRightToggleNeedsAColumn(t *testing.T) {
	repo := jumpRepo(t, 1)
	app := apptest.NewWindow(t, apptest.WindowOpts{State: t.TempDir(), WorkDir: repo.Dir})
	available := func() bool {
		var ok bool
		_ = app.Do(func() error { ok = app.Host.Available("diff.right.toggle", nil); return nil })
		return ok
	}
	if available() {
		t.Error("offered with no diff open")
	}
	app.Run("diff.open", registry.Args{"root": repo.Dir})
	app.WaitText("f00.go")
	if available() {
		t.Error("offered for a diff with no right column")
	}

	r, _, _, _ := apptest.ReviewWindow(t)
	r.WaitText("Review changes")
	r.WaitFor("offered with the AI review's column", func() bool { return r.Host.Available("diff.right.toggle", nil) })
}
