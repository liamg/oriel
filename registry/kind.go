package registry

import (
	"cmp"
	"slices"
	"strings"

	"github.com/liamg/oriel/core"
)

// KindSpec is a kind of session as data (core.KindSpec).
type KindSpec = core.KindSpec

// Capability is something a kind of session can do (core.Capability).
type Capability = core.Capability

// SessionKind is a kind of session. Features ask it what a session can do and how it reads,
// rather than naming kinds: Can, Label, Chips, and the contributions scoped to kinds (Command.When, and uireg's
// SlotView and RailEntry.Kinds).
type SessionKind interface {
	Spec() KindSpec
	// Label is what a session of the kind is called where its kind shows: "plan → work" once a plan's work started.
	Label(se core.SessionState) string
	Can(c Capability) bool
	// Prepare fills in a spec before the session starts: a review finds where its PR comes from and names it. It runs
	// off the app's loop.
	Prepare(ctx Ctx, spec *core.SessionSpec) error
	// Gates are the ship gates its sessions get, by name; nil is every one.
	Gates() []string
	// Chips are what the session's kind says of it, beside its agent's: a review's PR.
	Chips(se core.SessionState) []Chip
	// Actions are what can be done to the session from its strip: its primary action last, marked Primary.
	Actions(se core.SessionState) []SessionAction
	// Steps are its lifecycle, in its strip: done, the current one, and those ahead; each goes where it's done.
	Steps(se core.SessionState) []Step
	// LayoutFor is how se lays out the first time it's in front: a plan, once work starts, as work does.
	LayoutFor(se core.SessionState) core.KindLayout
}

// Step is a step of a kind's lifecycle in a session's strip, as Build → Ship → Merged: Command, with Args, goes to it.
type Step struct {
	Label   string
	Count   string    // a figure after it: "2/7"
	State   StepState // StepDone, StepCurrent or StepAhead
	Command string
	Args    Args
	Off     string // why it can't be gone to now; "" while it can
	Help    string
}

// StepState is where a session's lifecycle is at a step.
type StepState string

const (
	StepDone    StepState = "done"
	StepCurrent StepState = "current"
	StepAhead   StepState = "ahead"
)

// Chip is a short label on a session's card: "#4410", and the URL it stands for or the command a click on it runs.
type Chip struct {
	Text    string
	Help    string
	Link    string
	Command string // run with Args on a click, in place of opening Link
	Args    Args
}

// SessionAction is something a session's strip offers: a command, and whether it's the session's next step.
type SessionAction struct {
	Label   string
	Command string
	Args    Args
	Primary bool   // the session's next step, drawn big at the strip's right; one at most
	Off     string // why it can't be done now ("3 threads open"); "" while it can
	Note    string // beside it: "3 open"
	// NoteTone is the theme token the note and a dot before it are drawn in: "status.needs-you". "" is a plain note.
	NoteTone string
	Help     string
}

// Kind is a SessionKind from its spec, with what it does beyond that as functions; nil ones do nothing.
type Kind struct {
	KindSpec
	GateNames   []string
	LabelFunc   func(se core.SessionState) string
	PrepareFunc func(ctx Ctx, spec *core.SessionSpec) error
	ChipsFunc   func(se core.SessionState) []Chip
	ActionsFunc func(se core.SessionState) []SessionAction
	StepsFunc   func(se core.SessionState) []Step
	LayoutFunc  func(se core.SessionState) core.KindLayout
}

func (k Kind) Spec() KindSpec  { return k.KindSpec }
func (k Kind) Gates() []string { return k.GateNames }

func (k Kind) Label(se core.SessionState) string {
	if k.LabelFunc == nil {
		return string(k.Kind)
	}
	return k.LabelFunc(se)
}

func (k Kind) Prepare(ctx Ctx, spec *core.SessionSpec) error {
	if k.PrepareFunc == nil {
		return nil
	}
	return k.PrepareFunc(ctx, spec)
}

