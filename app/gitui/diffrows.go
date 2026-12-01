package gitui

import (
	"maps"
	"sort"

	"github.com/liamg/oriel/gitx"
	"github.com/liamg/oriel/ui"
)

// rowKind is what a row of the diff's list is.
type rowKind uint8

const (
	rowHead     rowKind = iota // a file's header
	rowBody                    // what stands for a file's lines while it has none to show: waiting, a note, images
	rowHunk                    // a hunk's header
	rowLine                    // a hunk's line (unified) or pair of lines (split), with its decorations
	rowContext                 // a hidden line shown, with its decorations
	rowExpander                // the expander of a gap's lines still hidden
)

// diffRow is one item of the diff's list, so the list builds only the rows in view, however long a file is.
type diffRow struct {
	kind   rowKind
	hunk   int // rowHunk, rowLine
	line   int // rowLine: the hunk's line (unified) or pair (split); rowContext: the new line
	gap    int // rowContext, rowExpander
	lo, hi int // rowContext: the run of shown lines it's in; rowExpander: the lines it stands for
}

// fileRows are a file's rows and what they were made from: made again only when one of those changes, never
// each frame.
type fileRows struct {
	d      *diffFile
	open   bool
	layout string
	fc     *fileContext
	ver    int
	gaps   []hiddenGap
	pairs  [][][2]int // split: each hunk's pairs
	rows   []diffRow
}

// rowsOf is file f's rows for layout, as last made unless what they're made from changed.
func (st *diffState) rowsOf(f gitx.FileState, layout string) *fileRows {
	if st.rows == nil {
		st.rows = map[string]*fileRows{}
	}
	open, d := st.isOpen(f.Path), st.drawn[f.Path]
	hunks := open && d != nil && d.err == nil && !d.binary && len(d.hunks) > 0
	var fc *fileContext
	if hunks {
		if fc = st.ctx[f.Path]; fc == nil || st.rows[f.Path] == nil || st.rows[f.Path].d != d {
			fc = st.context(f.Path, d.hunks)
		}
	}
	if fr := st.rows[f.Path]; fr != nil && fr.d == d && fr.open == open && fr.layout == layout && fr.fc == fc && (fc == nil || fr.ver == fc.ver) {
		return fr
	}
	fr := &fileRows{d: d, open: open, layout: layout, fc: fc, rows: []diffRow{{kind: rowHead}}}
	st.rows[f.Path] = fr
	switch {
	case !open:
	case !hunks:
		fr.rows = append(fr.rows, diffRow{kind: rowBody})
	default:
		fr.ver = fc.ver
		fr.make(layout)
	}
	return fr
}

// make lays out the rows of a file with hunks: each hunk's header and lines, the gaps' shown lines and expanders
// around them.
func (fr *fileRows) make(layout string) {
	d, fc := fr.d, fr.fc
	fr.gaps = hiddenGaps(d)
	gap := func(g hiddenGap) {
		n := g.size()
		if n <= 0 {
			return
		}
		s := fc.gaps[g.i]
		down, up := min(s[0], n), min(s[1], n)
		lines := func(from, to int) {
			for k := from; k <= to; k++ {
				fr.rows = append(fr.rows, diffRow{kind: rowContext, gap: g.i, line: k, lo: from, hi: to})
			}
		}
		if down+up >= n {
			lines(g.top, g.bottom)
			return
		}
		lines(g.top, g.top+down-1)
		fr.rows = append(fr.rows, diffRow{kind: rowExpander, gap: g.i, lo: g.top + down, hi: g.bottom - up})
		lines(g.bottom-up+1, g.bottom)
	}
	if layout != "unified" {
		fr.pairs = make([][][2]int, len(d.hunks))
	}
	for i, h := range d.hunks {
		gap(fr.gaps[i])
		fr.rows = append(fr.rows, diffRow{kind: rowHunk, hunk: i})
		n := len(h.Lines)
		if fr.pairs != nil {
			fr.pairs[i] = splitPairs(h.Lines)
			n = len(fr.pairs[i])
		}
		for k := range n {
			fr.rows = append(fr.rows, diffRow{kind: rowLine, hunk: i, line: k})
		}
	}
	gap(fr.gaps[len(d.hunks)])
}

// rowKey is a row's key in the list, which its height is kept by: what it shows, not where it sits, so a row keeps
// its height when the diff is made again with rows come in above it.
type rowKey struct {
	file     string
	kind     rowKind
	new, old int
}

