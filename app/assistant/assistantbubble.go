package assistant

import (
	"context"
	"slices"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/markdown"
	"github.com/liamg/oriel/conversation"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// Bubbles: what Ori says by itself waits in a queue, most pressing first, and shows beside the desk buddy one at a
// time, in a lull: you're there, not typing, and nothing waits on you. What needs you shows at once. A bubble stays
// bubbleFor, or while the pointer's on it; the next waits for the next lull, bubbleGap on at least.

var (
	tBubbleBg   = theme.DeclareOn("assistant.bubble.bg", "alpha(bg.raised, 97%)", "bg.base")
	tBubbleEdge = theme.Declare("assistant.bubble.edge", "alpha(accent, 40%)")
)

const (
	bubbleFor   = 12 * time.Second
	typingPause = 3 * time.Second // what needs you waits this long after a key
	bubbleWidth = 314
	bubbleGap   = 2 * time.Minute // the least between two bubbles
	bubblePadX  = 14
	bubbleClose = 18               // room kept on the text's right for ✕
	lullWorking = 20 * time.Second // with an agent working, this long since a key is a lull
	lullIdle    = 2 * time.Minute  // with none, this long
	presentFor  = 5 * time.Minute  // used within this long, you're there
	blockedFor  = 3 * time.Minute  // a session that came to need you this recently holds what can wait
)

// Priorities, most pressing first: what needs you, what happened, then what's only of interest.
const (
	prioNow = iota
	prioNews
	prioAside
	prioMuse // a passing thought, with no thread
)

// bubbleKeep is how long a queued bubble of each priority waits before it's let go: it stays in its thread.
var bubbleKeep = [...]time.Duration{prioNow: 24 * time.Hour, prioNews: 8 * time.Hour, prioAside: 2 * time.Hour, prioMuse: 20 * time.Minute}

type bubble struct {
	seq    int
	text   string
	at     time.Time
	items  []conversation.Item // what it offers
	gaps   []string            // the gaps it's about: Not now dismisses them
	topic  string
	prio   int
	speak  bool
	raised bool // it's come up once: it comes again only when asked
	musing bool // a passing thought: no thread, and gone once it's gone
	tip    bool // a gap spotted in code: no thread unless discussed, and gone once it's gone
}

// loose says b has no thread of its own: talking about it starts one.
func (b bubble) loose() bool { return b.musing || b.tip }

// bubbles is the queue, on the loop: shown is whether its top is up, until is when it goes unless hovered.
type bubbles struct {
	queue   []bubble
	seen    int // the last entry looked at
	shown   bool
	over    bool                         // the pointer was on it last frame: it stays
	until   time.Time                    // when the bubble up goes
	closed  time.Time                    // when the last one went
	blocked map[core.SessionID]time.Time // when each session waiting on you came to, as first seen
}

// bubbleUp queues what Ori said since last time with its window shut, by itself or answering you; with the buddy
// hidden it comes as a notification instead.
func (x *Assistant) bubbleUp(log []conversation.Entry) {
	for _, e := range log {
		if e.Seq <= x.bubbles.seen || e.Kind != conversation.KindReply || e.Text == "" {
			continue
		}
		x.bubbles.seen = e.Seq
		if x.open {
			continue // it's in the window already
		}
		if !x.bool("assistant.buddy") {
			x.h.Notify(core.Notice{ID: "assistant.remark", Severity: core.SevInfo, Source: "assistant", Title: "Ori", Text: e.Text,
				Actions: []core.Action{{Title: "Open Ori", Command: "assistant.open"}}})
			continue
		}
		x.queueBubble(bubble{seq: e.Seq, text: e.Text, at: e.At, items: e.Items, topic: x.topics.of[e.Seq],
			prio: x.prioOf(e), speak: x.speaksRemarks(log)})
		x.remarks.urgent = false
	}
}

// prioOf is how pressing what Ori said is: an answer to you or an urgent remark comes now; a read, the brief or the
// retro only in a lull with nothing else to say.
func (x *Assistant) prioOf(e conversation.Entry) int {
	switch {
	case e.How == "" || e.How == remarkHow && x.remarks.urgent:
		return prioNow
	case e.How == readHow || e.How == briefHow || e.How == retroHow:
		return prioAside
	}
	return prioNews
}

// queueBubble puts b in the queue, behind those as pressing; the one up stays up.
func (x *Assistant) queueBubble(b bubble) {
	q := x.bubbles.queue
	from := 0
	if x.bubbles.shown {
		from = min(1, len(q))
	}
	i := from + len(q[from:])
	if j := slices.IndexFunc(q[from:], func(o bubble) bool { return o.prio > b.prio }); j >= 0 {
		i = from + j
	}
	x.bubbles.queue = slices.Insert(q, i, b)
}

// lull says whether a bubble of priority prio may come up now, else when to look again (zero: on the next input).
// Untouched since Oriel opened, you're taken to be there.
func (x *Assistant) lull(c *ui.Ctx, prio int) (bool, time.Time) {
	now, key, used := c.Now(), c.LastKey(), c.LastUsed()
	if !x.buddy.focused || !x.quietUntil().IsZero() || !used.IsZero() && now.Sub(used) >= presentFor {
		return false, time.Time{}
	}
	if prio == prioNow {
		if wait := key.Add(typingPause); key.After(x.talk.ended) && now.Before(wait) {
			return false, wait
		}
		return true, time.Time{}
	}
	if until := x.justBlocked(now); !until.IsZero() {
		return false, until
	}
	quiet := lullIdle
	if slices.ContainsFunc(x.h.State().Sessions, func(s core.SessionState) bool { return !s.Archived && s.Status == core.StatusWorking }) {
		quiet = lullWorking
	}
	wait := key.Add(quiet)
	if w := x.bubbles.closed.Add(bubbleGap); w.After(wait) {
		wait = w
	}
	if now.Before(wait) {
		return false, wait
	}
	return true, time.Time{}
}

// justBlocked is when the hold of the last session to come to need you ends, while one that did lately still does;
// zero for none. A session long waiting on you holds nothing; one already waiting when Ori first looked, neither.
func (x *Assistant) justBlocked(now time.Time) time.Time {
	b := &x.bubbles
	first := b.blocked == nil
	if first {
		b.blocked = map[core.SessionID]time.Time{}
	}
	var until time.Time
	for _, s := range x.h.State().Sessions {
		if s.Archived || !needsYou(s.Status) {
			delete(b.blocked, s.ID)
			continue
		}
		at, ok := b.blocked[s.ID]
		if !ok && !first {
			at = now
		}
		b.blocked[s.ID] = at
		if end := at.Add(blockedFor); !at.IsZero() && now.Before(end) && end.After(until) {
			until = end
		}
	}
	return until
}

// bubbleSoon lets go of what's waited too long, and brings the most pressing that hasn't come up yet up in a lull.
func (x *Assistant) bubbleSoon(c *ui.Ctx) {
	b := &x.bubbles
	now := c.Now()
	stale := func(o bubble) bool { return now.Sub(o.at) > bubbleKeep[o.prio] }
	if b.shown && len(b.queue) > 0 && stale(b.queue[0]) {
		b.shown = false
	}
	b.queue = slices.DeleteFunc(b.queue, stale)
	i := slices.IndexFunc(b.queue, func(o bubble) bool { return !o.raised })
	if b.shown || i < 0 {
		return
	}
	if ok, again := x.lull(c, b.queue[i].prio); !ok {
		if !again.IsZero() {
			c.WakeAt(again)
		}
		return
	}
	top := b.queue[i]
	b.queue = slices.Insert(slices.Delete(b.queue, i, i+1), 0, top)
	x.raise(now)
}

// raise brings the top of the queue up now.
func (x *Assistant) raise(now time.Time) {
	b := &x.bubbles
	b.shown, b.until, b.queue[0].raised = true, now.Add(bubbleFor), true
	if top := b.queue[0]; top.speak && x.h.Available("voice.speak", nil) {
		kit.RunOrNotify(x.h, "assistant", "voice.speak", registry.Args{"text": top.text})
	}
}

// speaksRemarks says whether remarks are spoken: speech is on, and the user's last turn with Ori was spoken.
func (x *Assistant) speaksRemarks(log []conversation.Entry) bool {
	if x.str("voice.speech") == "off" {
		return false
	}
	for i := len(log) - 1; i >= 0; i-- {
		if log[i].Kind == conversation.KindUser {
			return log[i].Voice
		}
	}
	return false
}

// bubbleView is the top of the queue, when it's up, beside the buddy on whichever side has room.
func (x *Assistant) bubbleView(c *ui.Ctx) {
	if x.talk.on {
		x.listening(c)
		return
	}
	b := &x.bubbles
	if !x.bool("assistant.buddy") || x.open {
		return
	}
	x.bubbleSoon(c)
	if len(b.queue) == 0 {
		x.museSoon(c)
	}
	if !b.shown || len(b.queue) == 0 {
		return
	}
	now := c.Now()
	if !now.Before(b.until) && !b.over {
		b.shown, b.closed = false, now // unread: it waits in Unread
		if b.queue[0].loose() {
			b.queue = b.queue[1:] // with no thread to wait in, it passes
		}
		return
	}
	top := b.queue[0]
	c.WakeAt(b.until)
	th := c.Theme()
	c.Column("ori-bubble", x.bubbleStyle(c, "Ori says"), func(c *ui.Ctx) {
		tip := "Discuss it with Ori"
		if top.loose() {
			tip = "Answer Ori"
		}
		in := widget.Clickable(c, "say", ui.Style{W: ui.Flex(1), Pad: ui.Insets{R: bubbleClose}, Label: top.text, Tooltip: tip, NoHover: true}, func(c *ui.Ctx) {
			markdown.Text(c, x.h, top.seq, top.text, bubbleWidth-2*bubblePadX-bubbleClose, widget.UIFont(13, th.C(theme.Fg)), kit.MarkdownOpts{})
		})
		if b.over = in.Hovered; in.Hovered {
			b.until = now.Add(bubbleFor)
		}
		switch {
		case in.Clicked && top.loose():
			x.looseChat(top)
		case in.Clicked:
			x.discuss(top)
		}
		c.Box("close", ui.Style{Float: &ui.Float{At: render.Point{X: 1}, Self: render.Point{X: 1}, Offset: render.Point{X: -6, Y: 6}}}, func(c *ui.Ctx) {
			if widget.IconButton(c, "dismiss", "✕", widget.IconButtonOpts{Label: "Dismiss", Size: 18, Help: assistantHelp + "#remarks"}) {
				x.dropBubble()
			}
		})
		if top.musing {
			return
		}
		c.Row("offers", ui.Style{W: ui.Flex(1), Gap: 6, Wrap: true}, func(c *ui.Ctx) {
			for i, o := range x.bubbleOffers(top) {
				if widget.Button(c, i, o.label, widget.ButtonOpts{Primary: i == 0, Help: assistantHelp + "#remarks"}) {
					x.dropBubble()
					x.report(o.run())
				}
			}
			if widget.Button(c, "discuss", "Discuss", widget.ButtonOpts{Ghost: true, Help: assistantHelp + "#remarks"}) {
				x.discuss(top)
			}
			if len(top.gaps) > 0 && widget.Button(c, "not-now", "Not now", widget.ButtonOpts{Ghost: true, Help: assistantHelp + "#gaps"}) {
				x.dismissGap(top.gaps...)
				x.dropBubble()
			}
		})
	})
}

// discuss opens Ori's window on what b is about; a loose bubble starts a thread.
func (x *Assistant) discuss(b bubble) {
	if b.loose() {
		x.looseChat(b)
		return
	}
	x.dropBubble()
	x.openTopic(b.topic)
	kit.RunOrNotify(x.h, "assistant", "assistant.open", nil)
}

type bubbleOffer struct {
	label string
	run   func() error
}

// bubbleOffers are what b offers, three at most. A row that would only go to the session in front becomes that
// session's next step, or goes.
func (x *Assistant) bubbleOffers(b bubble) []bubbleOffer {
	st := x.h.State()
	var out []bubbleOffer
	for _, it := range b.items {
		if len(out) == 3 {
			break
		}
		if it.Session == "" || core.SessionID(it.Session) != st.Focus {
			out = append(out, bubbleOffer{it.Title, func() error { return x.pickItem(it) }})
			continue
		}
		i := slices.IndexFunc(st.Sessions, func(se core.SessionState) bool { return se.ID == st.Focus })
		if i < 0 {
			continue
		}
		for _, a := range registry.Actions(x.h, st.Sessions[i]) {
			if a.Primary && a.Off == "" && !slices.ContainsFunc(out, func(o bubbleOffer) bool { return o.label == a.Label }) {
				out = append(out, bubbleOffer{a.Label, func() error { return x.h.Run(context.Background(), a.Command, a.Args) }})
			}
		}
	}
	return out
}

// bubbleStyle is a bubble's: on the buddy's left, rising from its foot, or on whichever side and way has room.
func (x *Assistant) bubbleStyle(c *ui.Ctx, label string) ui.Style {
	th := c.Theme()
	fl := &ui.Float{To: x.buddy.id, At: render.Point{Y: 1}, Self: render.Point{X: 1, Y: 1}, Offset: render.Point{X: -6, Y: -14}, Flip: true, FlipX: true}
	return ui.Style{W: ui.Px(bubbleWidth), Z: ui.LayerDesk, Float: fl, Fill: th.C(tBubbleBg),
		Stroke: th.C(tBubbleEdge), Border: 1, Radius: 12, Pad: ui.PadXY(bubblePadX, 12), Gap: 12, Role: ui.RoleGroup, Label: label,
		Enter: &ui.Transition{Fade: true, Shift: render.Point{Y: 8}}, Exit: &ui.Transition{Fade: true}}
}

// dropBubble lets the bubble up go: it stays in its thread. The next waits for the next lull.
func (x *Assistant) dropBubble() {
	if b := &x.bubbles; b.shown && len(b.queue) > 0 {
		b.queue, b.shown, b.closed = b.queue[1:], false, x.h.Clock().Now()
	}
}

// readAll empties the queue: everything in it stays in its thread.
func (x *Assistant) readAll() {
	x.bubbles.queue, x.bubbles.shown = nil, false
}

// readBubble takes what's queued from topic id out: it's been read there.
func (x *Assistant) readBubble(id string) {
	b := &x.bubbles
	if b.shown && len(b.queue) > 0 && b.queue[0].topic == id && !b.queue[0].loose() {
		b.shown = false
	}
	b.queue = slices.DeleteFunc(b.queue, func(o bubble) bool { return o.topic == id && !o.loose() })
}
