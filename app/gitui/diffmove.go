package gitui

import (
	"cmp"
	"slices"

	"github.com/liamg/oriel/gitx"
	"github.com/liamg/oriel/registry/uireg"
)

// ordered is files in the order a uireg.FileOrder reads root's diff in, else as they are.
func (x *Diff) ordered(root string, files []gitx.FileState) []gitx.FileState {
	paths := make([]string, len(files))
	at := make(map[string]gitx.FileState, len(files))
	for i, f := range files {
		paths[i], at[f.Path] = f.Path, f
	}
	order := uireg.OrderFiles(x.h, root, paths)
	out := make([]gitx.FileState, len(order))
	for i, p := range order {
		out[i] = at[p]
	}
	return out
}

// moveFile selects the next or previous file of the diff, opening it, by d: ]f and [f.
func (x *Diff) moveFile(st *diffState, d int) {
	if len(st.files) == 0 {
		return
	}
	i := slices.IndexFunc(st.files, func(f gitx.FileState) bool { return f.Path == st.sel.file })
	switch {
	case i < 0 && d < 0:
		i = len(st.files) - 1
	case i < 0:
		i = 0
	default:
		i = min(max(i+d, 0), len(st.files)-1)
	}
	file := st.files[i].Path
	st.open[file] = true
	st.sel = diffSel{file: file, hunk: -1, line: -1}
	st.reveal, st.centre = true, false
}

// diffThread is a thread anchored in the diff: its file's place in the diff, and its line.
type diffThread struct {
	file  int
	path  string
	line  int
	onOld bool
}

// moveThread selects the line of the next or previous thread in the diff's files, by d: ]t and [t, a review's
// findings among them.
func (x *Diff) moveThread(st *diffState, d int) {
	se, project, ok := x.session(st.root)
	if !ok {
		return
	}
	var ts []diffThread
	for _, t := range se.Threads {
		a := t.Anchor
		if a == nil || !t.Open() || a.Project != "" && a.Project != project {
			continue
		}
		if i := slices.IndexFunc(st.files, func(f gitx.FileState) bool { return f.Path == a.File }); i >= 0 {
			ts = append(ts, diffThread{file: i, path: a.File, line: a.Line, onOld: a.Side == "old"})
		}
	}
	if len(ts) == 0 {
		return
	}
	slices.SortFunc(ts, func(a, b diffThread) int { return cmp.Or(cmp.Compare(a.file, b.file), cmp.Compare(a.line, b.line)) })
	_, line, _, _ := st.selLine()
	cur := diffThread{file: slices.IndexFunc(st.files, func(f gitx.FileState) bool { return f.Path == st.sel.file }), line: line}
	i := -1
	if d > 0 {
		i = slices.IndexFunc(ts, func(t diffThread) bool { return t.file > cur.file || t.file == cur.file && t.line > cur.line })
		if i < 0 {
			i = 0 // round to the first
		}
	} else {
		for k := len(ts) - 1; k >= 0; k-- {
			if t := ts[k]; t.file < cur.file || t.file == cur.file && t.line < cur.line {
				i = k
				break
			}
		}
		if i < 0 {
			i = len(ts) - 1
		}
	}
	t := ts[i]
	st.open[t.path] = true
	st.sel = diffSel{file: t.path, hunk: -1, line: -1}
	st.goLine, st.goOld, st.reveal = t.line, t.onOld, true
	st.jumped++
}

// moveHunk selects the next or previous hunk of the files open.
func (x *Diff) moveHunk(st *diffState, d int) {
	if len(st.order) == 0 {
		return
	}
	i := slices.IndexFunc(st.order, func(s diffSel) bool { return s.file == st.sel.file && s.hunk == st.sel.hunk })
	switch {
	case i < 0 && d < 0:
		i = len(st.order) - 1
	case i < 0:
		i = 0
	default:
		i = min(max(i+d, 0), len(st.order)-1)
	}
	st.sel = st.order[i]
	st.sel.line = -1
	st.reveal = true
}

// moveLine selects the next or previous line, across hunks.
func (x *Diff) moveLine(st *diffState, d int) {
	if len(st.order) == 0 {
		return
	}
	i := slices.IndexFunc(st.order, func(s diffSel) bool { return s.file == st.sel.file && s.hunk == st.sel.hunk })
	if i < 0 {
		st.sel = st.order[0]
		st.sel.line = 0
		st.reveal = true
		return
	}
	line := st.sel.line + d
	if d < 0 && st.sel.line < 0 {
		line = -1
	}
	n := st.lines[st.order[i]]
	switch {
	case line >= n && i+1 < len(st.order):
		st.sel = st.order[i+1]
		st.sel.line = 0
	case line < 0 && i > 0:
		st.sel = st.order[i-1]
		st.sel.line = st.lines[st.order[i-1]] - 1
	default:
		st.sel.line = min(max(line, 0), n-1)
	}
	st.reveal = true
}
