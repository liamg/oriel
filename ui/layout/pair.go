package layout

import "slices"

// Companion opens a view beside the main area's view: in a group of its own beside the main view's while there's
// room, else as a tab in the main view's group (Pair).
const Companion Placement = "companion"

// Pair is the main area's view and its companion. Beside, Views are the views opened as the companion, whose group
// is beside the main view's; folded (Tabs), they're the companion group's views, merged into the main view's.
type Pair struct {
	Views  []ViewRef `json:"views"`
	Tabs   bool      `json:"tabs,omitempty"`
	Pinned bool      `json:"pinned,omitempty"` // flipped by hand: the room no longer decides
	Behind bool      `json:"behind,omitempty"` // folded behind a page that takes the main area's width (FoldPairBehind)
	Shrunk bool      `json:"shrunk,omitempty"` // shrunk to a strip beside the main view, its views out of the tree (ShrinkPair)
}

// InPair says v is the companion, beside the main view or folded into its group, not shrunk.
func (r *Root) InPair(v ViewRef) bool {
	return r.Pair != nil && !r.Pair.Shrunk && slices.Contains(r.Pair.Views, v) && r.Find(v) != nil
}

// ShrinkPair shrinks the companion to a strip beside the main view: its views leave the tree, kept by the pair, until
// UnshrinkPair, or opening one of them, puts them back beside it.
func (r *Root) ShrinkPair() {
	p := r.Pair
	if p == nil || p.Shrunk {
		return
	}
	var views []ViewRef
	for _, v := range p.Views {
		if r.Find(v) != nil {
			views = append(views, v)
		}
	}
	if len(views) == 0 {
		return
	}
	for _, v := range views {
		r.detach(v)
	}
	p.Views, p.Shrunk, p.Tabs, p.Behind = views, true, false, false
}

// UnshrinkPair opens the shrunk companion beside the main view again.
func (r *Root) UnshrinkPair() {
	p := r.Pair
	if p == nil || !p.Shrunk {
		return
	}
	p.Shrunk = false
	main := r.pairMain()
	if len(main.Tabs) == 0 {
		main.Tabs, main.Active = slices.Clone(p.Views), 0
		return
	}
	r.split(main, SideRight, &Node{Tabs: slices.Clone(p.Views)})
}

// openCompanion puts v with the companion: a tab in its group, or a new group beside the main view's.
func (r *Root) openCompanion(v ViewRef) {
	if r.Pair == nil {
		r.Pair = &Pair{}
	}
	if !slices.Contains(r.Pair.Views, v) {
		r.Pair.Views = append(r.Pair.Views, v)
	}
	if l := r.companionLeaf(v); l != nil {
		l.add(v)
		return
	}
	main := r.pairMain()
	if r.Pair.Tabs || len(main.Tabs) == 0 {
		main.add(v)
		return
	}
	r.split(main, SideRight, &Node{Tabs: []ViewRef{v}})
}

// companionLeaf is the main area's leaf holding a companion view (other than except) beside the main view's: nil while
// the pair is folded.
func (r *Root) companionLeaf(except ViewRef) *Node {
	if r.Pair == nil || r.Pair.Tabs {
		return nil
	}
	main := r.pairMain()
	for _, c := range r.Pair.Views {
		if c == except {
			continue
		}
		if l := r.leafIn(r.Main, c); l != nil && l != main {
			return l
		}
	}
	return nil
}

// pairMain is the main view's leaf: the first of main's leaves holding a view that isn't the companion's.
func (r *Root) pairMain() *Node {
	var found *Node
	var walk func(n *Node)
	walk = func(n *Node) {
		if found != nil {
			return
		}
		if n.IsLeaf() {
			if slices.ContainsFunc(n.Tabs, func(t ViewRef) bool { return r.Pair == nil || !slices.Contains(r.Pair.Views, t) }) {
				found = n
			}
			return
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	walk(r.Main)
	if found == nil {
		return firstLeaf(r.Main)
	}
	return found
}

// FoldPair folds the companion's group into the main view's as tabs, the companion's front view in front, so it has
// the whole main area.
func (r *Root) FoldPair() { r.foldPair(false) }

// FoldPairBehind folds the companion's group into the main view's behind its front view: a page that takes the whole
// main area (a work session's Ship) is in front of it.
func (r *Root) FoldPairBehind() { r.foldPair(true) }

func (r *Root) foldPair(behind bool) {
	p := r.Pair
	if p == nil || p.Tabs {
		return
	}
	comp := r.companionLeaf(ViewRef{})
	if comp == nil {
		return
	}
	main := r.pairMain()
	views, front, focus := slices.Clone(comp.Tabs), comp.Tabs[comp.Active], r.Focus
	if behind && len(main.Tabs) > 0 {
		front = main.Tabs[main.Active]
	}
	p.Views = views
	for _, v := range views {
		r.detach(v)
	}
	main = r.pairMain()
	main.Tabs = append(main.Tabs, views...)
	main.Active = slices.Index(main.Tabs, front)
	p.Tabs, p.Behind, r.Focus = true, behind, focus
}

// PairFront is the front view of the main view's group, while there's a pair.
func (r *Root) PairFront() (ViewRef, bool) {
	if r.Pair == nil {
		return ViewRef{}, false
	}
	main := r.pairMain()
	if len(main.Tabs) == 0 {
		return ViewRef{}, false
	}
	return main.Tabs[main.Active], true
}

// UnfoldPair puts the companion's views back in a group of their own, beside the main view's.
func (r *Root) UnfoldPair() {
	p := r.Pair
	if p == nil || !p.Tabs {
		return
	}
	p.Tabs, p.Behind = false, false
	main := r.pairMain()
	var views []ViewRef
	for _, v := range main.Tabs {
		if slices.Contains(p.Views, v) {
			views = append(views, v)
		}
	}
	if len(views) == 0 || len(views) == len(main.Tabs) {
		return
	}
	front := main.Tabs[main.Active]
	main.Tabs = slices.DeleteFunc(main.Tabs, func(t ViewRef) bool { return slices.Contains(views, t) })
	main.Active = max(slices.Index(main.Tabs, front), 0)
	r.split(main, SideRight, &Node{Tabs: views, Active: max(slices.Index(views, front), 0)})
}

// TogglePair flips the companion between beside the main view and folded into its group, and keeps it so: the room
// no longer decides.
func (r *Root) TogglePair() {
	if r.Pair == nil {
		return
	}
	if r.Pair.Shrunk {
		r.UnshrinkPair()
	} else if r.Pair.Tabs {
		r.UnfoldPair()
	} else {
		r.FoldPair()
	}
	r.Pair.Pinned, r.Pair.Behind = true, false
}

// FitPair lays the companion out for the main area: beside the main view with room, folded into its group without,
// unless it was flipped by hand.
func (r *Root) FitPair(room bool) {
	if r.Pair == nil || r.Pair.Pinned || r.Pair.Shrunk {
		return
	}
	if room {
		r.UnfoldPair()
	} else {
		r.FoldPair()
	}
}

// forget takes v out of the pair, and the pair away once it has no views.
func (r *Root) forget(v ViewRef) {
	if r.Pair == nil {
		return
	}
	r.Pair.Views = slices.DeleteFunc(r.Pair.Views, func(c ViewRef) bool { return c == v })
	if len(r.Pair.Views) == 0 {
		r.Pair = nil
	}
}
