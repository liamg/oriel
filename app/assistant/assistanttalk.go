package assistant

import (
	"errors"
	"strings"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/markdown"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// Push-to-talk: ⌥Space starts Ori listening without its window, through the window's dictation; ⌥Space again, or
// a pause, sends what was heard, and esc drops it. The answer comes as a bubble. A ⌘-click on Ori listens the same
// way, and what's heard starts a thread in Ori's window instead.

// TalkKeyMode is the keymap mode while Ori listens.
const TalkKeyMode = "assistant.talking"

var errNoDictation = errors.New("push-to-talk needs dictation: turn on voice.dictation")

// talk is a push-to-talk, on the loop.
type talk struct {
	want   bool // asked to start: the next frame does, with the window's dictation
	thread bool // what's heard starts a thread in Ori's window
	on     bool
	target ui.ID
	d      widget.Dictator
	state  widget.DictationState
	ended  time.Time // when it last stopped: the keys that ended it aren't typing
}

func (x *Assistant) talkCommands() []registry.Command {
	return []registry.Command{
		{ID: "assistant.talk.toggle", Grant: registry.Open, Title: "Talk to Ori without opening its window; again to send", Args: registry.NoArgs,
			Run: func(registry.Ctx, registry.Args) error {
				if x.talk.on {
					x.endTalk(true)
				} else {
					x.talk.want, x.talk.thread = true, false
				}
				x.h.Redraw()
				return nil
			}},
		{ID: "assistant.talk.cancel", Grant: registry.Open, Title: "Stop talking to Ori, sending nothing", Args: registry.NoArgs,
			Available: func(registry.Args) bool { return x.talk.on }, Run: func(registry.Ctx, registry.Args) error {
				x.endTalk(false)
				return nil
			}},
	}
}

func (x *Assistant) talkKeys() []registry.Keymap {
	return []registry.Keymap{
		{Mode: "global", Keys: "<M-Space>", Command: "assistant.talk.toggle", Desc: "Talk to Ori"},
		{Mode: TalkKeyMode, Keys: "<Esc>", Command: "assistant.talk.cancel", Desc: "Stop talking"},
	}
}

// talkFrame starts a push-to-talk asked for, follows the one going on, and sends it when the dictation stops by
// itself.
func (x *Assistant) talkFrame(c *ui.Ctx) {
	t := &x.talk
	t.target = c.Next("ori-talk")
	c.Box("ori-talk", ui.Style{}, nil)
	if t.want {
		t.want = false
		d, ok := ui.Service[widget.Dictator](c)
		if !ok {
			x.report(errNoDictation)
			return
		}
		if err := d.Start(t.target); err != nil {
			return // the Dictator says why
		}
		t.d, t.on, t.state = d, true, widget.DictationState{Listening: true}
	}
	if !t.on {
		return
	}
	st := t.d.State(t.target)
	if st.Text != "" || !st.Listening {
		t.state = st
	}
	if !st.Listening {
		x.endTalk(true)
		return
	}
	c.WakeAt(c.Now().Add(ui.DecorInterval * 2))
}

// endTalk stops listening, sending what was heard when send.
func (x *Assistant) endTalk(send bool) {
	t := &x.talk
	if !t.on {
		return
	}
	t.on, t.ended = false, x.h.Clock().Now()
	if t.state.Listening {
		t.state = t.d.State(t.target)
	}
	t.d.Stop()
	text := strings.TrimSpace(t.state.Text)
	thread := t.thread
	t.state, t.thread = widget.DictationState{}, false
	if !send || text == "" {
		return
	}
	if thread {
		x.sayIn("", text, false)
		kit.RunOrNotify(x.h, "assistant", "assistant.open", nil)
		return
	}
	in := ""
	if b := &x.bubbles; b.shown && len(b.queue) > 0 {
		in = b.queue[0].topic
	}
	x.sayIn(in, text, true)
}

// listening is the bubble while Ori listens: what it's heard so far.
func (x *Assistant) listening(c *ui.Ctx) {
	th := c.Theme()
	heard := x.talk.state.Text
	if heard == "" {
		heard = "Listening…"
	}
	c.Column("ori-listening", x.bubbleStyle(c, "Ori is listening"), func(c *ui.Ctx) {
		widget.Rich(c, "heard", markdown.Spans(heard), bubbleWidth-24, widget.UIFont(13, th.C(theme.Fg)), widget.RichOpts{})
		keys := "⌥Space to send · esc to cancel"
		if x.talk.thread {
			keys = "click Ori to send · esc to cancel"
		}
		c.Text("keys", keys, widget.MonoFont(10.5, th.C(theme.FgFaint)))
	})
}

// listenPose is the face while it listens: eyes wide on the user, the head lifting with the mic's level.
func (x *Assistant) listenPose(p *orbPose) {
	p.Yaw, p.Pitch, p.Open, p.Talk, p.Gesture = 0, 4, 8, 0, handsRest
	p.Bounce = int8(min(1, x.talk.state.Level) * 10)
}
