package widget

import (
	"image/color"
	"strings"

	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

// CalloutOpts is a callout: a line across a view that says what holds it up, with the button that deals with it.
type CalloutOpts struct {
	Tone   color.NRGBA // its edge, mark, kicker and button
	Kicker string      // upper-case before the text: "WAITING ON YOU"
	Text   string      // what it's about; a line too narrow cuts it with "…"
	More   string      // muted after the text: "+1 more"
	Action string      // its button's label: "Answer"
	Key    string      // a key cap on the button
	Help   string
	Label  string // its accessible name; the kicker by default
}

// Callout draws a callout the width of its parent and says whether its button was pressed.
func Callout(c *ui.Ctx, key any, o CalloutOpts) bool {
	th := c.Theme()
	label := o.Label
	if label == "" {
		label = o.Kicker
	}
	pressed := false
	c.Row(key, ui.Style{W: ui.Flex(1), H: ui.Px(38), Pad: ui.PadXY(14, 0), Gap: 10, Cross: ui.Center, Fill: alpha(o.Tone, 0.12),
		Stroke: alpha(o.Tone, 0.5), Border: 1, Role: ui.RoleGroup, Label: label, Help: o.Help}, func(c *ui.Ctx) {
		c.Box("edge", ui.Style{W: ui.Px(3), H: ui.Px(18), Radius: 2, Fill: o.Tone}, nil)
		if o.Kicker != "" {
			c.Text("kicker", strings.ToUpper(o.Kicker), KickerFont(o.Tone))
		}
		c.Box("text", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) { c.Text(nil, o.Text, UIFont(12.5, th.C(theme.Fg))) })
		if o.More != "" {
			c.Text("more", o.More, UIFont(12, th.C(theme.FgMuted)))
		}
		if o.Action != "" {
			pressed = Button(c, "act", o.Action, ButtonOpts{Primary: true, Tone: o.Tone, Key: o.Key, Help: o.Help})
		}
	})
	return pressed
}
