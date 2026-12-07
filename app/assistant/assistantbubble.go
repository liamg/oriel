package assistant

import (
	"context"
	"fmt"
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

// Bubbles: what Ori says by itself shows beside the desk buddy, one at a time, the rest stacked behind it. A bubble
// stays bubbleFor, or while the pointer's on it, then shrinks into the buddy's count; clicking the buddy brings the
// stack back.

var (
	tBubbleBg   = theme.DeclareOn("assistant.bubble.bg", "alpha(bg.raised, 97%)", "bg.base")
	tBubbleEdge = theme.Declare("assistant.bubble.edge", "alpha(accent, 40%)")
)

const (
	bubbleFor   = 12 * time.Second
	typingPause = 3 * time.Second // a new bubble waits this long after a key
	bubbleWidth = 314
)

type bubble struct {
	seq    int
	text   string
	at     time.Time
	items  []conversation.Item // what it offers
	gaps   []string            // the gaps it's about: Not now dismisses them
	topic  string
	urgent bool
}

// bubbles is the stack, on the loop: shown is whether it's up, until is when it goes unless hovered.
type bubbles struct {
	stack  []bubble
	seen   int          // the last entry put on the stack
	took   map[int]bool // the entries that became bubbles: counted by the stack, not as unread
	shown  bool
	drawn  int  // the seq of the last bubble drawn
	over   bool // the pointer was on it last frame: it stays
	until  time.Time
	spoken int
}

// bubbleUp puts what Ori said by itself since last time on the stack and shows it; with the buddy hidden it comes as
// a notification instead. It's spoken when the user has been talking to Ori by voice.
func (x *Assistant) bubbleUp(log []conversation.Entry) {
	now := x.h.Clock().Now()
	for _, e := range log {
		if e.Seq <= x.bubbles.seen || !(x.talkReply(e) || unprompted(e)) || e.Text == "" {
			continue
		}
		x.bubbles.seen = e.Seq
		if x.bubbles.took == nil {
			x.bubbles.took = map[int]bool{}
		}
		x.bubbles.took[e.Seq] = true
		if x.open {
			continue // it's in the window already
		}
		if !x.bool("assistant.buddy") {
			x.h.Notify(core.Notice{ID: "assistant.remark", Severity: core.SevInfo, Source: "assistant", Title: "Ori", Text: e.Text,
				Actions: []core.Action{{Title: "Open Ori", Command: "assistant.open"}}})
			continue
		}
		x.stackBubble(bubble{seq: e.Seq, text: e.Text, at: e.At, items: e.Items, gaps: x.remarks.gaps, topic: x.topics.of[e.Seq],
			urgent: x.remarks.urgent && e.How == remarkHow})
		x.remarks.gaps, x.remarks.urgent = nil, false
		x.bubbles.shown, x.bubbles.until = true, now.Add(bubbleFor)
		if x.speaksRemarks(log) && x.h.Available("voice.speak", nil) {
			kit.RunOrNotify(x.h, "assistant", "voice.speak", registry.Args{"text": e.Text})
		}
	}
}

// stackBubble puts b on the stack: urgent ones first, then oldest first.
func (x *Assistant) stackBubble(b bubble) {
	s := x.bubbles.stack
	i := len(s)
	if b.urgent {
		i = slices.IndexFunc(s, func(o bubble) bool { return !o.urgent })
		if i < 0 {
			i = len(s)
		}
	}
	x.bubbles.stack = slices.Insert(s, i, b)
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

// bubbleView is the top of the stack, beside the buddy on whichever side has room.
func (x *Assistant) bubbleView(c *ui.Ctx) {
	if x.talk.on {
		x.listening(c)
		return
	}
	b := &x.bubbles
	if !b.shown || len(b.stack) == 0 || !x.bool("assistant.buddy") || x.open {
		return
	}
	now := c.Now()
	if !now.Before(b.until) && !b.over {
		b.shown = false
		return
	}
	top := b.stack[0]
	if top.seq != b.drawn {
		if k := c.LastKey(); k.After(x.talk.ended) && now.Sub(k) < typingPause {
			b.until = k.Add(typingPause + bubbleFor)
			c.WakeAt(k.Add(typingPause))
			return
		}
		b.drawn = top.seq
	}
	c.WakeAt(b.until)
	th := c.Theme()
	c.Column("ori-bubble", x.bubbleStyle(c, "Ori says"), func(c *ui.Ctx) {
		c.Row("head", ui.Style{W: ui.Flex(1), Gap: 6}, func(c *ui.Ctx) {
			in := widget.Clickable(c, "say", ui.Style{W: ui.Flex(1), Label: top.text, Tooltip: "Discuss it with Ori"}, func(c *ui.Ctx) {
				widget.Rich(c, top.seq, markdown.Spans(top.text), bubbleWidth-48, widget.UIFont(13, th.C(theme.Fg)), widget.RichOpts{})
			})
			if b.over = in.Hovered; in.Hovered {
				b.until = now.Add(bubbleFor)
			}
			if in.Clicked {
				x.discuss(top)
			}
			if widget.IconButton(c, "dismiss", "✕", widget.IconButtonOpts{Label: "Dismiss", Size: 18, Help: assistantHelp + "#remarks"}) {
				x.dropBubble()
			}
		})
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
		if len(b.stack) > 1 {
			c.Row("stack", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
				c.Text("n", fmt.Sprintf("1 of %d", len(b.stack)), widget.MonoFont(10.5, th.C(theme.FgFaint)))
				c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
				if widget.Button(c, "next", "Next ›", widget.ButtonOpts{Ghost: true, Help: assistantHelp + "#remarks"}) {
					b.stack, b.until = b.stack[1:], now.Add(bubbleFor)
				}
				if widget.Button(c, "clear", "Clear all", widget.ButtonOpts{Ghost: true, Help: assistantHelp + "#remarks"}) {
					x.clearBubbles()
				}
			})
		}
	})
}

// discuss opens Ori's window on what b is about.
func (x *Assistant) discuss(b bubble) {
	x.clearBubbles()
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

// bubbleStyle is a bubble's, beside the buddy on whichever side has room.
func (x *Assistant) bubbleStyle(c *ui.Ctx, label string) ui.Style {
	th := c.Theme()
	r := render.Rect{Min: x.buddy.place.At, Max: render.Point{X: x.buddy.place.At.X + buddySize.X, Y: x.buddy.place.At.Y + buddySize.Y}}
	at := render.Point{X: r.Min.X - 6, Y: r.Max.Y - 14}
	self := render.Point{X: 1, Y: 1}
	if r.Min.X < bubbleWidth+12 {
		at.X, self.X = r.Max.X+6, 0
	}
	return ui.Style{W: ui.Px(bubbleWidth), Z: ui.LayerDesk, Float: &ui.Float{Point: &at, Self: self}, Fill: th.C(tBubbleBg),
		Stroke: th.C(tBubbleEdge), Border: 1, Radius: 12, Pad: ui.PadXY(12, 10), Gap: 8, Role: ui.RoleGroup, Label: label,
		Enter: &ui.Transition{Fade: true, Shift: render.Point{Y: 8}}, Exit: &ui.Transition{Fade: true}}
}

// showBubbles brings the stack back up, saying whether there was one.
func (x *Assistant) showBubbles() bool {
	if len(x.bubbles.stack) == 0 || x.bubbles.shown {
		return false
	}
	x.bubbles.shown, x.bubbles.until = true, x.h.Clock().Now().Add(bubbleFor)
	return true
}

// dropBubble takes the top bubble away, showing the next if there is one.
func (x *Assistant) dropBubble() {
	if b := &x.bubbles; len(b.stack) > 0 {
		b.stack, b.until = b.stack[1:], x.h.Clock().Now().Add(bubbleFor)
		b.shown = len(b.stack) > 0
	}
}

func (x *Assistant) clearBubbles() {
	x.bubbles.stack, x.bubbles.shown = nil, false
}
