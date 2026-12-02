package shell

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/services"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// Now's side column, and the width under which it goes under the main one.
const (
	nowSideW  = 380
	nowNarrow = 820
)

// now is Home › Now: while sessions are open, what needs you and your sessions, with the reviews and tickets waiting
// beside them; with none, the start box over what's waiting and where you left off. Its panels are plugins'
// (uireg.Indicator in the Now slots); its head's actions are the start entries. Without panels it's the head and the
// recents alone: what a session's empty main area shows with no directory to show.
func (s *start) now(c *ui.Ctx, h plugin.Host, panels bool) {
	actions, recent := s.rows(h)
	open := len(h.State().Tabs) > 0
	if open {
		recent = nil
	}
	if s.sel < 0 {
		s.sel = 0
	}
	s.sel = min(s.sel, max(len(actions)+len(recent)-1, 0))
	id := c.Next("now")
	w := c.Size().X
	if r, ok := c.Rect(id); ok {
		w = r.Dx()
	}
	s.hovering = -1
	c.Column("now", ui.Style{W: ui.Flex(1), H: ui.Flex(1), ScrollY: true, Pad: ui.Insets{L: 28, R: 28, T: 22, B: 28}, Gap: 18, Role: ui.RoleRegion,
		Label: "Start", Help: "shell/start"}, func(c *ui.Ctx) {
		s.head(c, h, actions, open, panels)
		if !panels {
			s.recents(c, len(actions), recent)
			return
		}
		if !open {
			s.slot(c, h, uireg.SlotNowStart, ui.Flex(1))
			s.slot(c, h, uireg.SlotNowMain, ui.Flex(1))
			s.waiting(c, h, len(actions), recent, w < nowNarrow)
			return
		}
		dir := ui.Row
		side := ui.Px(nowSideW)
		if w < nowNarrow {
			dir, side = ui.Column, ui.Flex(1)
		}
		c.Box("cols", ui.Style{Dir: dir, W: ui.Flex(1), Gap: 18}, func(c *ui.Ctx) {
			c.Column("main", ui.Style{W: ui.Flex(1), Gap: 18}, func(c *ui.Ctx) { s.slot(c, h, uireg.SlotNowMain, ui.Flex(1)) })
			c.Column("side", ui.Style{W: side, Gap: 14}, func(c *ui.Ctx) { s.slot(c, h, uireg.SlotNowSide, ui.Flex(1)) })
		})
	})
	s.hovered = s.hovering
}

// head is HOME, the day and what's open and waiting, and the start entries as buttons with their keys; out of Home,
// the entries alone.
func (s *start) head(c *ui.Ctx, h plugin.Host, actions []startRow, open, home bool) {
	th := c.Theme()
	c.Row("head", ui.Style{W: ui.Flex(1), Gap: 14, Cross: ui.Center}, func(c *ui.Ctx) {
		if home {
			c.Text("t", "HOME", ui.TextStyle{Font: typeset.FontSpec{Family: typeset.Display, Size: 21, Weight: typeset.SemiBold, Tracking: .04},
				Color: th.C(theme.Fg)})
			c.Row("m", ui.Style{Clip: true}, func(c *ui.Ctx) { c.Text("m", nowMeta(c, h, open), widget.MonoFont(11, th.C(theme.FgFaint))) })
		}
		c.Row("actions", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center, Main: ui.End, Wrap: true}, func(c *ui.Ctx) {
			for i, r := range actions {
				if s.action(c, h, i, r) && r.ok {
					s.sel = i
					r.run()
				}
			}
		})
	})
}

// nowMeta is the head's line: the day, then the sessions open and what needs you, or that none are open.
func nowMeta(c *ui.Ctx, h plugin.Host, open bool) string {
	parts := []string{c.Now().Format("Mon 2 Jan")}
	if n := len(h.State().Tabs); open {
		parts = append(parts, fmt.Sprintf("%d %s", n, plural(n, "session", "sessions")))
	} else {
		parts = append(parts, "no sessions open")
	}
	if needs, ok := services.NeedsOf(h); ok {
		if n := needs.Waiting(); n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s you", n, plural(n, "needs", "need")))
		}
	}
	return strings.Join(parts, " · ")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// waiting is the row of panels under the start box: what's waiting beside, and where you left off.
