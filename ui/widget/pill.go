package widget

import (
	"image/color"
	"strings"

	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

var (
	tPillEdge = theme.Declare("pill.edge", "line")
	tPillText = theme.Declare("pill.text", "fg.muted")
	tPillMark = theme.Declare("pill.mark", "fg.faint")
)

// PillOpts is a Pill's mark, before its text in Tone: ✓ for a check that holds, ! for one that doesn't.
type PillOpts struct {
	Mark string
	Tone color.NRGBA // the mark's colour; pill.mark when zero
	Help string
}

// Pill is a status in a few words, in their own case, as a row of checks says it; Chip is the capitals' pill.
func Pill(c *ui.Ctx, key any, text string, o PillOpts) ui.ID {
	tone := o.Tone
	if tone == (color.NRGBA{}) {
		tone = col(c, tPillMark)
	}
	return c.Row(key, ui.Style{Pad: ui.PadXY(10, 4), Gap: 6, Cross: ui.Center, Stroke: col(c, tPillEdge), Border: 1, Radius: 12, Help: o.Help,
		Role: ui.RoleText, Label: strings.TrimSpace(o.Mark + " " + text), Keep: true}, func(c *ui.Ctx) {
		if o.Mark != "" {
			c.Text("m", o.Mark, monoText(10.5, typeset.SemiBold, tone, 0))
		}
		c.Text("t", text, uiText(c, 12, typeset.Normal, col(c, tPillText)))
	})
}
