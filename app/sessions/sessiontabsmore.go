package sessions

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/draw"
	"github.com/liamg/oriel/app/kit/icons"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/services"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

const (
	tabSepW     = 2*tabRadius + 1 // the room between two tabs
	compactMinW = 112             // a tab shrunk to its mark and a short name: at least so wide, and at most compactMaxW
	compactMaxW = 180
	newTabW     = 52 // the + after the tabs
	moreW       = 86 // the overflow's chip
	tabsHelp    = "shell/tabs#many"
)

// overflowMenu is the overflow's menu: open, and what it's filtered by.
type overflowMenu struct {
	open  bool
	query string
	focus bool // its filter takes focus when next drawn: it's just opened
	sel   int  // the session picked, of those it lists
}

// fit is the tabs that show, those folded into the overflow, and how wide each is shrunk to (0 in full): in full while
// every tab fits; else each its mark and a short name, sharing the room, as many as fit, the one in front and those that
// need you first.
func (t *SessionTabs) fit(c *ui.Ctx, h plugin.Host, open []core.Session) (shown, folded []core.Session, compact float32) {
	r, ok := c.Rect(c.Next("tabs"))
	if !ok || len(open) < 2 {
		return open, nil, 0
	}
	room := r.Dx() - tabRadius - 1 - newTabW
	var full float32
	for i, s := range open {
		w, ok := t.fullW[s.ID()]
		if !ok {
			w = natural(c, s, i)
		}
		if full += w; i > 0 {
			full += tabSepW
		}
	}
	if full <= room {
		return open, nil, 0
	}
	share := func(n int, room float32) float32 { return (room - float32(n-1)*tabSepW) / float32(n) }
	if w := share(len(open), room); w >= compactMinW {
		return open, nil, min(w, compactMaxW)
	}
	room -= moreW + tabSepW
	n := max(int((room+tabSepW)/(compactMinW+tabSepW)), 1)
	st := h.State()
	first := slices.Clone(open)
	slices.SortStableFunc(first, func(a, b core.Session) int { return tabRank(h, st, a) - tabRank(h, st, b) })
	keep := first[:n]
	for _, s := range open {
		if slices.ContainsFunc(keep, func(k core.Session) bool { return k.ID() == s.ID() }) {
			shown = append(shown, s)
		} else {
			folded = append(folded, s)
		}
	}
	return shown, folded, min(max(share(n, room), compactMinW), compactMaxW)
}

// natural is about how wide the tab of s, the i-th, is in full, before it's been drawn so: its name's line or its
// state's, whichever is wider, and its padding.
func natural(c *ui.Ctx, s core.Session, i int) float32 {
	sh := c.Shaper()
	name := sh.Shape(s.Name(), typeset.FontSpec{Family: typeset.UI, Size: 12.5, Weight: typeset.SemiBold}).Advance + 16
	state := sh.Shape(statusWord(s), typeset.FontSpec{Family: typeset.Mono, Size: 10, Weight: typeset.Medium}).Advance + 16
	if i < 9 {
		state += sh.Shape(fmt.Sprintf("⌘%d", i+1), typeset.FontSpec{Family: typeset.Mono, Size: 9.5, Weight: typeset.Medium}).Advance + 7
	}
	return max(name, state) + 26
}

// tabRank is where s comes for a place on the strip: the one in front, then those that need you, then the rest.
func tabRank(h plugin.Host, st core.State, s core.Session) int {
	switch {
	case s.ID() == st.Focus:
		return 0
	case needsYou(h, s):
		return 1
	}
	return 2
}

// needsYou says s waits on you: its status, or something in the queue for it.
func needsYou(h plugin.Host, s core.Session) bool {
	if groupOf(s.Status()) == "Needs you" {
		return true
	}
	if needs, ok := services.NeedsOf(h); ok {
		n, _ := needs.Count(string(s.ID()))
		return n > 0
	}
	return false
}

