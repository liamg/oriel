package widget

import (
	"strings"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/ui"
)

type MenuItem struct {
	Label     string
	Shortcut  string
	Detail    string // dim, at the right: where it comes from ("gopls")
	Icon      string // a glyph before the label, in IconTone
	IconTone  render.Color
	Help      string
	Disabled  bool
	Separator bool // a line, not an item
	Heading   bool // a group's name, in small capitals; not an item
	Checkable bool // a box before the label, ticked when Checked
	Checked   bool
}

type MenuOpts struct {
	Width     float32 // 250 by default
	MaxHeight float32 // past it, the items scroll; no limit if 0
	Help      string
}

type menuState struct{ hi int }

// Menu is a list of commands (the context menu in 28-help). j/k or Down/Up move the highlight, Enter
// chooses, Escape closes; the pointer highlights and a click chooses. It returns the item chosen this frame,
// or -1, and whether it was closed without a choice.
func Menu(c *ui.Ctx, key any, items []MenuItem, o MenuOpts) (chosen int, closed bool) {
	id := c.Next(key)
	in := c.Interaction(id)
	st := ui.State[menuState](c, id)
	chosen = -1
	usable := func(i int) bool {
		return i >= 0 && i < len(items) && !items[i].Separator && !items[i].Heading && !items[i].Disabled
	}
	step := func(d int) {
		for i, n := st.hi+d, 0; n < len(items); i, n = i+d, n+1 {
			i = (i + len(items)) % len(items)
			if usable(i) {
				st.hi = i
				return
			}
		}
	}
	if !usable(st.hi) {
		step(1)
	}
	for _, k := range in.Keys {
		switch {
		case keyIs(k, "j", "Down"):
			step(1)
		case keyIs(k, "k", "Up"):
			step(-1)
		case keyIs(k, "CR") && usable(st.hi):
			chosen = st.hi
		case k.Key == "Esc":
			closed = true
		}
	}
	w := o.Width
	if w == 0 {
		w = 250
	}
	h, scroll := ui.Size{}, false
	if o.MaxHeight > 0 && menuHeight(items) > o.MaxHeight {
		h, scroll = ui.Px(o.MaxHeight), true
	}
	c.Column(key, ui.Style{W: ui.Px(w), H: h, ScrollY: scroll, Pad: ui.PadXY(0, 4), Fill: col(c, tMenuBg), Stroke: col(c, tMenuBorder), Border: 1, Radius: 6,
		Enter: dropIn, Exit: fade, Focusable: true, KeyMode: "menu", Help: o.Help, Role: ui.RoleMenu}, func(c *ui.Ctx) {
		for i, it := range items {
			if it.Separator {
				c.Box(i, ui.Style{W: ui.Flex(1), H: ui.Px(9), Pad: ui.PadXY(0, 4)}, func(c *ui.Ctx) {
					c.Box("line", ui.Style{W: ui.Flex(1), H: ui.Px(1), Fill: col(c, tMenuSeparator)}, nil)
				})
				continue
			}
			if it.Heading {
				c.Row(i, ui.Style{W: ui.Flex(1), H: ui.Px(24), Pad: ui.Insets{L: 12, R: 12, T: 6}, Cross: ui.Center}, func(c *ui.Ctx) {
					c.Text("h", strings.ToUpper(it.Label), monoText(9, typeset.SemiBold, col(c, tMenuShortcut), .14))
				})
				continue
			}
			ii := c.Interaction(c.Next(i))
			if ii.Hovered && usable(i) {
				st.hi = i
			}
			if ii.Clicked && usable(i) {
				chosen = i
			}
			fill := render.Color{}
			if i == st.hi {
				fill = col(c, tMenuHover)
			}
			fg := col(c, tMenuFg)
			if it.Disabled {
				fg = col(c, tDisabledFg)
			}
			c.Row(i, ui.Style{W: ui.Flex(1), H: ui.Px(30), Pad: ui.PadXY(12, 0), Cross: ui.Center, Fill: fill, EaseFill: true, Interactive: true, NoHover: true,
				Disabled: it.Disabled, Cursor: render.CursorPointer, Help: it.Help, Role: ui.RoleMenuItem, Label: it.Label, Selected: it.Checked, Gap: 8,
				Enter: CascadeIn(i)},
				func(c *ui.Ctx) {
					if it.Checkable {
						box, tick := render.Color{}, col(c, tMenuBorder)
						if it.Checked {
							box, tick = col(c, tToggleOn), col(c, tPrimaryFg)
						}
						c.Box("check", ui.Style{W: ui.Px(14), H: ui.Px(14), Radius: 3, Fill: box, Stroke: col(c, tMenuBorder), Border: 1, Main: ui.Center,
							Cross: ui.Center}, func(c *ui.Ctx) {
							if it.Checked {
								c.Text("tick", "✓", uiText(c, 10, typeset.SemiBold, tick))
							}
						})
					}
					if it.Icon != "" {
						tone := it.IconTone
						if tone.A == 0 {
							tone = col(c, tMenuShortcut)
						}
						c.Text("icon", it.Icon, uiText(c, 11, typeset.Normal, tone))
					}
					c.Text("label", it.Label, uiText(c, 12.5, typeset.Normal, fg))
					if it.Shortcut != "" || it.Detail != "" {
						c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
					}
					if it.Detail != "" {
						c.Text("detail", it.Detail, monoText(10, typeset.Normal, col(c, tMenuShortcut), 0))
					}
					if it.Shortcut != "" {
						kbd(c, it.Shortcut)
					}
				})
		}
	})
	return chosen, closed
}

