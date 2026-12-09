package uireg

import (
	"cmp"
	"slices"
	"strings"

	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/ui"
)

// NavSection is a section of a session's navigator, the left column while the session is in front: a heading in its
// outline with a count, folded or open; open, Build draws it under the heading. Requests, Repos and a plan's Docs are
// sections.
type NavSection struct {
	Name  string // unique among sections: "requests"
	Title string // "Requests"
	Icon  string // a built-in icon's name or a glyph: its mark in the folded navigator's strip
	Order int    // top to bottom
	// Kinds are the kinds of session it's in (every kind's, with none), Can what their kind must be able to do, and
	// When says it's in a session like se; nil for every session's.
	Kinds []core.Kind
	Can   registry.Capability
	When  func(se core.SessionState) bool
	// Lead puts it first for a session like se, as Docs is in a plan; nil for never.
	Lead func(se core.SessionState) bool
	// Count is how many there want you, and the theme token of its pill; 0 for none.
	Count func(session core.SessionID) (n int, tone string)
	// Build draws it; with none, View is the view it shows. A view of View's id opened docked on the left unfolds it.
	// Grow has it share the column's height with the other open sections that grow (a list, a tree that scrolls);
	// without, it takes the height it draws.
	Build func(c *ui.Ctx, vc ViewCtx)
	View  string
	Grow  bool
	// Replaces is the section it takes the place of in the sessions it's in: a review's Files for Repos.
	Replaces string
	// Folded has it start folded, until it's unfolded.
	Folded bool
	Source string
}

func (NavSection) ContributionKind() string   { return "nav.section" }
func (s NavSection) ContributionName() string { return s.Name }

// NavTool is a tool in the head of a session's navigator: its icon there takes the column over with View, a back arrow
// leading back to the outline, or runs Command. Search, Tests, Debug and Workspace are tools.
type NavTool struct {
	Name  string // unique among tools: "search"
	Title string
	Icon  string
	Order int    // left to right
	View  string // the view it shows in the column
	// Command, in place of View, runs with Args when its icon is clicked: a tool that opens elsewhere, as Workspace
	// opens its tab.
	Command string
	Args    registry.Args
	// Kinds are the kinds of session it's a tool of (every kind's, with none), Can what their kind must be able to do,
	// and When says it's a tool of a session like se; nil for every session's.
	Kinds []core.Kind
	Can   registry.Capability
	When  func(se core.SessionState) bool
	// Count is a figure on its icon (failing tests), and the theme token of its pill; 0 for none.
	Count func(session core.SessionID) (n int, tone string)
	// Hidden keeps it out of the head: it's opened from elsewhere, as Git is from a repo's menu.
	Hidden bool
	Source string
}

func (NavTool) ContributionKind() string   { return "nav.tool" }
func (t NavTool) ContributionName() string { return t.Name }