func (k Kind) Chips(se core.SessionState) []Chip {
	if k.ChipsFunc == nil {
		return nil
	}
	return k.ChipsFunc(se)
}

func (k Kind) Actions(se core.SessionState) []SessionAction {
	if k.ActionsFunc == nil {
		return nil
	}
	return k.ActionsFunc(se)
}

func (k Kind) Steps(se core.SessionState) []Step {
	if k.StepsFunc == nil {
		return nil
	}
	return k.StepsFunc(se)
}

func (k Kind) LayoutFor(se core.SessionState) core.KindLayout {
	if k.LayoutFunc == nil {
		return k.Layout
	}
	return k.LayoutFunc(se)
}

// Steps are se's kind's lifecycle steps; none for a kind with none, or one that panics.
func Steps(r Contributions, se core.SessionState) []Step {
	var out []Step
	if sk, ok := KindOf(r, se.Kind); ok {
		IgnorePanic(func() { out = sk.Steps(se) })
	}
	return out
}

// KindEntry is a session kind as a contribution: registering one with the same kind shadows it until disposed.
type KindEntry struct {
	SessionKind
	Source string
}

func (KindEntry) ContributionKind() string   { return "session.kind" }
func (e KindEntry) ContributionName() string { return string(e.Spec().Kind) }

// Kinds are the session kinds, by Order then kind.
func Kinds(r Contributions) []SessionKind {
	var out []SessionKind
	for _, e := range ContributionsOf[KindEntry](r) {
		out = append(out, e.SessionKind)
	}
	slices.SortStableFunc(out, func(a, b SessionKind) int {
		return cmp.Or(cmp.Compare(a.Spec().Order, b.Spec().Order), strings.Compare(string(a.Spec().Kind), string(b.Spec().Kind)))
	})
	return out
}

// KindOf is the kind registered as k.
func KindOf(r Contributions, k core.Kind) (SessionKind, bool) {
	for _, e := range ContributionsOf[KindEntry](r) {
		if e.Spec().Kind == k {
			return e.SessionKind, true
		}
	}
	return nil, false
}

// Can says whether sessions of kind k can do c; an unknown kind can't.
func Can(r Contributions, k core.Kind, c Capability) bool {
	sk, ok := KindOf(r, k)
	ok2 := false
	if ok {
		IgnorePanic(func() { ok2 = sk.Can(c) })
	}
	return ok2
}

// Label is how se's kind reads for it: its kind's Label, else the kind's name.
func Label(r Contributions, se core.SessionState) string {
	out := string(se.Kind)
	if sk, ok := KindOf(r, se.Kind); ok {
		IgnorePanic(func() { out = sk.Label(se) })
	}
	return out
}

// CardChips are chips a plugin adds to what's said of every session, after its kind's: the PR a session raised.
type CardChips struct {
	Name   string
	Chips  func(se core.SessionState) []Chip
	Source string
}

func (CardChips) ContributionKind() string   { return "card.chips" }
func (c CardChips) ContributionName() string { return c.Name }

// Chips are se's chips: its kind's, then each CardChips contribution's.
func Chips(r Contributions, se core.SessionState) []Chip {
	var out []Chip
	if sk, ok := KindOf(r, se.Kind); ok {
		IgnorePanic(func() { out = sk.Chips(se) })
	}
	for _, cc := range ContributionsOf[CardChips](r) {
		IgnorePanic(func() { out = append(out, cc.Chips(se)...) })
	}
	return out
}

// SessionActions are actions a plugin adds to every session's strip, before its kind's.
type SessionActions struct {
	Name    string
	Actions func(se core.SessionState) []SessionAction
	Source  string
}

func (SessionActions) ContributionKind() string   { return "session.actions" }
func (a SessionActions) ContributionName() string { return a.Name }

