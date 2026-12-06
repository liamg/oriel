package gitui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/liamg/oriel/registry/services"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/gitx"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

var (
	tDiffBg       = theme.Declare("diff.bg", "bg.base")
	tDiffFiles    = theme.Declare("diff.files.bg", "bg.surface")
	tDiffFileHead = theme.Declare("diff.file.bg", "bg.raised")
	tDiffFileMark = theme.Declare("diff.file.mark", "cyan")
	tDiffHunkBg   = theme.DeclareOn("diff.hunk.bg", "alpha(accent, 4%)", "bg.base")
	tDiffAddWord  = theme.DeclareOn("diff.add.word", "alpha(green, 25%)", "bg.base")
	tDiffDelWord  = theme.DeclareOn("diff.del.word", "alpha(red, 28%)", "bg.base")
	tDiffAddEdge  = theme.Declare("diff.add.edge", "green")
	tDiffDelEdge  = theme.Declare("diff.del.edge", "red")
	tDiffEmpty    = theme.DeclareOn("diff.empty", "alpha(fg, 2%)", "bg.base")
	tDiffSelected = theme.DeclareOn("diff.selected", "alpha(accent, 10%)", "bg.base")
	tDiffExplain  = theme.Declare("diff.explain", "cyan")
	tDiffReviewed = theme.Declare("diff.reviewed", "ok")
)

var diffCodeFont = typeset.FontSpec{Family: typeset.Mono, Size: 12.5}

const (
	diffLineH    = 20
	revealFrames = 8 // how long reveal waits for its target to be built and laid out
)

// view is the diff: the changed files at the left, each file's hunks in the middle, plugins' columns at the right.
func (x *Diff) view(c *ui.Ctx, vc uireg.ViewCtx) {
	th := c.Theme()
	st := x.state(vc.Instance)
	x.wrap = x.wraps()
	root := c.Next("diff")
	c.Row("diff", ui.Style{W: ui.Flex(1), H: ui.Flex(1), Fill: th.C(tDiffBg), Role: ui.RoleRegion, Label: "Diff", Help: "files/diff"}, func(c *ui.Ctx) {
		trees := kit.Git(x.h)
		tree := trees.Tree(st.root)
		gs := tree.StateWithCounts()
		widget.Async(c, "load", kit.LoadState(tree.Load()), widget.AsyncOpts{Policy: widget.Block, Label: "Reading " + filepath.Base(st.root) + "'s changes",
			Empty: filepath.Base(st.root) + " isn't in a git repository: there are no changes to show.", IsEmpty: gs == nil,
			Retry: trees.Reload, Help: "files/diff"}, func(c *ui.Ctx) { x.loaded(c, vc, st, tree, gs, root) })
	})
	if st.seekLine() {
		c.WakeAt(c.Now())
	}
	if r, ok := c.Rect(root); ok {
		st.width = r.Dx()
	}
	st.focused = c.FocusWithin(root)
	if st.focused || x.focus == nil {
		x.focus = st
	}
}

// loaded is the diff of a work tree whose status has been read.
func (x *Diff) loaded(c *ui.Ctx, vc uireg.ViewCtx, st *diffState, tree services.GitTree, gs *gitx.State, root ui.ID) {
	th := c.Theme()
	st.expand, _ = registry.Option[bool](x.h.Options(), "diff.expanded", registry.At{})
	c.Row("loaded", ui.Style{W: ui.Flex(1), H: ui.Flex(1)}, func(c *ui.Ctx) {
		files := gs.Files(gitx.Changed)
		if st.head {
			files = gs.Whole() // a file staged and edited again is one change against HEAD
		}
		if st.sel.file != "" && !slices.ContainsFunc(files, func(f gitx.FileState) bool { return f.Path == st.sel.file }) {
			files = append(slices.Clone(files), gitx.FileState{Path: st.sel.file}) // asked for, and unchanged
		}
		files = x.ordered(st.root, files)
		st.files = files
		st.drawn, st.marks, st.reviews = map[string]*diffFile{}, nil, nil
		made := x.madeAll(tree.Root(), files, st.head)
		for i, f := range files {
			d := made[i]
			if st.isOpen(f.Path) || st.sel.file == f.Path {
				d, _ = x.diffFor(tree, gs, f, true, st.head)
			}
			if d != nil {
				st.drawn[f.Path] = d
				if on, ok := st.toRead[f.Path]; ok {
					delete(st.toRead, f.Path)
					if err := x.reviewFile(st, f.Path, &on); err != nil {
						kit.NotifyError(x.h, "diff.review", err, false)
					}
				}
			}
		}
		if st.sel.file == "" && len(files) > 0 {
			st.sel.file = files[0].Path
			st.open[files[0].Path] = true
		}
		right := x.slotIDs(kit.DiffRight, st.root)
		if len(x.slotIDs(kit.DiffSide, st.root)) > 0 {
			c.Column("side", ui.Style{W: ui.Px(230), H: ui.Flex(1), Fill: th.C(tDiffFiles), ScrollY: true, KeepScroll: diffScroll{st, "side"}}, func(c *ui.Ctx) {
				x.slots(c, kit.DiffSide, st.root, 230)
			})
		}
		c.Column("center", ui.Style{W: ui.Flex(1), H: ui.Flex(1)}, func(c *ui.Ctx) {
			c.Column("top", ui.Style{W: ui.Flex(1)}, func(c *ui.Ctx) { x.slots(c, kit.DiffTop, st.root, vc.Width) })
			c.Row("header", ui.Style{W: ui.Flex(1), Pad: ui.Insets{R: 12}, Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
				c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
				x.slots(c, kit.DiffHeader, st.root, vc.Width)
				expandAllButton(c, st)
			})
			x.body(c, vc, st, gs, root)
			lineKeys(c, st)
		})
		if len(right) > 0 {
			x.rightColumn(c, st, right)
		}
	})
}