// NavSections are the sections in se's navigator: those that lead first, then the rest, each by Order.
func NavSections(r registry.Contributions, se core.SessionState) []NavSection {
	var out []NavSection
	replaced := map[string]bool{}
	for _, s := range registry.ContributionsOf[NavSection](r) {
		if forSession(r, se, s.Kinds, s.Can) && askSession(s.When, se, true) {
			out = append(out, s)
			if s.Replaces != "" {
				replaced[s.Replaces] = true
			}
		}
	}
	out = slices.DeleteFunc(out, func(s NavSection) bool { return replaced[s.Name] })
	slices.SortStableFunc(out, func(a, b NavSection) int {
		la, lb := askSession(a.Lead, se, false), askSession(b.Lead, se, false)
		if la != lb {
			if la {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(a.Order, b.Order), strings.Compare(a.Name, b.Name))
	})
	return out
}

// NavTools are the tools of se's navigator, by Order.
func NavTools(r registry.Contributions, se core.SessionState) []NavTool {
	var out []NavTool
	for _, t := range registry.ContributionsOf[NavTool](r) {
		if forSession(r, se, t.Kinds, t.Can) && askSession(t.When, se, true) {
			out = append(out, t)
		}
	}
	slices.SortStableFunc(out, func(a, b NavTool) int { return cmp.Or(cmp.Compare(a.Order, b.Order), strings.Compare(a.Name, b.Name)) })
	return out
}

// NavToolNamed is the tool called name.
func NavToolNamed(r registry.Contributions, name string) (NavTool, bool) {
	for _, t := range registry.ContributionsOf[NavTool](r) {
		if t.Name == name {
			return t, true
		}
	}
	return NavTool{}, false
}

// forSession says what's for kinds and needs can is for se; with no session, only what's for every kind is.
func forSession(r registry.Contributions, se core.SessionState, kinds []core.Kind, can registry.Capability) bool {
	if se.ID == "" {
		return len(kinds) == 0
	}
	return registry.ForSession(r, se.Kind, kinds, can)
}

// askSession is f's answer for se, or dflt with no f; one that panics says no.
func askSession(f func(core.SessionState) bool, se core.SessionState, dflt bool) bool {
	if f == nil {
		return dflt
	}
	ok := false
	registry.IgnorePanic(func() { ok = f(se) })
	return ok
}

// RepoLine adds to a repo's node in the navigator: Parts to its state line, after its branch and changes (a PR, a CI
// result); Next the repo's next step, a button on the node and first in its ⋯ (Commit…, Push, Raise PR…). Both run on the app's loop
// as the navigator is drawn, so they answer from what they have.
type RepoLine struct {
	Name   string
	Order  int
	Parts  func(project, dir string) []StatePart
	Next   func(project, dir string) (RepoStep, bool)
	Source string
}

// RepoStep is a repo's next step: its label and the command it runs; Busy, the work running on the repo ("Pushing"),
// shows its button busy, labelled so, until the repo's been read after it.
type RepoStep struct {
	Label   string
	Command string
	Args    registry.Args
	Busy    string
}

// StatePart is one piece of a repo's state: its text in Style (a theme token, "" for the line's own), and a dot
// before it in the same colour, as a CI result has. The worst part's dot marks the repo in the folded navigator.
type StatePart struct {
	Text  string
	Style string
	Dot   bool
}

func (RepoLine) ContributionKind() string   { return "repo.line" }
func (l RepoLine) ContributionName() string { return l.Name }

// repoLines are the RepoLines by Order.
func repoLines(r registry.Contributions) []RepoLine {
	var ls []RepoLine
	ls = append(ls, registry.ContributionsOf[RepoLine](r)...)
	slices.SortFunc(ls, func(a, b RepoLine) int { return cmp.Or(cmp.Compare(a.Order, b.Order), strings.Compare(a.Name, b.Name)) })
	return ls
}

// RepoNext is the first next step a RepoLine gives a repo, by Order; one that panics gives none.
func RepoNext(r registry.Contributions, project, dir string) (RepoStep, bool) {
	for _, l := range repoLines(r) {
		if l.Next == nil {
			continue
		}
		var st RepoStep
		ok := false
		registry.IgnorePanic(func() { st, ok = l.Next(project, dir) })
		if ok && st.Label != "" && st.Command != "" {
			return st, true
		}
	}
	return RepoStep{}, false
}

// RepoLineParts are every RepoLine's parts for a repo, by Order; one that panics gives none.
func RepoLineParts(r registry.Contributions, project, dir string) []StatePart {
	var out []StatePart
	for _, l := range repoLines(r) {
		if l.Parts == nil {
			continue
		}
		var ps []StatePart
		registry.IgnorePanic(func() { ps = l.Parts(project, dir) })
		out = append(out, ps...)
	}
	return out
}

// EdgeHost shows the views opened docked on one of the layout's edges in place of the layout: the navigator hosts the
// left edge's. Open shows one and says it did (false leaves it to the layout); Close puts one away and says it was
// showing; Shown says one is showing; At is the view it drew at a point of the window, as a pane would be asked for a
// right-click's menu. A view's instance and project are "" for none.
type EdgeHost struct {
	Name   string
	Edge   string // "left"
	Open   func(id, instance, project, title string) bool
	Close  func(id, instance, project string) bool
	Shown  func(id, instance, project string) bool
	At     func(x, y float32) (id, instance, project string, ok bool)
	Source string
}

func (EdgeHost) ContributionKind() string   { return "edge.host" }
func (e EdgeHost) ContributionName() string { return e.Name }

// EdgeHostOf is the host of the views docked on edge, if one is contributed.
func EdgeHostOf(r registry.Contributions, edge string) (EdgeHost, bool) {
	for _, e := range registry.ContributionsOf[EdgeHost](r) {
		if e.Edge == edge {
			return e, true
		}
	}
	return EdgeHost{}, false
}

// EdgeViewAt is the view an edge host drew at (x, y), if one did.
func EdgeViewAt(r registry.Contributions, x, y float32) (id, instance, project string, ok bool) {
	for _, e := range registry.ContributionsOf[EdgeHost](r) {
		if e.At == nil {
			continue
		}
		registry.IgnorePanic(func() { id, instance, project, ok = e.At(x, y) })
		if ok {
			return id, instance, project, true
		}
	}
	return "", "", "", false
}

// EdgeShown says an edge host shows the view id (for project, "" for any): docked, but not in the layout.
func EdgeShown(r registry.Contributions, id, project string) bool {
	for _, e := range registry.ContributionsOf[EdgeHost](r) {
		shown := false
		if e.Shown != nil {
			registry.IgnorePanic(func() { shown = e.Shown(id, "", project) })
		}
		if shown {
			return true
		}
	}
	return false
}