// overflow is the chip of the tabs that didn't fit, +13 ▾, its dot lit while one needs you; its menu lists them by
// status, each with what it's on, filtered as you type.
func (t *SessionTabs) overflow(c *ui.Ctx, h plugin.Host, open, folded []core.Session) {
	th := c.Theme()
	calling := slices.ContainsFunc(folded, func(s core.Session) bool { return needsYou(h, s) })
	chip := c.Next("more")
	c.Row("more.row", ui.Style{H: ui.Px(tabH), Pad: ui.Insets{L: tabRadius + 4}, Cross: ui.Center}, func(c *ui.Ctx) {
		edge := th.C(theme.Line)
		if calling {
			edge = th.C(theme.StatusNeedsYou)
		}
		if widget.Clickable(c, "more", ui.Style{Dir: ui.Row, H: ui.Px(26), Pad: ui.PadXY(10, 0), Gap: 6, Radius: 6, Stroke: edge, Border: 1, Cross: ui.Center,
			Selected: t.more.open, Label: fmt.Sprintf("%d more sessions", len(folded)), Help: tabsHelp}, func(c *ui.Ctx) {
			if calling {
				c.Box("dot", ui.Style{W: ui.Px(6), H: ui.Px(6), Radius: 3, Fill: th.C(theme.StatusNeedsYou)}, nil)
			}
			c.Text("t", fmt.Sprintf("+%d ▾", len(folded)), widget.MonoFont(11, th.C(theme.Fg)))
		}).Clicked {
			t.more.open, t.more.query, t.more.focus, t.more.sel = !t.more.open, "", true, 0
		}
	})
	widget.Popover(c, "more.menu", chip, &t.more.open, widget.PopoverOpts{Label: "The sessions not in a tab", Width: 560, Help: tabsHelp}, func(c *ui.Ctx) {
		t.overflowMenu(c, h, open, folded)
	})
}

// overflowMenu is the folded sessions by status, each with its kind and what it's on; ↑ ↓ in its filter move the pick,
// and ⏎ opens it.
func (t *SessionTabs) overflowMenu(c *ui.Ctx, h plugin.Host, open, folded []core.Session) {
	th := c.Theme()
	now := c.Now()
	q := strings.ToLower(strings.TrimSpace(t.more.query))
	var match []core.Session // in the menu's order: by status group, then as they opened
	for _, g := range statusGroups {
		for _, s := range folded {
			if slices.Contains(g.statuses, s.Status()) &&
				(q == "" || strings.Contains(strings.ToLower(s.Name()+" "+string(s.Kind())+" "+kit.StatusName(s.Status())+" "+groupOf(s.Status())), q)) {
				match = append(match, s)
			}
		}
	}
	waiting := 0
	if needs, ok := services.NeedsOf(h); ok {
		waiting = needs.Waiting()
	}
	c.Column("menu", ui.Style{W: ui.Flex(1), Gap: 6}, func(c *ui.Ctx) {
		c.Row("head", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
			widget.KeyHint(c, "next", kit.BoundKey(h, "needs.next", nil), "next that needs you, here or in a tab")
			c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
			c.Text("n", fmt.Sprintf("%d in the queue", waiting), widget.MonoFont(10, th.C(theme.FgFaint)))
		})
		for _, k := range c.Interaction(c.Next("q")).Keys { // the filter's ↑ and ↓ move the pick
			switch kit.Notation(k) {
			case "<Down>", "<C-n>", "<C-j>":
				t.more.sel++
			case "<Up>", "<C-p>", "<C-k>":
				t.more.sel--
			}
		}
		r := widget.Input(c, "q", &t.more.query, widget.InputOpts{Label: "Filter sessions", Placeholder: "⌕ type to filter", TakeFocus: t.more.focus, Help: tabsHelp})
		t.more.focus = false
		if r.Changed {
			t.more.sel = 0
		}
		t.more.sel = min(max(t.more.sel, 0), max(len(match)-1, 0))
		if r.Submitted && len(match) > 0 {
			t.openFromMenu(h, match[t.more.sel])
		}
		rows := ui.Style{W: ui.Flex(1), Gap: 6}
		if tall := c.Size().Y - 220; float32(len(match)*33+len(statusGroups)*20) > tall { // past the window's height, it scrolls
			rows.H, rows.ScrollY = ui.Px(max(tall, 160)), true
		}
		c.Column("rows", rows, func(c *ui.Ctx) {
			for _, g := range statusGroups {
				var ss []core.Session
				for _, s := range match {
					if slices.Contains(g.statuses, s.Status()) {
						ss = append(ss, s)
					}
				}
				if len(ss) == 0 {
					continue
				}
				c.Text("g."+g.name, fmt.Sprintf("%s · %d", strings.ToUpper(g.name), len(ss)), widget.KickerFont(groupTone(th, g)))
				for _, s := range ss {
					picked := t.more.sel < len(match) && match[t.more.sel].ID() == s.ID()
					t.menuRow(c, h, s, slices.IndexFunc(open, func(o core.Session) bool { return o.ID() == s.ID() }), now, picked)
				}
			}
			if len(match) == 0 {
				c.Text("none", "No session matches.", widget.UIFont(12, th.C(theme.FgFaint)))
			}
		})
		c.Row("foot", ui.Style{W: ui.Flex(1), Gap: 10, Cross: ui.Center}, func(c *ui.Ctx) {
			widget.KeyHint(c, "move", "↑↓", "move")
			widget.KeyHint(c, "open", "⏎", "open as a tab")
			widget.KeyHint(c, "filter", "type", "to filter")
			widget.KeyHint(c, "keys", "⌘1–9", "the tabs")
		})
	})
}

