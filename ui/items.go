package ui

import (
	"sort"

	"github.com/liamg/oriel/render"
)

// ItemsOpts are an Items column's estimate, keys and the item to bring into view.
type ItemsOpts struct {
	Estimate float32         // an item's height before it's first built; 24 if 0
	Key      func(i int) any // item i's key, which its height is remembered by; i if nil
	Reveal   int             // an item to scroll to the top of the view unless it's in view already; -1 for none
	End      bool            // follow the end while scrolled to it, as a log that follows what's added does (Style.Follow)
	// Rev, comparable, stands for the items as they are: while it and n hold, the column keeps their keys and heights
	// from the frame before and a frame costs the items in view, not all of them. Nil asks every key each frame.
	Rev any
}

// itemsState is the height each item had when it was last built, and what was built last frame.
type itemsState struct {
	heights map[any]float32
	built   []any
	at      []int // each built item's index

	rev  any // the Rev the keys and sums are for, nil for none
	n    int
	keys []any
	sums heightSums
}

// Items adds a vertically scrolling column of n items of any height and builds only those in view: each is as tall
// as it was when last built, or o.Estimate before then. Each item is a column keyed o.Key(i).
func (c *Ctx) Items(key any, st Style, n int, o ItemsOpts, item func(c *Ctx, i int)) ID {
	st.Dir, st.ScrollY, st.Follow = Column, true, o.End
	st.Gap = 0
	est := o.Estimate
	if est <= 0 {
		est = 24
	}
	keyOf := o.Key
	if keyOf == nil {
		keyOf = func(i int) any { return i }
	}
	return c.Box(key, st, func(lc *Ctx) {
		id := lc.e.id
		is := State[itemsState](lc, Child(id, "\x00items"))
		if is.heights == nil {
			is.heights = map[any]float32{}
			if st.KeepScroll != nil {
				is.heights = lc.u.keptOf(st.KeepScroll).heights // its rows as they were, for the offset it kept
				if is.heights == nil {
					is.heights = map[any]float32{}
				}
				lc.u.keptOf(st.KeepScroll).heights = is.heights
			}
		}
		kept := o.Rev != nil && is.rev == o.Rev && is.n == n
		for j, k := range is.built {
			if r, ok := lc.u.Rect(Child(id, k)); ok {
				is.heights[k] = r.Dy()
				if kept {
					is.sums.set(is.at[j], r.Dy())
				}
			}
		}
		if !kept {
			// Every key asked again; kept for the frames after while the Rev holds.
			is.rev, is.n, is.keys = o.Rev, n, is.keys[:0]
			is.sums.fill(n, func(i int) float32 {
				k := keyOf(i)
				if o.Rev != nil {
					is.keys = append(is.keys, k)
				}
				if h, ok := is.heights[k]; ok {
					return h
				}
				return est
			})
		}
		if o.Rev != nil {
			keyOf = func(i int) any { return is.keys[i] }
		}
		sums := &is.sums
		view := 64 * est
		if r, ok := lc.u.Rect(id); ok && r.Dy() > 0 {
			view = r.Dy()
		}
		total := sums.prefix(n)
		scroll := lc.u.Scroll(id).Y
		if o.End && lc.u.state(id).atEnd(1) {
			scroll = max(total-view, 0)
		}
		if o.Reveal >= 0 && o.Reveal < n {
			top := sums.prefix(o.Reveal)
			if top < scroll || top+min(sums.h[o.Reveal], view) > scroll+view {
				scroll = top
				lc.u.ScrollTo(id, render.Point{Y: top})
			}
		}
		scroll = max(min(scroll, total-view), 0) // as the layout will clamp it
		shown := lc.u.ScrollShown(id).Y
		lo, hi := min(scroll, shown), max(scroll, shown)+view
		first := sums.find(lo)
		last, y := first, sums.prefix(first)
		for last < n && y < hi {
			y += sums.h[last]
			last++
		}
		above, below := sums.prefix(first), total-y
		is.built, is.at = is.built[:0], is.at[:0]
		lc.Box("\x00above", Style{H: Px(above)}, nil)
		for i := first; i < last; i++ {
			k := keyOf(i)
			is.built, is.at = append(is.built, k), append(is.at, i)
			lc.Box(k, Style{W: Flex(1), Dir: Column}, func(ic *Ctx) { item(ic, i) })
		}
		lc.Box("\x00below", Style{H: Px(below)}, nil)
	})
}

// heightSums are items' heights and their running sums (a Fenwick tree): an item's height changes, and the top of
// an item or the item at an offset is found, in log n.
type heightSums struct {
	h    []float32
	tree []float64
}

// fill makes the sums of n items, item i height(i) tall, in the buffers it had.
func (s *heightSums) fill(n int, height func(i int) float32) {
	s.h, s.tree = s.h[:0], append(s.tree[:0], 0)
	for i := range n {
		s.h = append(s.h, height(i))
		s.tree = append(s.tree, 0)
	}
	for i, v := range s.h {
		s.tree[i+1] += float64(v)
		if p := i + 1 + (i+1)&-(i+1); p <= n {
			s.tree[p] += s.tree[i+1]
		}
	}
}

// set makes item i v tall.
func (s *heightSums) set(i int, v float32) {
	d := float64(v - s.h[i])
	if d == 0 {
		return
	}
	s.h[i] = v
	for p := i + 1; p < len(s.tree); p += p & -p {
		s.tree[p] += d
	}
}

// prefix is the top of item i: the heights of the items before it.
func (s *heightSums) prefix(i int) float32 {
	var t float64
	for p := i; p > 0; p -= p & -p {
		t += s.tree[p]
	}
	return float32(t)
}

// find is the first item whose bottom is below y, or len when none is.
func (s *heightSums) find(y float32) int {
	return sort.Search(len(s.h), func(i int) bool { return s.prefix(i+1) > y })
}
