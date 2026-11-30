package widget

import (
	"slices"
	"strings"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/ui"
)

// Suggestion is one of what a Suggest field offers.
type Suggestion struct {
	Value  string // what picking it gives
	Label  string // what's shown; Value when ""
	Detail string // dim, at the right: a person's name, "team"
}

func (s Suggestion) label() string {
	if s.Label != "" {
		return s.Label
	}
	return s.Value
}

type SuggestOpts struct {
	InputOpts
	Max int // the most suggestions shown; 8 by default
}

type SuggestResult struct {
	InputResult
	Picked string // the suggestion picked this frame, with ⏎, Tab or a click; "" for none
}

type suggestState struct {
	hi     int
	hidden bool // Escape put the list away until the text changes
}

// suggestRowH is a suggestion's row.
const suggestRowH = 28

// Suggest is a one-line Input that offers what of items matches what's typed in a list under it while it has focus.
// Down and Up (^N and ^P) move the highlight, ⏎ or Tab picks it, a click picks one, and Escape puts the list away;
// ⏎ with no list submits what's typed. A pick leaves the field focused, for the next.
func Suggest(c *ui.Ctx, key any, text *string, items []Suggestion, o SuggestOpts) SuggestResult {
	id := c.Next(key)
	in := c.Interaction(id)
	listID := c.Next(struct{ k any }{key})
	st := ui.State[suggestState](c, listID)
	limit := o.Max
	if limit <= 0 {
		limit = 8
	}
	rowID := func(i int) ui.ID { return ui.Path(listID, i) }
	shown := Matches(items, *text, limit)
	var res SuggestResult
	pick := func(i int) {
		if i >= 0 && i < len(shown) {
			res.Picked = shown[i].Value
		}
	}
	held := false
	for i := range shown {
		ri := c.Interaction(rowID(i))
		held = held || ri.Held
		if ri.Clicked {
			pick(i)
		}
	}
	open := func() bool { return !o.Disabled && (in.Focused || held) && !st.hidden && len(shown) > 0 }
	keys := make([]render.KeyEvent, 0, len(in.Keys))
	for _, k := range in.Keys {
		if !open() || res.Picked != "" {
			keys = append(keys, k)
			continue
		}
		switch {
		case keyIs(k, "Down") || k.Key == "n" && k.Mods == render.ModCtrl:
			st.hi = (st.hi + 1) % len(shown)
		case keyIs(k, "Up") || k.Key == "p" && k.Mods == render.ModCtrl:
			st.hi = (st.hi - 1 + len(shown)) % len(shown)
		case k.Mods == 0 && (k.Key == "CR" || k.Key == "Tab"):
			pick(st.hi)
		case k.Mods == 0 && k.Key == "Esc":
			st.hidden = true
		default:
			keys = append(keys, k)
		}
	}
	res.InputResult = field(c, key, text, o.InputOpts, &fieldExtra{keys: keys})
	if res.Picked != "" {
		*text, st.hi, st.hidden = "", 0, false
		res.Changed = true
		c.RequestFocus(id)
		return res
	}
	if res.Changed {
		st.hi, st.hidden = 0, false
		shown = Matches(items, *text, limit)
	}
	st.hi = min(st.hi, max(len(shown)-1, 0))
	if !open() {
		return res
	}
	w := ui.Size{}
	if r, ok := c.Rect(id); ok {
		w = ui.Px(max(r.Dx(), 200))
	}
	c.Column(struct{ k any }{key}, ui.Style{W: w, Pad: ui.PadXY(0, 4), Fill: col(c, tMenuBg), Stroke: col(c, tMenuBorder), Border: 1, Radius: 6,
		Z: ui.LayerPopup, Float: &ui.Float{To: id, At: render.Point{Y: 1}, Offset: render.Point{Y: 4}, Flip: true}, Enter: dropIn, Exit: fade,
		Role: ui.RoleList, Label: "Suggestions", Help: o.Help}, func(c *ui.Ctx) {
		for i, s := range shown {
			fill := render.Color{}
			if i == st.hi {
				fill = col(c, tMenuHover)
			}
			c.Row(i, ui.Style{W: ui.Flex(1), H: ui.Px(suggestRowH), Pad: ui.PadXY(12, 0), Gap: 8, Cross: ui.Center, Fill: fill, Interactive: true, NoHover: true,
				Cursor: render.CursorPointer, Help: o.Help, Role: ui.RoleListItem, Label: s.label(), Selected: i == st.hi}, func(c *ui.Ctx) {
				c.Row("l", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
					c.Text("l", s.label(), uiText(c, 12.5, typeset.Normal, col(c, tMenuFg)))
				})
				if s.Detail != "" {
					c.Text("d", s.Detail, uiText(c, 11, typeset.Normal, col(c, tMenuShortcut)))
				}
			})
		}
	})
	return res
}

// Matches are the most limit of items that q matches, ignoring case: those whose value or label start with it, then
// those with it anywhere in them or their detail, each in the order given. An empty q matches nothing.
func Matches(items []Suggestion, q string, limit int) []Suggestion {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return nil
	}
	var first, rest []Suggestion
	for _, s := range items {
		v, l := strings.ToLower(s.Value), strings.ToLower(s.label())
		switch {
		case strings.HasPrefix(v, q) || strings.HasPrefix(l, q):
			first = append(first, s)
		case strings.Contains(v, q) || strings.Contains(l, q) || strings.Contains(strings.ToLower(s.Detail), q):
			rest = append(rest, s)
		}
	}
	out := append(first, rest...)
	return slices.Clip(out[:min(len(out), limit)])
}