func (s *start) waiting(c *ui.Ctx, h plugin.Host, from int, recent []startRow, narrow bool) {
	dir := ui.Row
	if narrow {
		dir = ui.Column
	}
	c.Box("waiting", ui.Style{Dir: dir, W: ui.Flex(1), Gap: 14}, func(c *ui.Ctx) {
		s.slot(c, h, uireg.SlotNowSide, ui.Flex(1))
		s.recents(c, from, recent)
	})
}

// slot is the panels of the Now slot named slot, each a card with its title and note.
func (s *start) slot(c *ui.Ctx, h plugin.Host, slot string, w ui.Size) {
	inds, ok := kit.IndicatorsOf(h)
	if !ok {
		return
	}
	for _, ind := range uireg.Indicators(h, slot) {
		n := inds.Node(c, ind)
		if n == nil {
			continue
		}
		note := ""
		if ind.Note != nil {
			registry.IgnorePanic(func() { note = ind.Note() })
		}
		widget.DataCard(c, ind.Name, w, strings.ToUpper(cmp.Or(ind.Title, ind.Name)), note, nil, func(c *ui.Ctx) { c.Node(n) })
	}
}

// recents is Pick up where you left off: the sessions with no tab open and the directories opened lately, rows from...
// of the keys' order.
func (s *start) recents(c *ui.Ctx, from int, recent []startRow) {
	if len(recent) == 0 {
		return
	}
	th := c.Theme()
	widget.DataCard(c, "recent", ui.Flex(1), "PICK UP WHERE YOU LEFT OFF", "", func(c *ui.Ctx) {
		c.Text("keys", "↵ open · ⌫ forget", widget.MonoFont(10, th.C(theme.FgFaint)))
	}, func(c *ui.Ctx) {
		c.Column("rows", ui.Style{W: ui.Flex(1), Gap: 2}, func(c *ui.Ctx) {
			group := ""
			for i, r := range recent {
				n := from + i
				g := "Directories"
				if r.session != nil {
					g = "Sessions"
				}
				if g != group {
					group = g
					c.Box("group"+g, ui.Style{Pad: ui.Insets{L: 12, T: 6, B: 4}}, func(c *ui.Ctx) { widget.Caption(c, "cap", g) })
				}
				clicked := false
				if r.session != nil {
					clicked = s.recentSession(c, n, r)
				} else {
					clicked = s.recent(c, n, r)
				}
				if clicked {
					s.sel = n
					r.run()
				}
			}
		})
	})
}

// action is a start entry in Now's head: its icon, title, figure and key; it says whether it was clicked.
func (s *start) action(c *ui.Ctx, h plugin.Host, n int, r startRow) bool {
	th := c.Theme()
	e := r.entry
	on := n == s.sel
	fill, line := th.C(tStartCard), th.C(tStartCardLine)
	if on && r.ok {
		fill, line = th.C(tStartCardOn), th.C(tStartLineOn)
	}
	fade := float32(0)
	if !r.ok {
		fade = .58
	}
	in := widget.Clickable(c, e.Name, ui.Style{Dir: ui.Row, H: ui.Px(30), Pad: ui.PadXY(11, 0), Gap: 8, Cross: ui.Center, Radius: 7,
		Fill: fill, Stroke: line, Border: 1, NoHover: true, Disabled: !r.ok, Fade: fade, Label: e.Title, Tooltip: e.Desc, Selected: on,
		Help: "shell/start"}, func(c *ui.Ctx) {
		icon(c, "icon", e.Icon, 13, th.C(theme.Accent))
		c.Text("t", e.Title, widget.UIFont(12.5, th.C(theme.Fg)))
		if note := entryNote(e); note != "" {
			c.Text("n", note, widget.MonoFont(10, th.C(theme.FgFaint)))
		}
		if k := kit.BoundKey(h, e.Command, e.Args); k != "" {
			widget.Keycap(c, "key", k)
		}
	})
	s.hover(c, n, in)
	return in.Clicked
}