// menuRow is a folded session: its mark, name and kind, what it's on, and its ⌘ key; a click brings it onto the strip.
func (t *SessionTabs) menuRow(c *ui.Ctx, h plugin.Host, s core.Session, i int, now time.Time, picked bool) {
	th := c.Theme()
	snap := s.Snapshot()
	fill := render.Color{}
	if picked {
		fill = th.C(tTabHover)
	}
	if widget.Clickable(c, s.ID(), ui.Style{Dir: ui.Row, W: ui.Flex(1), Pad: ui.PadXY(6, 5), Gap: 10, Radius: 5, Cross: ui.Center, Role: ui.RoleMenuItem,
		Fill: fill, Selected: picked, Label: s.Name(), Help: tabsHelp}, func(c *ui.Ctx) {
		draw.StatusMark(c, "mark", s.Status(), 9)
		c.Row("name", ui.Style{W: ui.Px(180), Clip: true}, func(c *ui.Ctx) { c.Text("t", s.Name(), widget.UIFont(12.5, th.C(theme.Fg))) })
		kind := th.C(theme.Accent)
		if k, ok := registry.KindOf(h, s.Kind()); ok {
			kind = kit.TokenColour(th, k.Spec().Tone, kind)
		}
		widget.Chip(c, "kind", registry.Label(h, snap), kind, tabsHelp)
		c.Row("detail", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
			c.Text("t", kit.StatusDetail(snap, now), widget.MonoFont(10.5, th.C(theme.FgFaint)))
		})
		if i >= 0 && i < 9 {
			c.Text("key", fmt.Sprintf("⌘%d", i+1), widget.MonoFont(9.5, th.C(tTabKey)))
		}
	}).Clicked {
		t.openFromMenu(h, s)
	}
}

// openFromMenu brings s to the front from the overflow's menu, which goes: in front, it takes a place on the strip.
func (t *SessionTabs) openFromMenu(h plugin.Host, s core.Session) {
	t.more.open = false
	kit.RunOrNotify(h, "shell", "session.focus", registry.Args{"id": string(s.ID())})
}

// pinnedTab is a Home section pinned as a tab of its own: its icon, title and count over "pinned from Home", in front
// while Home shows it; its right-click menu puts it back.
func (t *SessionTabs) pinnedTab(c *ui.Ctx, h plugin.Host, s uireg.HomeSection) {
	th := c.Theme()
	on := services.HomeShowing(h) == s.Name
	name := th.C(tTabName)
	if on {
		name = th.C(tTabNameOn)
	}
	n, tone := 0, ""
	if s.Count != nil {
		registry.IgnorePanic(func() { n, tone = s.Count() })
	}
	if widget.Clickable(c, "pin."+s.Name, ui.Style{Dir: ui.Column, H: ui.Px(tabH), Pad: ui.Insets{L: 12, T: 5, R: 14, B: 5}, Gap: 4, Main: ui.Center, NoHover: true,
		Role: ui.RoleTab, Selected: on, Label: s.Title, Subject: kit.HomePinnedSubject + s.Name, Help: "shell/home#pinned", NoFocus: true}, func(c *ui.Ctx) {
		if on {
			widget.Joined(c, "surface", th.C(tTabOn), tabRadius)
		} else if widget.PointerIn(c) {
			widget.Joined(c, "surface", th.C(tTabHover), tabRadius)
		}
		c.Row("top", ui.Style{H: ui.Px(16), Gap: 7, Cross: ui.Center}, func(c *ui.Ctx) {
			icons.Icon(c, h, "i", cmp.Or(s.Icon, "doc"), 12, name)
			c.Text("name", s.Title, ui.TextStyle{Font: typeset.FontSpec{Family: typeset.UI, Size: 12.5, Weight: weight(on)}, Color: name})
			if n > 0 {
				draw.CountPill(c, "n", n, kit.TokenColour(th, tone, th.C(theme.StatusPermission)))
			}
		})
		c.Row("state", ui.Style{H: ui.Px(12), Cross: ui.Center}, func(c *ui.Ctx) {
			c.Text("t", "pinned from Home", ui.TextStyle{Font: typeset.FontSpec{Family: typeset.Mono, Size: 10, Weight: typeset.Medium}, Color: th.C(tTabMini)})
		})
	}).Clicked {
		kit.RunOrNotify(h, "shell", "home.open", registry.Args{"section": s.Name})
	}
}
