package gitui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/gitx"
	"github.com/liamg/oriel/internal/words"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// offDiff is an open thread of the session's project the diff can't show on its lines: its file has no changes now,
// or its line isn't one the diff shows, or the code it was on is gone.
type offDiff struct {
	id      core.ThreadID
	file    string
	line    int // 1-based: where it is now, or was
	heading string
	why     string
	was     string // the first line of the code it was on, when that's gone
}

// offDiffThreads are the session's open threads the diff's rows don't show, in file and line order. A file whose diff
// or text isn't read yet says nothing of its threads.
func (x *Diff) offDiffThreads(st *diffState) []offDiff {
	se, project, ok := x.session(st.root)
	if !ok {
		return nil
	}
	var out []offDiff
	for _, t := range se.Threads {
		a := t.Anchor
		if a == nil || t.Btw || !t.Open() || a.Project != "" && a.Project != project || a.Project == core.DocsProject {
			continue
		}
		o := offDiff{id: t.ID, file: a.File, line: a.Line, heading: t.Heading()}
		switch d := st.drawn[a.File]; {
		case !slices.ContainsFunc(st.files, func(f gitx.FileState) bool { return f.Path == a.File }):
			o.why = "no changes to its file now"
			if x.texts == nil {
				x.texts = kit.FileTexts{}
			}
			f := x.texts.Of(x.h, kit.AnchorPath(se, a))
			if f.Loading() {
				continue
			}
			if line, found := a.Find(f.Lines()); f.Missing() {
				o.why, o.was = "its file is gone", firstLine(a.Text)
			} else if !found {
				o.why, o.was = "the code it was on is gone", firstLine(a.Text)
			} else {
				o.line = line + 1
			}
		case d == nil || d.binary:
			continue
		case a.Side == "old":
			if inHunks(d.hunks, a.Line, true) {
				continue
			}
			o.why = "its removed lines aren't in the diff now"
		default:
			line, found := a.Find(d.lines)
			if !found {
				o.why, o.was = "the code it was on is gone", firstLine(a.Text) // at the line it was on
			} else if o.line = line + 1; inHunks(d.hunks, o.line, false) || st.rows[a.File] != nil && st.rows[a.File].showsContext(o.line) {
				continue
			} else {
				o.why = "its line has no changes now"
			}
		}
		out = append(out, o)
	}
	slices.SortFunc(out, func(a, b offDiff) int {
		if c := strings.Compare(a.file, b.file); c != 0 {
			return c
		}
		return a.line - b.line
	})
	return out
}

// inHunks says a line, of the new file or with old the old one, is in one of the hunks.
func inHunks(hs []diffHunk, line int, old bool) bool {
	for _, h := range hs {
		start, n := h.NewStart, h.NewLines
		if old {
			start, n = h.OldStart, h.OldLines
		}
		if line >= start && line < start+n {
			return true
		}
	}
	return false
}

// showsContext says new line k is an unchanged line the file's rows show.
func (fr *fileRows) showsContext(k int) bool {
	return slices.ContainsFunc(fr.rows, func(r diffRow) bool { return r.kind == rowContext && r.line == k })
}

// offDiffFoldAt is how many threads off the diff's lines show unfolded at first; past it they fold to one line, so the
// diff stays in view.
const offDiffFoldAt = 3

// offDiffListMax is the most height the unfolded threads take; past it they scroll, so the diff keeps room below.
const offDiffListMax = 200

// offDiffStrip lists, above the files, the threads the diff can't show on its lines, each saying why; a click opens
// one. Folded, it's one line that a click unfolds.
func (x *Diff) offDiffStrip(c *ui.Ctx, st *diffState) {
	ts := x.offDiffThreads(st)
	if len(ts) == 0 {
		return
	}
	open := len(ts) <= offDiffFoldAt
	if st.offOpen != nil {
		open = *st.offOpen
	}
	was := open
	widget.Pinned(c, "offdiff", &open, widget.PinnedOpts{Line: fmt.Sprintf("%s not on the diff's lines", words.Counted(len(ts), "open thread")),
		Label: "Threads not on the diff's lines", Help: "files/diff#off"}, func(c *ui.Ctx) {
		c.Column("list", ui.Style{W: ui.Flex(1), H: ui.Size{Kind: ui.Fit}.Clamp(0, offDiffListMax), ScrollY: true, Gap: 4,
			Role: ui.RoleList, Label: "Threads not on the diff's lines", KeepScroll: diffScroll{st, "offdiff"}}, func(c *ui.Ctx) {
			for _, o := range ts {
				x.offDiffRow(c, o)
			}
		})
	})
	if open != was {
		st.offOpen = &open
	}
}

// offDiffRow is one thread off the diff's lines: where, what, why, and the code it was on when that's gone.
func (x *Diff) offDiffRow(c *ui.Ctx, o offDiff) {
	th := c.Theme()
	if widget.Clickable(c, o.id, ui.Style{Dir: ui.Row, W: ui.Flex(1), Pad: ui.PadXY(6, 3), Gap: 10, Cross: ui.Center, Radius: 4,
		Label: fmt.Sprintf("%s:%d %s", o.file, o.line, o.heading), Help: "files/diff#off"}, func(c *ui.Ctx) {
		c.Text("at", fmt.Sprintf("%s:%d", o.file, o.line), widget.MonoFont(11, th.C(theme.Fg)))
		c.Text("h", o.heading, widget.UIFont(12, th.C(theme.Fg)))
		c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
		c.Text("why", o.why, widget.UIFont(11, th.C(theme.Warn)))
	}).Clicked {
		kit.RunOrNotify(x.h, "gitui", "request.open", registry.Args{"thread": string(o.id)})
	}
	if o.was != "" {
		c.Row(string(o.id)+".was", ui.Style{W: ui.Flex(1), Pad: ui.Insets{L: 24}, Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
			c.Text("k", "was:", widget.UIFont(11, th.C(theme.FgGhost)))
			c.Text("code", o.was, widget.MonoFont(11, th.C(theme.FgFaint)))
		})
	}
}

// firstLine is code's first line with text, trimmed.
func firstLine(code string) string {
	for _, l := range strings.Split(code, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}
