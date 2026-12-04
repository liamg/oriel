package draw

import (
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// TStateRunning is a StateMark's spinner.
var TStateRunning = theme.Declare("agent.tool.running", "status.working")

// What a StateMark shows.
const (
	MarkRunning = "running"
	MarkOK      = "ok"
	MarkFailed  = "failed"
	MarkWaiting = "waiting"
)

// StateMark is a state told by its shape as well as its colour, so it reads without telling colours apart: a spinner
// while running (since when), ✓ done, ✗ failed, ○ waiting.
func StateMark(c *ui.Ctx, key any, state string, since time.Time, size float32) {
	th := c.Theme()
	c.Box(key, ui.Style{W: ui.Px(size + 2), Main: ui.Center, Cross: ui.Center}, func(c *ui.Ctx) {
		switch state {
		case MarkRunning:
			widget.Busy(c, "spin", widget.LoadState{Phase: widget.Pending, Since: since}, widget.BusyOpts{Size: size, Clock: -1, Tone: th.C(TStateRunning)})
		case MarkOK:
			c.Text("g", "✓", widget.UIFont(size+1, th.C(TToolOK)))
		case MarkFailed:
			c.Text("g", "✗", widget.UIFont(size+1, th.C(TToolFailed)))
		default:
			c.Text("g", "○", widget.UIFont(size+1, th.C(theme.FgFaint)))
		}
	})
}

// turnDoneHold is how long a StatusMark shows its ✓ morph once a turn ends.
const turnDoneHold = 900 * time.Millisecond

type statusMarkState struct {
	was  core.Status
	done time.Time // when it went from working to quiet
}

type statusMarkKey struct{}

// statusGlyphs are a session status's shapes: red asks for you, so it's "!", not a failure's ✗.
var statusGlyphs = map[core.Status]string{core.StatusNeedsYou: "!", core.StatusPermission: "?", core.StatusCI: "◌", core.StatusReviewer: "…",
	core.StatusQuiet: "✓", core.StatusOff: "○"}

// StatusMark is a session's status told by its shape as well as its colour: a spinner while it works, ! when it needs
// you, ? when it asks permission, ◌ waiting on CI, … on a reviewer, ✓ quiet, ○ off.
// A turn's end: from working to quiet, the spinner closes into a ✓ and holds a moment before it's the quiet mark.
func StatusMark(c *ui.Ctx, key any, s core.Status, size float32) ui.ID {
	th := c.Theme()
	tone := th.C(kit.StatusTokens[s])
	return c.Box(key, ui.Style{W: ui.Px(size + 2), Main: ui.Center, Cross: ui.Center, Role: ui.RoleText, Label: string(s)}, func(c *ui.Ctx) {
		st := ui.State[statusMarkState](c, ui.Child(c.ID(), statusMarkKey{}))
		now := c.Now()
		if st.was == core.StatusWorking && s == core.StatusQuiet && !c.Still() {
			st.done = now
		}
		if s != core.StatusQuiet {
			st.done = time.Time{}
		}
		st.was = s
		switch g, ok := statusGlyphs[s]; {
		case !st.done.IsZero() && now.Before(st.done.Add(turnDoneHold)):
			c.WakeAt(st.done.Add(turnDoneHold))
			widget.Spinner(c, "done", widget.SpinnerOpts{Size: size, Tone: tone, Done: true, Name: string(s)})
		case s == core.StatusWorking:
			widget.Busy(c, "spin", widget.LoadState{Phase: widget.Pending}, widget.BusyOpts{Size: size, Clock: -1, Tone: tone})
		case ok:
			c.Text("g", g, widget.UIFont(size+1, tone))
		}
	})
}
