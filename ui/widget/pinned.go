package widget

import (
	"cmp"
	"image/color"

	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

var (
	tPinnedBg     = theme.Declare("pinned.bg", "bg.surface")
	tPinnedRule   = theme.Declare("pinned.rule", "line")
	tPinnedKicker = theme.Declare("pinned.kicker", "fg.faint")
	tPinnedText   = theme.Declare("pinned.text", "fg")
	tPinnedNote   = theme.Declare("pinned.note", "fg.faint")
)

// PinnedOpts is what a Pinned bar says.
type PinnedOpts struct {
	Kicker string      // what it is, in capitals before the line: "PR #790"
	Line   string      // the one line it says folded: the change's intent
	Note   string      // after the line, faint: who and where
	Tone   color.NRGBA // the kicker's colour; pinned.kicker when zero
	Key    string      // the key that unfolds it, shown on it: "gb"
	Label  string      // its accessible name
	Help   string
}

// Pinned is a one-line summary pinned over a scrolling view, unfolding in place to its full body (body) on a click or
// when open is set by its owner's key; a second click folds it. It answers whether it's open now.
func Pinned(c *ui.Ctx, key any, open *bool, o PinnedOpts, body func(c *ui.Ctx)) bool {
	tone := o.Tone
	if tone == (color.NRGBA{}) {
		tone = col(c, tPinnedKicker)
	}
	c.Column(key, ui.Style{W: ui.Flex(1), Fill: col(c, tPinnedBg), Role: ui.RoleRegion, Label: cmp.Or(o.Label, o.Line), Help: o.Help}, func(c *ui.Ctx) {
		arrow := "▸"
		if *open {
			arrow = "▾"
		}
		if Clickable(c, "line", ui.Style{Dir: ui.Row, W: ui.Flex(1), H: ui.Px(32), Pad: ui.PadXY(14, 0), Gap: 8, Cross: ui.Center, Clip: true,
			Label: cmp.Or(o.Label, o.Line), Selected: *open, Help: o.Help}, func(c *ui.Ctx) {
			c.Text("arrow", arrow, uiText(c, 10, typeset.Normal, col(c, tPinnedNote)))
			if o.Kicker != "" {
				c.Box("kicker", ui.Style{Keep: true}, func(c *ui.Ctx) { c.Text("t", o.Kicker, monoText(9.5, typeset.SemiBold, tone, .1)) })
			}
			c.Text("line", o.Line, uiText(c, 12.5, typeset.Medium, col(c, tPinnedText)))
			if o.Note != "" {
				c.Text("note", o.Note, monoText(10.5, typeset.Normal, col(c, tPinnedNote), 0))
			}
			c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
			if o.Key != "" {
				c.Box("key", ui.Style{Keep: true}, func(c *ui.Ctx) { Keycap(c, "k", o.Key) })
			}
		}).Clicked {
			*open = !*open
		}
		if *open && body != nil {
			c.Column("body", ui.Style{W: ui.Flex(1), Pad: ui.Insets{L: 34, R: 14, B: 12}}, body)
		}
		c.Box("rule", ui.Style{W: ui.Flex(1), H: ui.Px(1), Fill: col(c, tPinnedRule)}, nil)
	})
	return *open
}
