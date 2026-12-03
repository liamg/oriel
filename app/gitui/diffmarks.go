package gitui

import (
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/gitx"
)

// marksOf are file's marks as this frame reads them, looked up the first time a row asks: a diff of thousands of
// files reads only the ones in view, and finds its session once.
func (x *Diff) marksOf(st *diffState, file string) map[string]bool {
	if m, ok := st.marks[file]; ok {
		return m
	}
	if st.marks == nil {
		st.marks = map[string]map[string]bool{}
	}
	if st.reviews == nil {
		se, project, ok := x.session(st.root)
		st.reviews = func(file string) core.Review { return x.review(st.root, file) }
		if ok {
			st.reviews = func(file string) core.Review { return se.ReviewOf(project, file) }
		}
	}
	m := hunkSet(st.reviews(file))
	st.marks[file] = m
	return m
}

func hunkSet(r core.Review) map[string]bool {
	out := map[string]bool{}
	for _, h := range r.Hunks {
		out[h] = true
	}
	return out
}

// madeAll is made of each of files, under one lock.
func (x *Diff) madeAll(root string, files []gitx.FileState, head bool) []*diffFile {
	out := make([]*diffFile, len(files))
	x.mu.Lock()
	defer x.mu.Unlock()
	for i, f := range files {
		out[i] = x.files[diffKey{root, f.Path, head}]
	}
	return out
}
