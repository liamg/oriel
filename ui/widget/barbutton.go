package widget

import (
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

var tBarButtonOn = theme.DeclareOn("barbutton.active.bg", "alpha(accent, 10%)", "bg.surface")

type BarButtonOpts struct {
	Label   string // its accessible name, and its tooltip
	Tooltip string // when it should say more than Label
	Help    string
	Icon    func(c *ui.Ctx, fg render.Color)
	Badge   int  // what's new, shown beside the icon; none at 0
	On      bool // lit, while what it opens shows
}

// BarButton is a title bar's button: an icon and a count of what's new, lit while what it opens shows, as Ori's is.
// It takes no focus, so a click leaves the keys where they were. It reports a click.
func BarButton(c *ui.Ctx, key any, o BarButtonOpts) bool {
	tip := o.Tooltip
	if tip == "" {
		tip = o.Label
	}
	fg, fill := col(c, tIconButtonFg), render.Color{}
	if o.On {
		fg, fill = col(c, tSegOnFg), col(c, tBarButtonOn)
	}
	return Clickable(c, key, ui.Style{Dir: ui.Row, H: ui.Px(24), Pad: ui.PadXY(6, 0), Gap: 5, Cross: ui.Center, Radius: 6, Fill: fill,
		Label: o.Label, Tooltip: tip, Selected: o.On, Help: o.Help, NoFocus: true}, func(c *ui.Ctx) {
		if o.Icon != nil {
			o.Icon(c, fg)
		}
		Badge(c, "n", o.Badge, BadgeOpts{Size: 8.5})
	}).Clicked
}
