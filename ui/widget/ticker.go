package widget

import (
	"cmp"
	"fmt"
	"image/color"
	"strings"
	"time"

	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

var (
	tTickerBg    = theme.Declare("ticker.bg", "bg.surface")
	tTickerLabel = theme.Declare("ticker.label", "fg")
	tTickerText  = theme.Declare("ticker.text", "fg.muted")
	tTickerFaint = theme.Declare("ticker.faint", "fg.faint")
	tTickerCall  = theme.Declare("ticker.call", "accent")
	tTickerMark  = theme.Declare("ticker.mark", "fg.faint")
	tTickerRule  = theme.Declare("ticker.rule", "line")
)

// TickerH is a ticker's height.
const TickerH = 28

// TickerOpts is what a Ticker says.
type TickerOpts struct {
	Label   string      // who's working: "Claude"
	Doing   string      // what on: "Add a fuzz test for the limiter"
	Tool    string      // the call running's tool: "Bash"
	Call    string      // what the call runs: "go test -fuzz=FuzzBucket ./internal/ratelimit/"
	Since   time.Time   // when the call started, for its timer; zero for none
	Figures []string    // after the timer: "ctx 31%", "$1.84"
	Busy    bool        // its mark goes round while it works
	Tone    color.NRGBA // the mark's colour; ticker.mark when zero
	Action  string      // the expand control at its right: "Activity"
	Key     string      // the control's key: "⌘⇧A"
	Open    bool        // what it expands is open, so the control points down
	Help    string
}

// Ticker is one live line along an edge, what a docked panel shrinks to: a mark, who's working and on what, the call
// running with its timer, figures, and at the right a control to open what it stands for. It answers a click on it.
func Ticker(c *ui.Ctx, key any, o TickerOpts) bool {
	now := c.Now()
	timer := ""
	if !o.Since.IsZero() {
		d := max(now.Sub(o.Since), 0)
		timer = Elapsed(now, o.Since)
		c.WakeAt(o.Since.Add(d.Truncate(time.Second) + time.Second))
	}
	name := strings.Join(nonEmpty(o.Label, o.Doing, o.Tool+" "+o.Call, timer, cmp.Or(o.Action, "")), " · ")
	return Clickable(c, key, ui.Style{Dir: ui.Row, W: ui.Flex(1), H: ui.Px(TickerH), Pad: ui.PadXY(12, 0), Gap: 8, Cross: ui.Center, Fill: col(c, tTickerBg),
		Stroke: col(c, tTickerRule), Border: 1, Clip: true, Label: name, Help: o.Help}, func(c *ui.Ctx) {
		tone := o.Tone
		if tone == (color.NRGBA{}) {
			tone = col(c, tTickerMark)
		}
		if o.Busy {
			Spinner(c, "mark", SpinnerOpts{Size: 11, Tone: tone, Name: o.Label + " is working"})
		} else {
			c.Box("mark", ui.Style{W: ui.Px(7), H: ui.Px(7), Radius: 3.5, Fill: tone}, nil)
		}
		c.Box("label", ui.Style{Keep: true}, func(c *ui.Ctx) { c.Text("t", o.Label, uiText(c, 12, typeset.Medium, col(c, tTickerLabel))) })
		if o.Doing != "" {
			c.Text("on", "on", uiText(c, 11.5, typeset.Normal, col(c, tTickerFaint)))
			c.Text("doing", o.Doing, uiText(c, 11.5, typeset.Normal, col(c, tTickerText)))
		}
		if o.Tool != "" {
			sep(c, "s1")
			c.Text("tool", o.Tool, monoText(11, typeset.Normal, col(c, tTickerFaint), 0))
			c.Text("call", o.Call, monoText(11, typeset.Normal, col(c, tTickerCall), 0))
		}
		// What's running and its figures stay whole: the task and the call are cut first.
		c.Row("figures", ui.Style{Gap: 8, Cross: ui.Center, Keep: true}, func(c *ui.Ctx) {
			if timer != "" {
				sep(c, "s2")
				c.Text("timer", timer, monoText(11, typeset.Normal, col(c, tTickerText), 0))
			}
			for i, f := range o.Figures {
				sep(c, fmt.Sprint("s.", i))
				c.Text(fmt.Sprint("f.", i), f, monoText(11, typeset.Normal, col(c, tTickerFaint), 0))
			}
		})
		c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
		if o.Action != "" {
			c.Row("action", ui.Style{Gap: 6, Cross: ui.Center, Pad: ui.PadXY(8, 2), Radius: 5, Stroke: col(c, tTickerRule), Border: 1, Keep: true}, func(c *ui.Ctx) {
				c.Text("t", o.Action, uiText(c, 11.5, typeset.Medium, col(c, tTickerText)))
				if o.Key != "" {
					Keycap(c, "k", o.Key)
				}
				arrow := "▴"
				if o.Open {
					arrow = "▾"
				}
				c.Text("arrow", arrow, uiText(c, 10, typeset.Normal, col(c, tTickerFaint)))
			})
		}
	}).Clicked
}

// sep is a ticker's faint dot between parts.
func sep(c *ui.Ctx, key string) {
	c.Text(key, "·", monoText(11, typeset.Normal, col(c, tTickerFaint), 0))
}

func nonEmpty(parts ...string) []string {
	var out []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