// key is row r's key.
func (fr *fileRows) key(file string, r diffRow) rowKey {
	k := rowKey{file: file, kind: r.kind}
	switch r.kind {
	case rowHunk:
		k.new, k.old = fr.d.hunks[r.hunk].NewStart, fr.d.hunks[r.hunk].OldStart
	case rowLine:
		l := fr.d.hunks[r.hunk].Lines[fr.lineOf(r)]
		k.new, k.old = l.New, l.Old
	case rowContext:
		k.new = r.line
	case rowExpander:
		k.new, k.old = r.gap, r.lo
	}
	return k
}

// lineOf is the hunk's line a line row is named by: its own, or in split the new side's, else the old's.
func (fr *fileRows) lineOf(r diffRow) int {
	if fr.pairs == nil {
		return r.line
	}
	p := fr.pairs[r.hunk][r.line]
	if p[1] >= 0 {
		return p[1]
	}
	return p[0]
}

// estimate is a row's height before it's first built.
func (fr *fileRows) estimate(r diffRow) float32 {
	switch r.kind {
	case rowHead:
		return 35
	case rowHunk:
		return 26
	case rowExpander:
		return diffLineH + 2
	case rowBody:
		return 40
	}
	return diffLineH
}

// rowFor is the index among a file's rows of the row that shows s, or of its header when none does.
func (fr *fileRows) rowFor(s diffSel) int {
	for j, r := range fr.rows {
		switch {
		case r.kind == rowHunk && r.hunk == s.hunk && s.line < 0:
			return j
		case r.kind == rowLine && r.hunk == s.hunk && s.line >= 0:
			if fr.pairs == nil && r.line == s.line {
				return j
			}
			if p := fr.pairs; p != nil && (p[r.hunk][r.line][0] == s.line || p[r.hunk][r.line][1] == s.line) {
				return j
			}
		}
	}
	return 0
}

// lastOfHunk is the index among a file's rows of hunk i's last line.
func (fr *fileRows) lastOfHunk(i int) int {
	last := 0
	for j, r := range fr.rows {
		if r.kind == rowLine && r.hunk == i {
			last = j
		}
	}
	return last
}

// diffList is the diff's rows across its files, as one list: where each file's rows start in it.
type diffList struct {
	files []*fileRows
	paths []string
	start []int
	n     int
}

// at is the file and row of item i.
func (l *diffList) at(i int) (int, diffRow) {
	f := sort.Search(len(l.start), func(j int) bool { return l.start[j] > i }) - 1
	return f, l.files[f].rows[i-l.start[f]]
}

// key is item i's key.
func (l *diffList) key(i int) any {
	f, r := l.at(i)
	return l.files[f].key(l.paths[f], r)
}

// id is the id item i's column has in the list body.
func (l *diffList) id(body ui.ID, i int) ui.ID { return ui.Child(body, l.key(i)) }

// list is the diff's files' rows for layout: the last frame's while no file's rows changed, so the list keeps its
// keys and heights (ItemsOpts.Rev). Made again, it makes st.order, st.lines and st.hunks from what the files hold,
// not from what was built: the hunks' order holds whether or not they're in view.
func (st *diffState) list(layout string) *diffList {
	rows := make([]*fileRows, len(st.files))
	same := st.last != nil && len(st.last.files) == len(st.files)
	for i, f := range st.files {
		rows[i] = st.rowsOf(f, layout)
		same = same && st.last.files[i] == rows[i] && st.last.paths[i] == f.Path
	}
	if same {
		return st.last
	}
	if st.before == nil {
		st.before = map[string][]diffHunk{}
	}
	maps.Copy(st.before, st.hunks)
	st.order, st.lines, st.hunks = nil, map[diffSel]int{}, map[string][]diffHunk{}
	l := &diffList{}
	for i, f := range st.files {
		fr := rows[i]
		l.files, l.paths, l.start = append(l.files, fr), append(l.paths, f.Path), append(l.start, l.n)
		l.n += len(fr.rows)
		if fr.d != nil {
			delete(st.waiting, f.Path)
		}
		if len(fr.rows) < 2 || fr.rows[1].kind == rowBody {
			continue
		}
		if f.Path == st.sel.file {
			st.sel = st.sel.remap(st.before[f.Path], fr.d.hunks)
		}
		st.hunks[f.Path] = fr.d.hunks
		for i, h := range fr.d.hunks {
			at := diffSel{file: f.Path, hunk: i, line: -1}
			st.order = append(st.order, at)
			st.lines[at] = len(h.Lines)
		}
	}
	st.last = l
	return l
}