// rightColumn is the columns plugins put at the diff's right (a second opinion): beside the change, or shrunk to a
// strip along the edge that reads their titles; as it was left, else shrunk in a diff too narrow for it. › shrinks
// it, and a click on the strip opens it.
func (x *Diff) rightColumn(c *ui.Ctx, st *diffState, right []string) {
	th := c.Theme()
	shrunk := st.width > 0 && st.width < diffRightMin
	if st.rightShrunk != nil {
		shrunk = *st.rightShrunk
	}
	if shrunk {
		items, titles := make([]widget.SideStripItem, len(right)), make([]string, len(right))
		for i, id := range right {
			titles[i] = x.slotTitle(id, st.root)
			items[i] = widget.SideStripItem{Title: titles[i]}
		}
		if widget.SideStrip(c, "right", widget.SideStripOpts{Items: items, Right: true, Label: "Show " + strings.Join(titles, ", "), Help: "files/diff#side"}) {
			open := false
			st.rightShrunk = &open
		}
		return
	}
	// At most half the diff, so the change keeps room beside it.
	o := widget.SplitterOpts{Default: diffRightW, Min: diffRightLo, Max: st.width / 2, After: true, Label: "Resize the side column", Help: "files/diff#side"}
	widget.Splitter(c, "right-edge", &st.right, o)
	w := st.right.Width(o)
	c.Column("right", ui.Style{W: ui.Px(w), H: ui.Flex(1), Fill: th.C(tDiffFiles)}, func(c *ui.Ctx) {
		c.Row("fold", ui.Style{W: ui.Flex(1), Pad: ui.PadXY(6, 2), Main: ui.End}, func(c *ui.Ctx) {
			if widget.IconButton(c, "shrink", "›", widget.IconButtonOpts{Label: "Shrink the side column", Help: "files/diff#side", Size: 22}) {
				on := true
				st.rightShrunk = &on
			}
		})
		x.slots(c, kit.DiffRight, st.root, w)
	})
}

// slotTitle is a slot view's title for root, else its name.
func (x *Diff) slotTitle(id, root string) string {
	if v, ok := x.h.ViewByID(id); ok {
		if t, ok := uireg.As[uireg.Titled](v); ok {
			if s := t.Title(root); s != "" {
				return s
			}
		}
	}
	return id[strings.LastIndex(id, ".")+1:]
}

// expandAllButton shows every file, or folds them all once every one shows: as zA does.
func expandAllButton(c *ui.Ctx, st *diffState) {
	if len(st.files) < 2 {
		return
	}
	label := "Fold all"
	if st.anyFolded() {
		label = "Expand all"
	}
	c.Row("expand-all", ui.Style{Pad: ui.PadXY(0, 4)}, func(c *ui.Ctx) {
		if widget.Button(c, "go", label, widget.ButtonOpts{Help: "files/diff#files"}) {
			expandAll(st)
		}
	})
}

// seekLine selects the line diff.open asked for once its file's hunks are drawn, of the side it asked for, else the
// file. It reports whether the selection moved.
func (st *diffState) seekLine() bool {
	if st.goLine <= 0 || st.sel.file == "" {
		return false
	}
	hs, ok := st.hunks[st.sel.file]
	if !ok {
		if d := st.drawn[st.sel.file]; d != nil && (d.err != nil || d.binary || len(d.hunks) == 0) {
			st.goLine = 0
		}
		return false
	}
	for i, h := range hs {
		for k, l := range h.Lines {
			if st.goOld && l.Old == st.goLine || !st.goOld && l.New == st.goLine {
				st.sel = diffSel{file: st.sel.file, hunk: i, line: k}
				st.goLine, st.reveal, st.centre = 0, true, true
				return true
			}
		}
	}
	st.goLine = 0
	return false
}

