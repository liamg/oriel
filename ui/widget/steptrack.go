package widget

import (
	"cmp"
	"fmt"
	"image/color"

	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

var (
	tStepDone    = theme.Declare("steptrack.done", "fg.faint")
	tStepCurrent = theme.Declare("steptrack.current", "accent")
	tStepAhead   = theme.Declare("steptrack.ahead", "fg.ghost")
	tStepArrow   = theme.Declare("steptrack.arrow", "fg.ghost")
	tStepOnBg    = theme.DeclareOn("steptrack.current.bg", "alpha(accent, 10%)", "bg.surface")
)

// StepState is where a lifecycle is at one of its steps.
type StepState uint8

const (
	StepAhead   StepState = iota // not reached yet
	StepCurrent                  // where it is now
	StepDone                     // passed
)

// Step is one step of a lifecycle in a StepTrack: Build, Ship, Merged.
type Step struct {
	Label   string
	Count   string // a figure after it: "2/7"
	State   StepState
	Off     bool // it can't be gone to now
	Tooltip string
}

type StepTrackOpts struct {
	Label, Help string
}

// StepTrack is a lifecycle's steps in a row, split by arrows: each done (✓), the current one in the accent, those
// ahead dim. It answers the step clicked, or -1.
func StepTrack(c *ui.Ctx, key any, steps []Step, o StepTrackOpts) int {
	clicked := -1
	c.Row(key, ui.Style{Gap: 4, Cross: ui.Center, Role: ui.RoleList, Label: cmp.Or(o.Label, "Steps"), Help: o.Help}, func(c *ui.Ctx) {
		for i, s := range steps {
			if i > 0 {
				c.Text(fmt.Sprint("arrow", i), "→", MonoFont(10, col(c, tStepArrow)))
			}
			tone, weight, fill := col(c, tStepAhead), typeset.Normal, color.NRGBA{}
			switch s.State {
			case StepDone:
				tone = col(c, tStepDone)
			case StepCurrent:
				tone, weight, fill = col(c, tStepCurrent), typeset.SemiBold, col(c, tStepOnBg)
			}
			if Clickable(c, i, ui.Style{Dir: ui.Row, Gap: 5, Cross: ui.Center, Pad: ui.PadXY(7, 3), Radius: 5, Fill: fill, Role: ui.RoleListItem,
				Selected: s.State == StepCurrent, Disabled: s.Off, Label: s.Label, Tooltip: s.Tooltip, Help: o.Help}, func(c *ui.Ctx) {
				if s.State == StepDone {
					c.Text("ok", "✓", MonoFont(10, tone))
				}
				c.Text("t", s.Label, ui.TextStyle{Font: typeset.FontSpec{Family: typeset.UI, Size: 12, Weight: weight}, Color: tone})
				if s.Count != "" {
					c.Text("n", s.Count, MonoFont(10, tone))
				}
			}).Clicked && !s.Off {
				clicked = i
			}
		}
	})
	return clicked
}