// Actions are se's strip actions: each SessionActions contribution's, then its kind's, the primary one last. A
// contribution's Primary is dropped when its kind has one.
func Actions(r Contributions, se core.SessionState) []SessionAction {
	var out, kind []SessionAction
	for _, sa := range ContributionsOf[SessionActions](r) {
		IgnorePanic(func() { out = append(out, sa.Actions(se)...) })
	}
	if sk, ok := KindOf(r, se.Kind); ok {
		IgnorePanic(func() { kind = sk.Actions(se) })
	}
	if slices.ContainsFunc(kind, func(a SessionAction) bool { return a.Primary }) {
		for i := range out {
			out[i].Primary = false
		}
	}
	out = append(out, kind...)
	slices.SortStableFunc(out, func(a, b SessionAction) int {
		switch {
		case a.Primary == b.Primary:
			return 0
		case a.Primary:
			return 1
		}
		return -1
	})
	if n := len(out); n > 1 {
		for i := range out[:n-1] {
			out[i].Primary = false
		}
	}
	return out
}

// SessionDone says whether a session's work looks finished: Done answers why ("You approved the pull request."), or ""
// for not done or not its to say.
type SessionDone struct {
	Name   string
	Done   func(se core.SessionState) string
	Source string
}

func (SessionDone) ContributionKind() string   { return "session.done" }
func (d SessionDone) ContributionName() string { return d.Name }

// DoneReason is why se looks finished, the first SessionDone contribution's answer that isn't ""; "" for not finished.
func DoneReason(r Contributions, se core.SessionState) string {
	for _, d := range ContributionsOf[SessionDone](r) {
		why := ""
		IgnorePanic(func() { why = d.Done(se) })
		if why != "" {
			return why
		}
	}
	return ""
}

// SessionUnsaved says what ending a session would lose that only its contributor knows of: Unsaved answers what
// ("Your review isn't sent: 3 comments."), or "" for nothing.
type SessionUnsaved struct {
	Name    string
	Unsaved func(se core.SessionState) string
	Source  string
}

func (SessionUnsaved) ContributionKind() string   { return "session.unsaved" }
func (u SessionUnsaved) ContributionName() string { return u.Name }

// UnsavedReasons is what ending se would lose, each SessionUnsaved contribution's answer that isn't "".
func UnsavedReasons(r Contributions, se core.SessionState) []string {
	var out []string
	for _, u := range ContributionsOf[SessionUnsaved](r) {
		what := ""
		IgnorePanic(func() { what = u.Unsaved(se) })
		if what != "" {
			out = append(out, what)
		}
	}
	return out
}

// FrontSession is the session in front, if the Sessions service knows one.
func FrontSession(r Contributions) (core.SessionState, bool) {
	s, ok := SessionsOf(r)
	if !ok {
		return core.SessionState{}, false
	}
	var se core.SessionState
	ok = false
	IgnorePanic(func() { se, ok = s.Front() })
	return se, ok
}

// SessionByID is a session by id, if the Sessions service knows it.
func SessionByID(r Contributions, id core.SessionID) (core.SessionState, bool) {
	s, ok := SessionsOf(r)
	if !ok {
		return core.SessionState{}, false
	}
	var se core.SessionState
	ok = false
	IgnorePanic(func() { se, ok = s.Get(id) })
	return se, ok
}

// FrontCan says whether the session in front's kind can do c; false with no session in front.
func FrontCan(r Contributions, c Capability) bool {
	se, ok := FrontSession(r)
	return ok && Can(r, se.Kind, c)
}

// ForSession says whether a contribution scoped by kinds and a capability is shown for a session of kind k: k is
// one of kinds (any, with none), and k can do when (anything, with "").
func ForSession(r Contributions, k core.Kind, kinds []core.Kind, when Capability) bool {
	if len(kinds) > 0 && !slices.Contains(kinds, k) {
		return false
	}
	return when == "" || Can(r, k, when)
}