// remap is s, taken in from, at the same line of to: a diff made again may have other hunks. A line gone from it
// leaves the file selected.
func (s diffSel) remap(from, to []diffHunk) diffSel {
	if s.hunk < 0 || s.hunk >= len(from) || len(to) == 0 || &from[0] == &to[0] {
		return s
	}
	h := from[s.hunk]
	k := max(s.line, 0)
	if k >= len(h.Lines) {
		return s
	}
	want := h.Lines[k]
	for i, h := range to {
		for j, l := range h.Lines {
			if want.New > 0 && l.New == want.New || want.New == 0 && l.Old == want.Old {
				if s.line < 0 {
					j = -1
				}
				return diffSel{file: s.file, hunk: i, line: j}
			}
		}
	}
	return diffSel{file: s.file, hunk: -1, line: -1}
}

// slotIDs are the views registered under a prefix, by name, but those with nothing for root (uireg.Shown).
func (x *Diff) slotIDs(prefix, root string) []string {
	var out []string
	for _, id := range x.h.Views() {
		if !strings.HasPrefix(id, prefix) {
			continue
		}
		if v, ok := x.h.ViewByID(id); ok {
			if s, ok := uireg.As[uireg.Shown](v); ok && !s.Shown(root) {
				continue
			}
		}
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}

// slots draws the views registered under a prefix, each built for the diff's repo. kit.DiffRight's share the column's
// height, each scrolling what it holds.
func (x *Diff) slots(c *ui.Ctx, prefix, root string, width float32) {
	w, h := ui.Flex(1), ui.Size{}
	switch prefix {
	case kit.DiffRight:
		h = ui.Flex(1)
	case kit.DiffHeader:
		w = ui.Size{} // together at the header's right, each as wide as it draws
	}
	for _, id := range x.slotIDs(prefix, root) {
		if v, ok := x.h.ViewByID(id); ok {
			c.Column(id, ui.Style{W: w, H: h}, func(c *ui.Ctx) {
				c.Node(v.Build(uireg.ViewCtx{Width: width, Instance: root}))
			})
		}
	}
}

// fileCheck is a file's reviewed box: on when every hunk is marked, mixed when some are.
func fileCheck(d *diffFile, marks map[string]bool) (widget.CheckState, int) {
	switch {
	case d == nil:
		return widget.CheckOff, 0
	case len(d.hunks) == 0 && marks[fileMark]:
		return widget.CheckOn, 0
	case len(d.hunks) == 0:
		return widget.CheckOff, 0
	}
	n := 0
	for _, h := range d.hunks {
		if reviewed(h, marks) {
			n++
		}
	}
	switch n {
	case 0:
		return widget.CheckOff, 0
	case len(d.hunks):
		return widget.CheckOn, n
	}
	return widget.CheckMixed, n
}

// body is the files' rows as one list that builds only the rows in view: each file's header and, open, its hunks'
// headers and lines and the hidden lines shown around them.
func (x *Diff) body(c *ui.Ctx, vc uireg.ViewCtx, st *diffState, gs *gitx.State, root ui.ID) {
	th := c.Theme()
	bodyID := c.Next("files")
	if st.focus {
		c.RequestFocus(bodyID)
		st.focus = false
	}
	clear(st.ids)
	if st.ids == nil {
		st.ids = map[diffSel]ui.ID{}
	}
	layout := x.layoutOf(st)
	if len(st.files) == 0 {
		base := "its base"
		if gs.Base != "" {
			base = gs.Base + "@" + gs.BaseHash
		}
		c.Column("none", ui.Style{W: ui.Flex(1), Pad: ui.Pad(40), Cross: ui.Center}, func(c *ui.Ctx) {
			c.Text("t", "No changes against "+base+".", widget.UIFont(13, th.C(theme.FgFaint)))
		})
	}
	st.panLines(c)
	x.offDiffStrip(c, st)
	l := st.list(layout)
	at := st.revealItem(c, bodyID, l)
	var reveal []ui.ID
	decor := map[string]map[int][]uireg.Decoration{}
	c.Items("files", ui.Style{W: ui.Flex(1), H: ui.Flex(1), Clip: true, Focusable: true, DefaultFocus: true, KeyMode: DiffKeyMode, Role: ui.RoleList, Label: "Changes",
		Help: "files/diff#hunks", KeepScroll: diffScroll{st, "files"}}, l.n, ui.ItemsOpts{Estimate: diffLineH, Key: l.key, Reveal: at, Rev: l},
		func(c *ui.Ctx, i int) {
			f, r := l.at(i)
			reveal = append(reveal, x.row(c, st, st.files[f], l.files[f], r, layout, decor)...)
		})
	if st.reveal {
		st.revealSel(c, bodyID, l, at)
	}
	for _, id := range reveal {
		c.ScrollIntoView(bodyID, id)
	}
}

// diffScroll is what a diff's scrolling lists keep their offsets under through a tab in front of them: its state's.
type diffScroll struct {
	st   *diffState
	part string
}

// revealItem is the row the list is to scroll to the top of the view, -1 for none: the selection's while it's to be
// shown and isn't built.
func (st *diffState) revealItem(c *ui.Ctx, bodyID ui.ID, l *diffList) int {
	f := slices.Index(l.paths, st.sel.file)
	if !st.reveal || f < 0 {
		return -1
	}
	i := l.start[f]
	if !st.whole() {
		i += l.files[f].rowFor(st.sel)
	}
	if _, laid := c.Rect(l.id(bodyID, i)); laid {
		return -1
	}
	return i
}

// whole says the selection to be shown is a file, not a hunk or a line of it.
func (st *diffState) whole() bool { return st.sel.hunk < 0 && st.sel.line < 0 && st.goLine <= 0 }

// revealSel scrolls the list to the selection once it's laid out: a line diff.open went to the middle of the view, a
// hunk as much of it as fits, a line the least it takes; a file stays at the top of the view until its diff is made
// and it's settled there.
func (st *diffState) revealSel(c *ui.Ctx, bodyID ui.ID, l *diffList, at int) {
	id, ok := st.ids[st.sel]
	if !ok {
		id, ok = st.ids[diffSel{file: st.sel.file, hunk: st.sel.hunk, line: -1}]
	}
	if !ok {
		id, ok = st.ids[diffSel{file: st.sel.file, hunk: -1, line: -1}]
	}
	_, laid := c.Rect(id)
	making := st.isOpen(st.sel.file) && st.drawn[st.sel.file] == nil // the diff's arrival draws the next frame
	arrived := st.making && !making                                  // laid out last frame, before its diff
	st.making = making
	if !making {
		st.tries++
	}
	switch {
	case ok && laid && st.whole():
		top := st.atTop(c, bodyID, l, id)
		if !top {
			c.ScrollBy(bodyID, render.Point{Y: st.offTop(c, bodyID, id)})
		}
		st.reveal = making || arrived || !top && st.tries < revealFrames
	case ok && laid && st.centre:
		c.CentreInView(bodyID, id)
		st.reveal = false
	case ok && laid && st.sel.line < 0:
		f := slices.Index(l.paths, st.sel.file)
		c.ScrollRangeIntoView(bodyID, id, l.id(bodyID, l.start[f]+l.files[f].lastOfHunk(st.sel.hunk)))
		st.reveal = false
	case ok && laid:
		c.ScrollIntoView(bodyID, id)
		st.reveal = false
	case making:
	case (ok || at >= 0) && st.tries < revealFrames:
		c.WakeAt(c.Now())
	default: // its file isn't listed, or never lays out
		st.reveal = false
	}
	if st.reveal && !making && ok && laid {
		c.WakeAt(c.Now())
	}
	if !st.reveal {
		st.tries, st.centre, st.making = 0, false, false
	}
}

// offTop is how far the selected file's header, head, is below the top of the list's view.
func (st *diffState) offTop(c *ui.Ctx, bodyID, head ui.ID) float32 {
	br, _ := c.Rect(bodyID)
	hr, _ := c.Rect(head)
	return hr.Min.Y - br.Min.Y
}

// atTop says the selected file, whose header is head, is where a reveal leaves it: all of it in view, or its top at
// the view's.
func (st *diffState) atTop(c *ui.Ctx, bodyID ui.ID, l *diffList, head ui.ID) bool {
	br, ok := c.Rect(bodyID)
	hr, ok2 := c.Rect(head)
	f := slices.Index(l.paths, st.sel.file)
	if !ok || !ok2 || f < 0 {
		return false
	}
	if hr.Min.Y >= br.Min.Y-0.5 && hr.Min.Y <= br.Min.Y+0.5 {
		return true
	}
	last, ok := c.Rect(l.id(bodyID, l.start[f]+len(l.files[f].rows)-1))
	return ok && hr.Min.Y >= br.Min.Y-0.5 && last.Max.Y <= br.Max.Y+0.5
}

// row builds one of the list's rows of file f.
func (x *Diff) row(c *ui.Ctx, st *diffState, f gitx.FileState, fr *fileRows, r diffRow, layout string,
	decor map[string]map[int][]uireg.Decoration) (reveal []ui.ID) {
	switch r.kind {
	case rowHead:
		x.fileHead(c, st, f, fr.d, fr.open, layout)
	case rowBody:
		x.fileBody(c, st, f.Path, fr.d)
	case rowHunk:
		x.hunkHead(c, st, f.Path, r.hunk, fr.d.hunks[r.hunk])
	case rowLine:
		dec := x.decorOf(c, st, f.Path, fr.d, decor)
		h, at := fr.d.hunks[r.hunk], diffSel{file: f.Path, hunk: r.hunk, line: -1}
		if fr.pairs == nil {
			x.unifiedRow(c, st, at, r.line, h)
			if l := h.Lines[r.line]; l.New > 0 {
				reveal = lineBlocks(c, st, dec, "new", l.New, false)
			} else if l.Op == '-' {
				reveal = lineBlocks(c, st, dec, "old", l.Old, true)
			}
			return reveal
		}
		p := fr.pairs[r.hunk][r.line]
		x.splitRow(c, st, at, r.line, p, h)
		if p[1] >= 0 {
			reveal = lineBlocks(c, st, dec, "new", h.Lines[p[1]].New, false)
		}
		if p[0] >= 0 && h.Lines[p[0]].Op == '-' {
			reveal = append(reveal, lineBlocks(c, st, dec, "old", h.Lines[p[0]].Old, true)...)
		}
	case rowContext:
		k := r.line
		l := gitx.DiffLine{Op: ' ', Text: fr.d.lines[k-1], New: k, Old: k + fr.gaps[r.gap].delta}
		x.contextRow(c, st, f.Path, l, x.hiddenLine(fr.d, f.Path, k, r.lo, r.hi), layout)
		reveal = lineBlocks(c, st, x.decorOf(c, st, f.Path, fr.d, decor), "new", k, false)
	case rowExpander:
		x.expander(c, fr.fc, fr.gaps[r.gap], r.lo, r.hi)
	}
	return reveal
}

// decorOf is file's decorations by line, asked of the registry once a frame for a file with a line in view.
func (x *Diff) decorOf(c *ui.Ctx, st *diffState, file string, d *diffFile, memo map[string]map[int][]uireg.Decoration) map[int][]uireg.Decoration {
	if m, ok := memo[file]; ok {
		return m
	}
	buf := x.newBuffer(st, file, d)
	snap := buf.Snapshot()
	m := x.h.Decorate(uireg.DecorationCtx{Window: DiffView + ":" + st.root, Presenter: diffPresenter, Now: c.Now(), Name: file,
		Path: filepath.Join(st.root, filepath.FromSlash(file)), Buffer: buf, Snap: snap, Top: 0, Bottom: snap.Lines(), FileBytes: snap.Bytes,
		Wake: c.WakeAt, Removed: true})
	memo[file] = m
	return m
}

// fileHead is a file's header (its path, size and how much is reviewed; a click shows or folds it).
func (x *Diff) fileHead(c *ui.Ctx, st *diffState, f gitx.FileState, d *diffFile, open bool, layout string) {
	th := c.Theme()
	st.ids[diffSel{file: f.Path, hunk: -1, line: -1}] = c.Next("head")
	c.Row("head", ui.Style{W: ui.Flex(1), H: ui.Px(34), Pad: ui.Insets{R: 14}, Gap: 10, Cross: ui.Center, Fill: th.C(tDiffFileHead), Role: ui.RoleGroup,
		Label: f.Path}, func(c *ui.Ctx) {
		if widget.Clickable(c, "toggle", ui.Style{Dir: ui.Row, W: ui.Flex(1), H: ui.Flex(1), Pad: ui.Insets{L: 14}, Gap: 10, Cross: ui.Center,
			Label: f.Path, Selected: st.sel.file == f.Path, Help: "files/diff#files"}, func(c *ui.Ctx) {
			c.Box("mark", ui.Style{W: ui.Px(9), H: ui.Px(9), Radius: 2, Fill: th.C(tDiffFileMark)}, nil)
			c.Text("p", f.Path, widget.MonoFont(12, th.C(theme.Fg)))
			if f.Old != "" {
				c.Text("old", "← "+f.Old, widget.MonoFont(11, th.C(theme.FgFaint)))
			}
			widget.DiffStat(c, "stat", f.Add, f.Del, widget.DiffStatOpts{Binary: f.Binary})
			if check, n := fileCheck(d, x.marksOf(st, f.Path)); check == widget.CheckOn {
				widget.Chip(c, "rv", "reviewed", th.C(tDiffReviewed), "files/diff#review")
			} else if d != nil && len(d.hunks) > 0 {
				c.Text("rv", fmt.Sprintf("%d/%d hunks reviewed", n, len(d.hunks)), widget.MonoFont(10, th.C(theme.FgGhost)))
			}
			c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
			if !open {
				c.Text("x", "⌄ expand", widget.MonoFont(11, th.C(theme.FgFaint)))
			}
		}).Clicked {
			st.open[f.Path] = !open
			st.sel = diffSel{file: f.Path, hunk: -1, line: -1}
		}
		if open && (d == nil || d.images == nil) {
			if widget.ToggleChip(c, "wrap", "wrap", x.wrap, widget.ToggleChipOpts{Label: "Wrap long lines", Help: "files/diff#wrap",
				Tooltip: "Wrap long lines, or scroll across them (editor.wrap)"}) != x.wrap {
				kit.RunOrNotify(x.h, "gitui", "diff.wrap.toggle", registry.Args{"wrap": !x.wrap})
			}
			x.resolvedChip(c)
			active := 0
			if layout == "unified" {
				active = 1
			}
			if widget.Segmented(c, "layout", []string{"split", "unified"}, &active, widget.SegmentedOpts{Label: "Layout", Help: "files/diff#layout"}) {
				kit.RunOrNotify(x.h, "gitui", "diff.layout.toggle", registry.Args{"layout": []string{"split", "unified"}[active]})
			}
		}
	})
	widget.Rule(c, "rule")
}

// fileBody is what stands for an open file's lines while it has none to show: its images, the wait for its diff, or
// why there are none.
func (x *Diff) fileBody(c *ui.Ctx, st *diffState, file string, d *diffFile) {
	th := c.Theme()
	if d != nil && d.binary && d.images != nil {
		x.imageDiff(c, st, file, d.images)
		return
	}
	if d == nil {
		if st.waiting == nil {
			st.waiting = map[string]time.Time{}
		}
		if _, ok := st.waiting[file]; !ok {
			st.waiting[file] = c.Now()
		}
		c.Row("wait", ui.Style{W: ui.Flex(1), Pad: ui.PadXY(62, 10)}, func(c *ui.Ctx) {
			widget.Async(c, "diff", widget.LoadState{Phase: widget.Pending, Since: st.waiting[file]}, widget.AsyncOpts{
				Label: "Reading the diff", Help: "files/diff#hunks"}, nil)
		})
		return
	}
	note := "No changes."
	switch {
	case d.err != nil:
		note = d.err.Error()
	case d.binary:
		note = "A binary file: no lines to show."
	}
	c.Row("note", ui.Style{W: ui.Flex(1), Pad: ui.PadXY(62, 10)}, func(c *ui.Ctx) { c.Text("t", note, widget.UIFont(12, th.C(theme.FgFaint))) })
}

// hunkHead is a hunk's header: explain, its @@ line and function, the reviewed box.
func (x *Diff) hunkHead(c *ui.Ctx, st *diffState, file string, i int, h diffHunk) {
	th := c.Theme()
	at := diffSel{file: file, hunk: i, line: -1}
	selHunk := st.sel.file == file && st.sel.hunk == i
	done := reviewed(h, x.marksOf(st, file))
	st.ids[at] = c.Next("head")
	fill := th.C(tDiffHunkBg)
	if selHunk && st.sel.line < 0 {
		fill = th.C(tDiffSelected)
	}
	c.Row("head", ui.Style{W: ui.Flex(1), H: ui.Px(26), Pad: ui.PadXY(14, 0), Gap: 10, Cross: ui.Center, Fill: fill}, func(c *ui.Ctx) {
		q := th.C(tDiffExplain)
		if widget.Clickable(c, "explain", ui.Style{W: ui.Px(18), H: ui.Px(18), Radius: 9, Stroke: q, Border: 1, Main: ui.Center, Cross: ui.Center,
			Disabled: !x.h.Available(ExplainUnit, nil), Label: "Explain", Tooltip: "Explain this code (?)", Help: "files/diff#explain"}, func(c *ui.Ctx) {
			c.Text("t", "?", ui.TextStyle{Font: typeset.FontSpec{Family: typeset.Mono, Size: 10, Weight: typeset.Bold}, Color: q})
		}).Clicked {
			st.sel = at
			if err := x.explain(st, nil); err != nil {
				x.h.Log().Warn("diff", "err", err)
			}
		}
		if widget.Clickable(c, "at", ui.Style{Dir: ui.Row, W: ui.Flex(1), H: ui.Flex(1), Cross: ui.Center, Role: ui.RoleListItem, Selected: selHunk,
			Label: h.Header(), Help: "files/diff#hunks"}, func(c *ui.Ctx) {
			c.Text("t", strings.TrimSpace(h.Header()+" "+h.fn), widget.MonoFont(11, th.C(theme.FgFaint)))
		}).Clicked {
			st.sel, st.focus = at, true
		}
		state, label := widget.CheckOff, "Mark reviewed"
		if done {
			state, label = widget.CheckOn, "Reviewed"
		}
		if widget.Check(c, "reviewed", state, widget.CheckOpts{Text: label, Help: "files/diff#review"}) {
			st.sel = at
			if err := x.reviewHunk(st, at); err != nil {
				x.h.Log().Warn("diff", "err", err)
			}
		}
		if x.layoutOf(st) == "split" {
			widget.ShareGrab(c, "sides", &st.sides, st.sidesOpts())
		}
	})
}

// lineBlocks draws the Block decorations of line (from 1) under it, the old file's line when old, and returns those
// that asked to be brought into view.
func lineBlocks(c *ui.Ctx, st *diffState, decor map[int][]uireg.Decoration, key any, line int, old bool) (reveal []ui.ID) {
	for _, d := range decor[line-1] {
		if d.Kind != uireg.Block || d.Node == nil || line <= 0 || d.Old != old {
			continue
		}
		k, moves := fmt.Sprint(key, ".", d.Priority), ""
		if f, ok := d.Node.(*ui.Func); ok && f.Key != nil {
			// Keyed, it's the same block from row to row as its line moves: what has focus in it keeps it.
			k = fmt.Sprint(f.Key)
			moves = fmt.Sprintf("diff.%p.%s", st, k)
		}
		id := c.Next(k)
		c.Box(k, ui.Style{W: ui.Flex(1), Pad: ui.Insets{L: 62, R: 14, T: 8, B: 10}, Moves: moves}, func(c *ui.Ctx) {
			if f, ok := d.Node.(*ui.Func); ok {
				f.Fn(c)
				return
			}
			c.Node(d.Node)
		})
		if d.Reveal {
			reveal = append(reveal, id)
		}
	}
	return reveal
}

// splitPairs are a hunk's lines side by side: a context line on both sides, a change's removed lines beside its
// added ones; -1 where a side has none.
func splitPairs(lines []gitx.DiffLine) [][2]int {
	var out [][2]int
	for i := 0; i < len(lines); {
		if lines[i].Op == ' ' {
			out = append(out, [2]int{i, i})
			i++
			continue
		}
		var dels, adds []int
		for ; i < len(lines) && lines[i].Op == '-'; i++ {
			dels = append(dels, i)
		}
		for ; i < len(lines) && lines[i].Op == '+'; i++ {
			adds = append(adds, i)
		}
		for k := range max(len(dels), len(adds)) {
			p := [2]int{-1, -1}
			if k < len(dels) {
				p[0] = dels[k]
			}
			if k < len(adds) {
				p[1] = adds[k]
			}
			out = append(out, p)
		}
	}
	return out
}

// lineTones are a line's fill, edge and changed words' colour, by what it does.
func lineTones(th *theme.Resolved, op byte) (fill, edge, word render.Color) {
	switch op {
	case '-':
		return th.C(theme.DiffDel), th.C(tDiffDelEdge), th.C(tDiffDelWord)
	case '+':
		return th.C(theme.DiffAdd), th.C(tDiffAddEdge), th.C(tDiffAddWord)
	}
	return render.Color{}, render.Color{}, render.Color{}
}

func (x *Diff) unifiedRow(c *ui.Ctx, st *diffState, at diffSel, k int, h diffHunk) {
	th := c.Theme()
	l := h.Lines[k]
	me := diffSel{file: at.file, hunk: at.hunk, line: k}
	sel := st.picked(me)
	fill, edge, word := lineTones(th, l.Op)
	key := lineKey(l)
	row := c.Next(key)
	st.ids[me] = row
	h0, cross := x.rowFit()
	in := widget.SelectRow(c, key, ui.Style{Dir: ui.Row, W: ui.Flex(1), H: h0, Cross: cross, Fill: fill,
		Label: strings.TrimRight(l.Text, "\r\n"), Help: "files/diff#hunks", Subject: diffLineSubject}, sel, func(c *ui.Ctx) {
		c.Box("edge", ui.Style{W: ui.Px(2), H: ui.Flex(1), Fill: edge}, nil)
		lineNo(c, "o", l.Old)
		lineNo(c, "n", l.New)
		c.Box("sign", ui.Style{W: ui.Px(16), H: ui.Px(diffLineH), Cross: ui.Center}, func(c *ui.Ctx) {
			if l.Op != ' ' {
				c.Text("t", string(l.Op), ui.TextStyle{Font: diffCodeFont, Color: edge})
			}
		})
		diffCode(c, h.code[k], word, x.codeFit(st, at.file))
	})
	x.lineClicked(st, me, in)
}

// lineClicked selects the line a click is on and starts a comment on it (diff.comment); a Shift-click in the selected
// line's hunk comments on the lines from it to the one clicked; a right-click selects it for its menu's items
// (lineMenu) to act on.
func (x *Diff) lineClicked(st *diffState, me diffSel, in ui.Interaction) {
	if in.Context != nil {
		st.sel, st.span = me, diffSpan{}
	}
	if in.Clicked {
		if in.Mods&render.ModShift != 0 && st.sel.line >= 0 && st.sel.file == me.file && st.sel.hunk == me.hunk {
			st.span = diffSpan{at: st.sel, to: me.line}
		} else {
			st.sel, st.span = me, diffSpan{}
		}
		if err := x.comment(st, registry.Args{}); err != nil {
			x.h.Log().Warn("diff", "err", err)
		}
	}
}

// lineKeys is the foot of the diff while a line is selected: where it is, and the keys that act on it.
func lineKeys(c *ui.Ctx, st *diffState) {
	path, line, _, ok := st.selLine()
	if !ok || st.sel.line < 0 {
		return
	}
	th := c.Theme()
	widget.Rule(c, "rule")
	c.Row("keys", ui.Style{W: ui.Flex(1), H: ui.Px(26), Gap: 12, Pad: ui.PadXY(14, 0), Cross: ui.Center, Fill: th.C(tDiffFiles), Role: ui.RoleGroup,
		Label: "Keys for the selected line", Help: "files/diff#keys"}, func(c *ui.Ctx) {
		rel, err := filepath.Rel(st.root, path)
		if err != nil {
			rel = path
		}
		c.Text("at", fmt.Sprintf("%s:%d", filepath.ToSlash(rel), line), widget.MonoFont(10.5, th.C(theme.FgMuted)))
		for i, k := range [][2]string{{"gc", "comment"}, {"ga", "ask"}, {"o", "open"}, {"?", "explain"}} {
			widget.KeyHint(c, i, k[0], k[1])
		}
	})
}

func (x *Diff) splitRow(c *ui.Ctx, st *diffState, at diffSel, r int, p [2]int, h diffHunk) {
	th := c.Theme()
	k := p[1]
	if k < 0 {
		k = p[0]
	}
	me := diffSel{file: at.file, hunk: at.hunk, line: k}
	sel := st.picked(me) || st.sel.file == at.file && st.sel.hunk == at.hunk && st.sel.line == p[0] && p[0] >= 0
	key := lineKey(h.Lines[k])
	row := c.Next(key)
	st.ids[me] = row
	if p[0] >= 0 && p[0] != k {
		st.ids[diffSel{file: at.file, hunk: at.hunk, line: p[0]}] = st.ids[me]
	}
	if r, ok := c.Rect(row); ok {
		st.rowW = r.Dx()
	}
	o := st.sidesOpts()
	share := st.sides.Share(o)
	side := func(c *ui.Ctx, key string, i int, old bool) {
		w := ui.Flex(1 - share)
		if old {
			w = ui.Flex(share)
		}
		if i < 0 {
			fill := th.C(tDiffEmpty)
			if sel {
				fill = render.Color{}
			}
			c.Box(key, ui.Style{W: w, H: ui.Flex(1), Fill: fill}, nil)
			return
		}
		l := h.Lines[i]
		op := l.Op
		if op == '-' && !old || op == '+' && old {
			op = ' '
		}
		fill, edge, word := lineTones(th, op)
		if sel {
			fill = render.Color{} // the row's selection shows through
		}
		_, cross := x.rowFit()
		c.Row(key, ui.Style{W: w, H: ui.Flex(1), Cross: cross, Fill: fill, Clip: true}, func(c *ui.Ctx) {
			c.Box("edge", ui.Style{W: ui.Px(2), H: ui.Flex(1), Fill: edge}, nil)
			n := l.New
			if old {
				n = l.Old
			}
			lineNo(c, "n", n)
			diffCode(c, h.code[i], word, x.codeFit(st, at.file))
		})
	}
	label := ""
	if k >= 0 {
		label = strings.TrimRight(h.Lines[k].Text, "\r\n")
	}
	h0, _ := x.rowFit()
	in := widget.SelectRow(c, key, ui.Style{Dir: ui.Row, W: ui.Flex(1), H: h0, Label: label, Help: "files/diff#hunks", Subject: diffLineSubject}, sel, func(c *ui.Ctx) {
		side(c, "old", p[0], true)
		widget.VRule(c, "mid")
		side(c, "new", p[1], false)
	})
	x.lineClicked(st, me, in)
}

// lineKey is a diff line's row's key: its line in the file (the new side's, or the old side's for a removal) and its
// text. Keyed by where it sits in its hunk, a row would be another line once the diff is made again with lines come
// in above it, and a press on it would let go on that one. Keyed by both, a press stays on the line it was on, and
// comes to nothing if that line moved or changed meanwhile: it never lands on another.
func lineKey(l gitx.DiffLine) string {
	if l.New > 0 {
		return fmt.Sprintf("n%d %s", l.New, l.Text)
	}
	return fmt.Sprintf("o%d %s", l.Old, l.Text)
}

// lineNo is a line's number in its gutter, blank for none.
func lineNo(c *ui.Ctx, key string, n int) {
	c.Row(key, ui.Style{W: ui.Px(44), H: ui.Px(diffLineH), Pad: ui.Insets{R: 10}, Main: ui.End, Cross: ui.Center}, func(c *ui.Ctx) {
		if n > 0 {
			c.Text("t", fmt.Sprint(n), ui.TextStyle{Font: diffCodeFont, Color: c.Theme().C(theme.FgGhost)})
		}
	})
}
