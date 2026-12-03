package uireg

import (
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/ui"
)

// ThreadSource is where threads of one origin come from (a thread's Origin: "github"), and how their cards show it,
// wherever a thread is drawn: between the editor's or the diff's lines, and in a request. Threads with no source are
// Oriel's own.
type ThreadSource struct {
	Origin string
	Title  string // the card's name in place of "Thread": "GitHub review"
	// Head draws after the title in the card's head: the place, who started it, its state, when it was synced.
	Head func(c *ui.Ctx, session, thread string)
	// Comment draws under one of the thread's comments: a draft's Forward and Edit. nil draws nothing.
	Comment func(c *ui.Ctx, session, thread, comment string, width float32)
	// Badge is a short label for one of its threads where a list shows it, beside its heading: "PR #57". nil or ""
	// shows none.
	Badge  func(t core.Thread) string
	Source string
}

func (ThreadSource) ContributionKind() string   { return "thread.source" }
func (s ThreadSource) ContributionName() string { return s.Origin }

// ThreadSourceFor is the source of threads of origin, if one is registered.
func ThreadSourceFor(r registry.Contributions, origin string) (ThreadSource, bool) {
	if origin == "" {
		return ThreadSource{}, false
	}
	for _, s := range registry.ContributionsOf[ThreadSource](r) {
		if s.Origin == origin {
			return s, true
		}
	}
	return ThreadSource{}, false
}

// AnchorPlace shows a thread's place in a view of a feature's own in place of the editor: a plan's doc in the plan.
// Going to a thread's anchor (request.anchor) asks each; the first that Shows the path opens it.
type AnchorPlace struct {
	Name  string
	Label string // what going there is called: "Open in plan"
	// Shows says whether it shows path for session; Open opens it there at 1-based line, the thread in view.
	Shows func(session, path string) bool
	Open  func(ctx registry.Ctx, session, path string, line int) error
	// Threads says it draws the threads anchored in what it shows for session beside their lines (a plan doc's margin,
	// while planning), so the Requests list leaves those to it; nil for never.
	Threads func(session string) bool
	Source  string
}

func (AnchorPlace) ContributionKind() string   { return "anchor.place" }
func (p AnchorPlace) ContributionName() string { return p.Name }

// AnchorPlaceFor is the place that shows path for session, if one does.
func AnchorPlaceFor(r registry.Contributions, session, path string) (AnchorPlace, bool) {
	for _, p := range registry.ContributionsOf[AnchorPlace](r) {
		if p.Shows != nil && p.Open != nil && p.Shows(session, path) {
			return p, true
		}
	}
	return AnchorPlace{}, false
}

// ThreadWhere is where a thread's card is drawn.
type ThreadWhere string

const (
	ThreadInCode    ThreadWhere = "code"    // between the editor's or the diff's lines
	ThreadInRequest ThreadWhere = "request" // in Requests
	ThreadInFinding ThreadWhere = "finding" // an AI review finding's card
)

// ThreadFoot draws at the foot of every thread's card, under its comments, between the lines and in Requests, and of
// every AI review finding's card (thread is then the finding's id): what a plugin offers to do with it, as a review's
// Keep and Drop. Draw draws nothing for one it has nothing for.
type ThreadFoot struct {
	Name   string
	Draw   func(c *ui.Ctx, session, thread string, where ThreadWhere, width float32)
	Source string
}

func (ThreadFoot) ContributionKind() string   { return "thread.foot" }
func (f ThreadFoot) ContributionName() string { return f.Name }

// DrawThreadFeet draws every ThreadFoot's for a thread, in the card's own column: a foot keys its nodes by its Name.
func DrawThreadFeet(r registry.Contributions, c *ui.Ctx, session, thread string, where ThreadWhere, width float32) {
	for _, f := range registry.ContributionsOf[ThreadFoot](r) {
		if f.Draw != nil {
			_ = registry.RecoverAsError(func() error { f.Draw(c, session, thread, where, width); return nil })
		}
	}
}

// OutgoingPart draws into the card of an agent comment's outgoing part (core.Comment.Outgoing), the words for the
// other side of a pull request, wherever a comment is drawn: what a plugin knows of where those words stand. Each
// func may be nil, and draws or says nothing for a comment it has nothing for.
type OutgoingPart struct {
	Name string
	// To is who the part is for, as its kicker names them: "@alice".
	To func(session, thread string) string
	// Head draws above the words: a review item's severity badge, as the author will see it.
	Head func(c *ui.Ctx, session, thread, comment string, width float32)
	// Foot draws under them: the part's state and what can be done with it, as Forward.
	Foot   func(c *ui.Ctx, session, thread, comment string, width float32)
	Source string
}

func (OutgoingPart) ContributionKind() string   { return "outgoing.part" }
func (p OutgoingPart) ContributionName() string { return p.Name }

// OutgoingTo is who a comment's outgoing part on thread is for, as the first OutgoingPart that knows says; "".
func OutgoingTo(r registry.Contributions, session, thread string) string {
	for _, p := range registry.ContributionsOf[OutgoingPart](r) {
		out := ""
		if p.To != nil {
			_ = registry.RecoverAsError(func() error { out = p.To(session, thread); return nil })
		}
		if out != "" {
			return out
		}
	}
	return ""
}

// DrawOutgoingHeads draws every OutgoingPart's Head for a comment, in the part's own column: a head keys its nodes
// by its Name.
func DrawOutgoingHeads(r registry.Contributions, c *ui.Ctx, session, thread, comment string, width float32) {
	for _, p := range registry.ContributionsOf[OutgoingPart](r) {
		if p.Head != nil {
			_ = registry.RecoverAsError(func() error { p.Head(c, session, thread, comment, width); return nil })
		}
	}
}

// DrawOutgoingFeet draws every OutgoingPart's Foot for a comment, in the part's own column: a foot keys its nodes by
// its Name.
func DrawOutgoingFeet(r registry.Contributions, c *ui.Ctx, session, thread, comment string, width float32) {
	for _, p := range registry.ContributionsOf[OutgoingPart](r) {
		if p.Foot != nil {
			_ = registry.RecoverAsError(func() error { p.Foot(c, session, thread, comment, width); return nil })
		}
	}
}
