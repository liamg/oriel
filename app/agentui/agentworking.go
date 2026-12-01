package agentui

import (
	"fmt"
	"strings"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

const workingHelp = "agent/console#working"

// workingLine says the agent's turn is running: moving dots, who's working, and for how long. It draws nothing
// while the agent is idle.
func workingLine(c *ui.Ctx, key any, se core.SessionState, width ui.Size) {
	a := se.Agent
	if !a.Working {
		return
	}
	th := c.Theme()
	who := kit.ProviderNameIn(c, a.Provider) + " is working"
	c.Row(key, ui.Style{W: width, Gap: 10, Cross: ui.Center, Pad: ui.PadXY(2, 4)}, func(c *ui.Ctx) {
		widget.Dots(c, "dots", widget.DotsOpts{Tone: th.C(theme.StatusWorking), Name: who, Help: workingHelp})
		c.Text("who", who, widget.UIFont(12, th.C(theme.FgMuted)))
		if !a.TurnStarted.IsZero() {
			if c.WindowFocused() && c.WindowVisible() {
				c.WakeAt(c.Now().Truncate(time.Second).Add(time.Second)) // its clock, which holds behind another app
			}
			c.Text("for", "· "+kit.Duration(c.Now().Sub(a.TurnStarted)), widget.MonoFont(10.5, th.C(theme.FgFaint)))
		}
	})
}

// activityPeek is a session's agent under its tab's peek: what it's doing now, or the last thing it did.
func (x *Console) activityPeek(c *ui.Ctx, session core.SessionID) bool {
	s, ok := x.h.Session(session)
	if !ok {
		return false
	}
	se := s.Snapshot()
	line := lastActivity(se)
	if line == "" && !se.Agent.Working {
		return false
	}
	th := c.Theme()
	c.Column("activity", ui.Style{W: ui.Flex(1), Gap: 4}, func(c *ui.Ctx) {
		workingLine(c, "working", se, ui.Flex(1))
		if line != "" {
			c.Row("last", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
				c.Text("t", line, widget.MonoFont(10.5, th.C(theme.FgFaint)))
			})
		}
	})
	return true
}

// lastActivity is the agent's last step, in a line: the tool it ran, else the first line of what it said.
func lastActivity(se core.SessionState) string {
	for i := len(se.Transcript) - 1; i >= 0; i-- {
		it := se.Transcript[i]
		switch it.Kind {
		case core.ItemTool:
			if it.Title != "" {
				return it.Title
			}
			return it.Tool
		case core.ItemAssistant:
			line, _, _ := strings.Cut(strings.TrimSpace(core.PlainMarkdown(it.Text)), "\n")
			return line
		}
	}
	return ""
}

// ticker is the session in front's agent on one line, the drawer shrunk: who, the request it's on, the call running and
// for how long, how full its context is and what it has cost. A click opens the drawer.
func (x *Console) ticker(c *ui.Ctx) bool {
	se, ok := x.front()
	if !ok {
		return false
	}
	th := c.Theme()
	a := se.Agent
	o := widget.TickerOpts{Label: kit.ProviderNameIn(c, a.Provider), Busy: a.Working, Action: "Activity", Key: kit.BoundKey(x.h, "agent.console.toggle", nil),
		Help: workingHelp, Tone: th.C(theme.StatusQuiet)}
	if a.Working {
		o.Tone = th.C(theme.StatusWorking)
	}
	for _, t := range se.Threads {
		if t.Busy {
			o.Doing = t.Heading()
		}
	}
	if it, ok := runningCall(se); ok {
		o.Tool, o.Call, o.Since = it.Tool, strings.TrimSpace(strings.TrimPrefix(it.Title, it.Tool)), it.Time
	}
	if s := a.Stats; s.ContextMax > 0 {
		o.Figures = append(o.Figures, fmt.Sprintf("ctx %d%%", s.Context*100/s.ContextMax))
	}
	if a.Stats.Cost > 0 {
		o.Figures = append(o.Figures, fmt.Sprintf("$%.2f", a.Stats.Cost))
	}
	return widget.Ticker(c, "ticker", o)
}

// runningCall is the tool call the agent's turn is waiting on, if one is running.
func runningCall(se core.SessionState) (core.Item, bool) {
	if !se.Agent.Working {
		return core.Item{}, false
	}
	for i := len(se.Transcript) - 1; i >= 0; i-- {
		if it := se.Transcript[i]; it.Kind == core.ItemTool && !it.Done && it.Agent == "" {
			return it, true
		}
	}
	return core.Item{}, false
}
