package uireg

import (
	"time"

	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/ui"
)

// NeedsSource gives the queue its items: what waits on you. The asks of every session are one source; requests the
// agent answered, review requests, failing checks, agentbus or a plugin add their own.
type NeedsSource struct {
	Name string // unique among sources: "asks"
	// Items are the source's items now. It runs on the app's loop as the queue is drawn, so it answers from what it has.
	// An item answered or withdrawn simply isn't given any more.
	Items  func() []NeedsItem
	Source string
}

func (NeedsSource) ContributionKind() string   { return "needs.source" }
func (s NeedsSource) ContributionName() string { return s.Name }

// NeedsItem is one thing waiting on you: a question, a permission, a reply to read, a review request, a failing check,
// a held connection, a security-key touch.
type NeedsItem struct {
	ID      string // unique in its source
	From    string // its source's name; NeedsItems sets it
	Type    string // what kind of item: "network", "review-request"; its help anchor
	Group   string // the queue's filter it's under: GroupAgents, GroupBus, GroupCodeHost, GroupSandbox
	Mine    bool   // for you by name: the ME filter
	Session string // the session it's for, whose tab counts it; "" for none
	Icon    string // a glyph for its row
	Tone    string // a theme token: its edge, and its tab's badge
	Title   string
	Sub     string // its row's second line: "sandbox · flaky-e2e · go mod download"
	Created time.Time
	Expires time.Time // a countdown ring to then; zero for none
	// Banner draws it on its own at the top of the window, over everything, while it waits: a security-key touch, a
	// lost login.
	Banner bool
	// TakesKeys is a banner that takes the keys as it shows, so its keys answer it over whatever had focus: a
	// security-key touch, which something is waiting on now.
	TakesKeys bool
	// Dialog draws it in the middle of the window over a scrim, holding focus: a confirm of what the user just did.
	// Escape or a click on the scrim dismisses it.
	Dialog bool
	// Prompt asks for an answer from whoever is at its session (an agent's permission): while its Session is in front
	// (or it has none) it's drawn in the middle of the window over a scrim, holding focus, one at a time in the order
	// they came, once no key has gone down for the needs.prompt_pause; at once if none has since its session came to the
	// front or a prompt was last up. Behind another session it waits, and its session's tab calls for you. Escape, its
	// ✕ or a click on the scrim puts it off until its session next comes to the front; meanwhile the session's waiting
	// bar (kit.WaitingView) names it, and its Answer brings it back.
	Prompt bool

	// The item's face: Kicker, Title, Detail, Code, Body, Actions and Note in a widget.ActionCard. Draw, when set,
	// draws the whole item instead.
	Kicker, Detail, Code, Note string
	Body                       func(c *ui.Ctx)
	Actions                    []NeedsAction
	Draw                       func(c *ui.Ctx, key string, p ItemPlace)
	// Go lands where the item is answered: a question's thread, a request's reply, a review's findings. nil goes to its
	// session, or opens the queue on it when it has none.
	Go func()
	// Dismissed hears that a dialog was dismissed: Escape or a click on its scrim, its no.
	Dismissed func()
}

// NeedsAction is one of an item's buttons: Run, or else Command with Args.
type NeedsAction struct {
	Label   string
	Key     string // typed while the item has focus; an upper-case letter is ⇧ and the letter
	Primary bool
	Command string
	Args    registry.Args
	Run     func()
}

// ItemPlace is where an item is drawn: over the window (a prompt, a banner, a dialog: it says whose it is), or in a
// list of them (the queue, a tab's peek, the switcher's preview).
type ItemPlace struct {
	Over   bool
	Listed bool // in a list of items, away from where it arose: it says whose it is
	// UnderRow is drawn open under its row in a list, which says what it is, whose and where: the card leaves that to
	// the row and shows what answers it.
	UnderRow bool
	// TakeFocus is an item over the window that wants its answer now (a banner): drawn as an action card it takes
	// keyboard focus as it appears (widget.ActionCardOpts.TakeFocus), so its keys answer it over whatever had focus.
	TakeFocus bool
	// Dismiss puts the item off: its ✕ and Escape. Nil where it can't be.
	Dismiss func()
	// Prompt is a Prompt item up in the middle of the window, drawn as a prompt (widget.PromptCard); N of Of is its
	// place in the queue of its session's prompts.
	Prompt bool
	N, Of  int
}

// The queue's filters.
const (
	GroupAgents   = "agents"
	GroupBus      = "bus"
	GroupCodeHost = "codehost" // a code host's: its pull requests' activity
	GroupSandbox  = "sandbox"
)

// Key is the item's key in the queue: its source's name and its ID.
func (c NeedsItem) Key() string { return c.From + "/" + c.ID }

// Says is what the item says now, as a snooze until it changes compares it.
func (c NeedsItem) Says() string {
	return c.Kicker + "\x00" + c.Title + "\x00" + c.Sub + "\x00" + c.Detail + "\x00" + c.Code + "\x00" + c.Note
}

// NeedsItems are every source's items, by source name then in the order each gives them. A source that panics gives
// none.
func NeedsItems(r registry.Contributions) []NeedsItem {
	var out []NeedsItem
	for _, s := range registry.ContributionsOf[NeedsSource](r) {
		if s.Items == nil {
			continue
		}
		var is []NeedsItem
		registry.IgnorePanic(func() { is = s.Items() })
		for _, it := range is {
			it.From = s.Name
			out = append(out, it)
		}
	}
	return out
}

// TabPeek is a part of the card that opens under a session's tab while the pointer rests on it: the session's first
// item waiting on you, its agent's last activity. Draw draws it for session and says whether it drew anything.
type TabPeek struct {
	Name  string
	Order int
	Draw  func(c *ui.Ctx, session core.SessionID) bool
	// Card draws it on the session's card in Home › Now too: what it's doing, not what's answered elsewhere there.
	Card   bool
	Source string
}

func (TabPeek) ContributionKind() string   { return "tab.peek" }
func (p TabPeek) ContributionName() string { return p.Name }

// StripPart is a part a plugin adds to the session strip, after its steps: a chip about the session in front. Draw
// draws it for session, or nothing; its keys are its own to keep apart from the strip's.
type StripPart struct {
	Name   string
	Order  int
	Draw   func(c *ui.Ctx, session core.SessionID)
	Source string
}

func (StripPart) ContributionKind() string   { return "strip.part" }
func (p StripPart) ContributionName() string { return p.Name }
