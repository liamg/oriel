package widget

import (
	"image/color"
	"strings"

	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

var (
	tBarBg    = theme.Declare("actionbar.bg", "bg.surface")
	tBarLine  = theme.Declare("actionbar.line", "line")
	tBarTitle = theme.Declare("actionbar.title", "fg")
	tBarFact  = theme.Declare("actionbar.fact", "fg.muted")
	tBarNote  = theme.Declare("actionbar.note", "fg.muted")
)

// BarFact is something true of what an ActionBar heads, after its title: a branch, a ticket, the agent's state.
type BarFact struct {
	Key     string
	Text    string
	Tone    color.NRGBA // zero: actionbar.fact
	Chip    bool        // drawn as a Chip: a state
	Dot     bool        // a dot in its tone before it
	Link    bool        // it acts when clicked
	Tooltip string
}

// BarAction is a button at an ActionBar's right. The Primary one is drawn big.
type BarAction struct {
	Label    string
	Key      string // its key cap: "⌘⏎"
	Primary  bool
	Off      string // why it can't be pressed now; "" while it can
	Note     string // before it: "3 open"
	NoteTone color.NRGBA
	Busy     bool
}

type ActionBarOpts struct {
	Badge     string // the kind of thing it heads, outlined in BadgeTone: "PLAN"
	BadgeTone color.NRGBA
	Title     string
	Facts     []BarFact
	// Trail is drawn at the right, before the actions: the steps of a StepTrack.
	Trail   func(c *ui.Ctx)
	Actions []BarAction
	Menu    []MenuItem // the ⋯ menu at the far right; none for no menu
	Height  float32    // 46 if 0
	Help    string
	Label   string // its accessible name
}

// ActionBarResult is what was done to an ActionBar this frame: each index -1 for nothing.
type ActionBarResult struct {
	Fact, Action, Menu int
	Renamed            bool // the title was double-clicked
}

type actionBarState struct {
	widths map[string]float32 // each fact's width when it last showed
}

const barGap = 10

// ActionBar is a header row across what it heads: a badge, a title, and facts that fold behind "…" when the bar is
// too narrow for them; at its right a trail, then the actions, the primary one big, and a ⋯ menu. The right side never
// folds, so the primary action is always in view.
func ActionBar(c *ui.Ctx, key any, o ActionBarOpts) ActionBarResult {
	res := ActionBarResult{Fact: -1, Action: -1, Menu: -1}
	h := o.Height
	if h == 0 {
		h = 46
	}
	st := ui.State[actionBarState](c, c.Next(key))
	if st.widths == nil {
		st.widths = map[string]float32{}
	}
	c.Column(key, ui.Style{W: ui.Flex(1)}, func(c *ui.Ctx) {
		c.Row("bar", ui.Style{W: ui.Flex(1), H: ui.Px(h), Pad: ui.PadXY(16, 0), Gap: barGap, Cross: ui.Center, Fill: col(c, tBarBg), Role: ui.RoleToolbar,
			Label: o.Label, Help: o.Help}, func(c *ui.Ctx) {
			if o.Badge != "" {
				c.Row("badge", ui.Style{Pad: ui.PadXY(6, 2), Cross: ui.Center, Stroke: o.BadgeTone, Border: 1, Radius: 3, Keep: true, Role: ui.RoleText,
					Label: o.Badge}, func(c *ui.Ctx) {
					c.Text(nil, strings.ToUpper(o.Badge), monoText(10, typeset.SemiBold, o.BadgeTone, .1))
				})
			}
			title := Clickable(c, "title", ui.Style{Clip: true, Role: ui.RoleText, Label: o.Title, Help: o.Help, NoFocus: true}, func(c *ui.Ctx) {
				c.Text(nil, o.Title, uiText(c, 14, typeset.SemiBold, col(c, tBarTitle)))
			})
			res.Renamed = title.DoubleClicked
			fit := barFit(c, c.Next("facts"), st, o.Facts)
			c.Row("facts", ui.Style{W: ui.Flex(1), Gap: barGap, Cross: ui.Center, Clip: true}, func(c *ui.Ctx) {
				for i, f := range o.Facts[:fit] {
					fid := c.Next(f.Key)
					if barFactNode(c, f, o.Help) {
						res.Fact = i
					}
					if r, ok := c.Rect(fid); ok {
						st.widths[f.Key] = r.Dx()
					}
				}
				if fit < len(o.Facts) {
					items := make([]MenuItem, len(o.Facts)-fit)
					for i, f := range o.Facts[fit:] {
						items[i] = MenuItem{Label: f.Text, Help: o.Help, Disabled: !f.Link}
					}
					if i := MenuButton(c, "more", items, MenuButtonOpts{Label: "More", Glyph: "…", Size: 22, Width: 260, Help: o.Help}); i >= 0 {
						res.Fact = fit + i
					}
				}
			})
			if o.Trail != nil {
				c.Row("trail", ui.Style{Gap: 8, Cross: ui.Center, Keep: true}, o.Trail)
			}
			for i, a := range o.Actions {
				c.Row(i, ui.Style{Gap: 8, Cross: ui.Center, Keep: true}, func(c *ui.Ctx) {
					if a.Note != "" {
						tone := a.NoteTone
						if tone == (color.NRGBA{}) {
							tone = col(c, tBarNote)
						} else {
							c.Box("dot", ui.Style{W: ui.Px(7), H: ui.Px(7), Radius: 3.5, Fill: tone}, nil)
						}
						c.Text("note", a.Note, monoText(11, typeset.Normal, tone, 0))
					}
					if Button(c, "b", a.Label, ButtonOpts{Primary: a.Primary, Ghost: !a.Primary, Big: a.Primary, Key: a.Key, Disabled: a.Off != "",
						Why: a.Off, Busy: a.Busy, Help: o.Help}) {
						res.Action = i
					}
				})
			}
			if len(o.Menu) > 0 {
				res.Menu = MenuButton(c, "menu", o.Menu, MenuButtonOpts{Label: "More actions", Glyph: "⋯", Size: 24, Width: 220, Help: o.Help})
			}
		})
		c.Box("rule", ui.Style{W: ui.Flex(1), H: ui.Px(1), Fill: col(c, tBarLine)}, nil)
	})
	return res
}

// barFit is how many of the facts fit the row they're drawn in, from their widths when last drawn.
func barFit(c *ui.Ctx, id ui.ID, st *actionBarState, facts []BarFact) int {
	r, ok := c.Rect(id)
	if !ok {
		return len(facts)
	}
	const more = 22 + barGap
	var used float32
	for i, f := range facts {
		w, known := st.widths[f.Key]
		if !known {
			return len(facts)
		}
		if i > 0 {
			used += barGap
		}
		used += w
		room := r.Dx()
		if i < len(facts)-1 {
			room -= more
		}
		if used > room {
			return i
		}
	}
	return len(facts)
}

// barFactNode draws a fact, and says whether it was clicked.
func barFactNode(c *ui.Ctx, f BarFact, help string) bool {
	tone := f.Tone
	if tone == (color.NRGBA{}) {
		tone = col(c, tBarFact)
	}
	body := func(c *ui.Ctx) {
		if f.Dot {
			c.Box("dot", ui.Style{W: ui.Px(7), H: ui.Px(7), Radius: 3.5, Fill: tone}, nil)
		}
		if f.Chip {
			Chip(c, "chip", f.Text, tone, help)
			return
		}
		c.Text("t", f.Text, monoText(11, typeset.Normal, tone, 0))
	}
	st := ui.Style{Dir: ui.Row, Gap: 6, Cross: ui.Center, Keep: true, Tooltip: f.Tooltip, Help: help, Role: ui.RoleText, Label: f.Text}
	if f.Chip {
		st.Role, st.Label = ui.RoleNone, "" // the chip names itself
	}
	if !f.Link {
		c.Row(f.Key, st, body)
		return false
	}
	st.Role = ui.RoleLink
	return Clickable(c, f.Key, st, body).Clicked
}