// kbd is a key cap (base.css .kbd).
func kbd(c *ui.Ctx, label string) {
	c.Row("kbd", ui.Style{Pad: ui.PadXY(5, 1), Fill: col(c, tMenuBg), Stroke: col(c, tMenuBorder), Border: 1, Radius: 4}, func(c *ui.Ctx) {
		c.Text(nil, label, monoText(10, typeset.Medium, col(c, tMenuShortcut), 0))
	})
}

// catcher is a transparent float over the whole window, under a popup, that closes it when clicked.
// It shares the popup's help.
func catcher(c *ui.Ctx, key any, z int, help string) bool {
	return Scrim(c, key, ScrimOpts{Z: z, Help: help}, nil)
}

type ScrimOpts struct {
	Z    int
	Fill render.Color
	Help string
}

// Scrim is a float over the whole window, under the dialog body builds in it. It reports a click on the scrim itself,
// or an Escape that nothing in the dialog took (passed up from a focused button, a card), either of which closes the
// dialog; the dialog is Interactive, so a click on it isn't one.
func Scrim(c *ui.Ctx, key any, o ScrimOpts, body func(c *ui.Ctx)) bool {
	in := c.Interaction(c.Next(key))
	closed := in.Clicked
	for _, k := range in.Keys {
		closed = closed || k.Key == "Esc" && k.Mods == 0
	}
	size := c.Size()
	st := ui.Style{W: ui.Px(size.X), H: ui.Px(size.Y), Z: o.Z, Fill: o.Fill, Interactive: true, Help: o.Help, KeyMode: ScrimKeyMode,
		Float: &ui.Float{Point: &render.Point{}}}
	body = frosted(c, &st, body)
	c.Box(key, st, body)
	return closed
}

// frosted is a scrim's body, under it what the scrim covers blurred and tinted its fill, when the theme's blur
// effect is on: its fill goes, the frost tints in its place.
func frosted(c *ui.Ctx, st *ui.Style, body func(c *ui.Ctx)) func(c *ui.Ctx) {
	blur := float32(c.Theme().Effect("blur"))
	if blur <= 0 || st.Fill.A == 0 {
		return body
	}
	tint := st.Fill
	st.Fill = render.Color{}
	return func(c *ui.Ctx) {
		c.Box("frost", ui.Style{Float: &ui.Float{Fill: true}, W: ui.Flex(1), H: ui.Flex(1)}, func(c *ui.Ctx) {
			c.Paint("blur", ui.Flex(1), ui.Flex(1), func(f render.Frame, r render.Rect) { f.Effect(render.Blur, r, 12*blur, tint) })
		})
		if body != nil {
			body(c)
		}
	}
}

