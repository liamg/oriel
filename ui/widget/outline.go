package widget

import (
	"cmp"
	"fmt"
	"image/color"
	"strings"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

var (
	tOutlineTwisty  = theme.Declare("outline.twisty", "fg.faint")
	tOutlineTitle   = theme.Declare("outline.title", "fg.muted")
	tOutlineCount   = theme.Declare("outline.count", "amber")
	tOutlineDivider = theme.Declare("outline.divider", "line")
	tOutlineMark    = theme.DeclareOn("outline.mark.bg", "alpha(accent, 8%)", "bg.surface")
)

// OutlineSection is one of an Outline's sections: a heading, then its body while it's open.
type OutlineSection struct {
	Key     string
	Title   string
	Count   int
	Tone    color.NRGBA // the count's colour; zero for outline.count
	Open    bool
	Grow    bool            // open, it shares the height left with the other open sections that grow
	Control func(c *ui.Ctx) // at the heading's right, before the count: a scope switch, a filter
	Body    func(c *ui.Ctx)
	// Opened counts the times the section was asked for (a key that opens it): each time it rises, its body takes
	// focus, to its DefaultFocus target. 0 leaves focus be.
	Opened int
}

type OutlineOpts struct {
	Label, Help string
	KeyMode     string // the keymap mode it takes keys in, for keys its owner maps; "outline" by default
}

// OutlineResult is the section whose heading was clicked or keyed this frame to fold or open it: its index, or -1.
type OutlineResult struct{ Toggled int }

type outlineState struct{ mark int }

// Outline is a column of sections, each a heading (⌄ or ›, its title, a control, its count) over its body while open;
// open sections that grow share the height left, and a rule parts each from the next. A click on a heading folds or
// opens it. With the focus on the outline itself, j and k (or Down and Up) mark a heading, and Enter or Space folds
// or opens it, l opens it and h folds it. The owner keeps which are open.
func Outline(c *ui.Ctx, key any, sections []OutlineSection, o OutlineOpts) OutlineResult {
	id := c.Next(key)
	st := ui.State[outlineState](c, id)
	st.mark = max(0, min(st.mark, len(sections)-1))
	res := OutlineResult{Toggled: -1}
	in := c.Interaction(id)
	for _, k := range in.Keys {
		if len(sections) == 0 {
			break
		}
		s := sections[st.mark]
		switch {
		case keyIs(k, "j", "Down"):
			st.mark = min(st.mark+1, len(sections)-1)
		case keyIs(k, "k", "Up"):
			st.mark = max(st.mark-1, 0)
		case keyIs(k, "CR", "Space"), keyIs(k, "l", "Right") && !s.Open, keyIs(k, "h", "Left") && s.Open:
			res.Toggled = st.mark
		}
	}
	c.Column(key, ui.Style{W: ui.Flex(1), H: ui.Flex(1), Focusable: true, KeyMode: cmp.Or(o.KeyMode, "outline"), Role: ui.RoleTree,
		Label: cmp.Or(o.Label, "Outline"), Help: o.Help}, func(c *ui.Ctx) {
		for i, s := range sections {
			sty := ui.Style{W: ui.Flex(1)}
			if s.Open && s.Grow {
				sty.H = ui.Flex(1)
			}
			sty.Clip = s.Open && s.Grow
			c.Column("s."+s.Key, sty, func(c *ui.Ctx) {
				if outlineHeading(c, s, in.Focused && i == st.mark, o.Help) {
					res.Toggled = i
				}
				if s.Open && s.Body != nil {
					// A growing body clips, so open sections share the height whatever their content's: what's in it scrolls.
					c.Column("body", ui.Style{W: ui.Flex(1), H: sty.H, Clip: s.Grow, Role: ui.RoleRegion, Label: s.Title, Help: o.Help,
						FocusOnOpen: s.Opened > 0, Reopened: s.Opened}, s.Body)
				}
			})
			RuleTone(c, fmt.Sprint("r.", s.Key), tOutlineDivider)
		}
	})
	if res.Toggled >= 0 {
		st.mark = res.Toggled
	}
	return res
}

// outlineHeading is a section's heading: ⌄ or ›, its title, its control and its count; it says whether it was clicked.
func outlineHeading(c *ui.Ctx, s OutlineSection, marked bool, help string) bool {
	twisty, fill := "›", render.Color{}
	if s.Open {
		twisty = "⌄"
	}
	if marked {
		fill = col(c, tOutlineMark)
	}
	open := s.Open
	return Clickable(c, "h", ui.Style{Dir: ui.Row, W: ui.Flex(1), H: ui.Px(28), Pad: ui.PadXY(10, 0), Gap: 6, Cross: ui.Center, Fill: fill,
		Role: ui.RoleTreeItem, Label: s.Title, Expanded: &open, Help: help, NoFocus: true}, func(c *ui.Ctx) {
		c.Box("tw", ui.Style{W: ui.Px(10)}, func(c *ui.Ctx) { c.Text("t", twisty, UIFont(13, col(c, tOutlineTwisty))) })
		c.Text("t", strings.ToUpper(s.Title), KickerFont(col(c, tOutlineTitle)))
		c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
		if s.Control != nil {
			s.Control(c)
		}
		tone := s.Tone
		if tone.A == 0 {
			tone = col(c, tOutlineCount)
		}
		Badge(c, "n", s.Count, BadgeOpts{Fill: tone})
	}).Clicked
}
