package agentui

import (
	"errors"
	"fmt"

	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// waiting is the session in front's callout while something holds its agent, up or put off (a prompt, or a banner: a
// lost login, a key touch): what it is, and Answer, which brings it up again at once.
func (x *Needs) waiting(c *ui.Ctx, vc uireg.ViewCtx) {
	if vc.Session == nil {
		return
	}
	first, n := x.waitingIn(string(vc.Session.ID))
	if first == nil {
		return
	}
	more := ""
	if n > 1 {
		more = fmt.Sprintf("+%d more", n-1)
	}
	if widget.Callout(c, "waiting", widget.CalloutOpts{Tone: toneOf(c.Theme(), first.item), Kicker: "Waiting on you", Text: first.item.Title,
		More: more, Action: "Answer", Help: needsHelp + "#waiting"}) {
		_ = x.raisePrompts(vc.Session.ID)
	}
}

// waitingIn is the first item holding session's agent, snoozed ones left out, and how many there are.
func (x *Needs) waitingIn(session string) (first *needsRow, n int) {
	for _, r := range x.queue(nil) {
		if holds(r.item) && r.item.Session == session {
			if first == nil {
				first = r
			}
			n++
		}
	}
	return first, n
}

// holds says item holds its session's agent until it's answered: a prompt, or a banner.
func holds(it uireg.NeedsItem) bool { return it.Prompt || it.Banner }

// raisePrompts brings up what holds session's agent (the one in front for ""), what was put off too, a prompt with no
// pause.
func (x *Needs) raisePrompts(session core.SessionID) error {
	if session == "" {
		session = x.h.State().Focus
	}
	if first, _ := x.waitingIn(string(session)); first == nil {
		return errors.New("nothing in this session waits on you")
	}
	x.mu.Lock()
	for k, r := range x.rows {
		if r.item.Session == string(session) {
			delete(x.putOff, k)
		}
	}
	x.raise = session
	x.mu.Unlock()
	x.h.Redraw()
	return nil
}