// ScrimKeyMode is a scrim's: the keys a dialog over it doesn't take reach it.
const ScrimKeyMode = "scrim"

// ContextMenuHelp is the context menu's own help page.
const ContextMenuHelp = "ui/context-menu"

type ContextResult struct {
	Chosen int    // the item chosen this frame, or -1
	Help   string // set when "Help" was chosen: the target's help id
	Open   bool   // the menu is showing after this frame
}

type contextState struct {
	open bool
	at   render.Point
}

// ContextMenu opens items where target is right-clicked. If target (or what it's in) has a help id, the
// last item is always Help for it.
func ContextMenu(c *ui.Ctx, key any, target ui.ID, items []MenuItem) ContextResult {
	res := ContextResult{Chosen: -1}
	id := c.Next(key)
	st := ui.State[contextState](c, id)
	if p := c.Interaction(target).Context; p != nil {
		c.ClaimContext(target)
		st.open, st.at = true, *p
		c.Focus(ui.Child(c.Next(key), "menu")) // the menu, built below
	}
	if !st.open {
		return res
	}
	help := c.Help(target)
	all := items
	if help != "" {
		if len(all) > 0 {
			all = append(all[:len(all):len(all)], MenuItem{Separator: true})
		}
		all = append(all, MenuItem{Label: "? Help", Shortcut: "K", Help: help})
	}
	z := max(ui.LayerPopup, c.LayerOf(target)+1) // over what was right-clicked: a dialog's text too
	if catcher(c, struct{ k any }{key}, z, ContextMenuHelp) {
		st.open = false
		return res
	}
	const w = 250
	at, size := st.at, c.Size()
	if at.X+w > size.X {
		at.X -= w
	}
	if h := menuHeight(all); at.Y+h > size.Y {
		at.Y = max(0, size.Y-h)
	}
	var chosen int
	var closed bool
	c.Box(key, ui.Style{Z: z, Float: &ui.Float{Point: &at}}, func(c *ui.Ctx) {
		chosen, closed = Menu(c, "menu", all, MenuOpts{Width: w, Help: ContextMenuHelp})
	})
	switch {
	case closed:
		st.open = false
	case chosen >= 0 && help != "" && chosen == len(all)-1:
		res.Help, st.open = help, false
		c.RequestHelp(help)
	case chosen >= 0:
		res.Chosen, st.open = chosen, false
	}
	res.Open = st.open
	return res
}

// menuHeight is the height a menu of items takes unscrolled.
func menuHeight(items []MenuItem) float32 {
	total := float32(8)
	for _, it := range items {
		switch {
		case it.Separator:
			total += 9
		case it.Heading:
			total += 24
		default:
			total += 30
		}
	}
	return total
}

type PopoverOpts struct {
	Label string // its accessible name
	Width float32
	Help  string
}

// Popover shows body in a card under anchor while *open, flipped above or leftwards where it would leave the
// window. Escape or a click outside closes it.
func Popover(c *ui.Ctx, key any, anchor ui.ID, open *bool, o PopoverOpts, body func(c *ui.Ctx)) {
	id := c.Next(key)
	st := ui.State[modalState](c, id)
	if !*open {
		st.shown = false
		return
	}
	if hasKey(c.Interaction(id).Keys, "Esc") || catcher(c, struct{ k any }{key}, ui.LayerPopup, o.Help) {
		*open, st.shown = false, false
		return
	}
	if !st.shown {
		st.shown = true
		c.Focus(id)
	}
	w := ui.Size{}
	if o.Width > 0 {
		w = ui.Px(o.Width)
	}
	c.Column(key, ui.Style{W: w, Pad: ui.Pad(12), Gap: 8, Fill: col(c, tMenuBg), Stroke: col(c, tMenuBorder), Border: 1, Radius: 8, Z: ui.LayerPopup,
		Enter: dropIn, Exit: fade,
		Float: &ui.Float{To: anchor, At: render.Point{Y: 1}, Offset: render.Point{Y: 4}, Flip: true, FlipX: true}, Focusable: true, KeyMode: "popover", Help: o.Help,
		Role: ui.RoleDialog, Label: o.Label}, body)
}
