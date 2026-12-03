package agentui

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/icons"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/internal/words"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// needsPopover is the queue opened from the pill: its filter, the row selected (its item open under it), and
// whether the snoozed ones are unfolded.
type needsPopover struct {
	open, sleepers bool
	anchor         ui.ID
	filter         int
	sel            string
	list           widget.Scroll
}

// switcher is the ⌘J switcher: open from the first ⌘J until ⌘ is let go, drawn once ⌘ has been held a moment or J
// tapped again.
type switcher struct {
	open, shown bool
	at          time.Time // when ⌘J first went down
	sel         int
	keys        []string // the queue's keys as it opened, so it holds still under the keys walking it
}

// switcherDelay is how long ⌘ is held after ⌘J before the switcher shows, so a quick ⌘J goes without a flash.
const switcherDelay = 250 * time.Millisecond

func (x *Needs) togglePopover() {
	x.mu.Lock()
	x.pop.open = !x.pop.open
	x.mu.Unlock()
	x.h.Redraw()
}

// pill is the title bar's ● 3 need you ⌘J: what waits on you, from every session; a click opens the queue.
func (x *Needs) pill(c *ui.Ctx) {
	th := c.Theme()
	n, asleep := len(x.queue(nil)), len(x.sleeping())
	label, tone := "nothing needs you", th.C(theme.FgFaint)
	switch {
	case n > 0:
		label, tone = fmt.Sprintf("%d %s you", n, words.Plural(n, "needs", "need")), th.C(tNeedsPill)
	case asleep > 0:
		label = fmt.Sprintf("%d snoozed", asleep)
	}
	pid := c.Next("pill")
	id := widget.Clickable(c, "pill", ui.Style{Dir: ui.Row, H: ui.Px(24), Pad: ui.PadXY(9, 0), Gap: 7, Radius: 12, Cross: ui.Center,
		Stroke: theme.WithAlpha(tone, .45), Border: 1, Fill: theme.WithAlpha(tone, .08), Label: label, Help: needsHelp + "#pill",
		Tooltip: "Everything waiting on you, oldest first"}, func(c *ui.Ctx) {
		if n > 0 {
			c.Box("dot", ui.Style{W: ui.Px(7), H: ui.Px(7), Radius: 3.5, Fill: tone}, nil)
		}
		c.Text("t", label, ui.TextStyle{Font: typeset.FontSpec{Family: typeset.UI, Size: 12, Weight: typeset.SemiBold}, Color: tone})
		if k := kit.BoundKey(x.h, "needs.next", nil); k != "" && n > 0 {
			widget.KbdKey(c, k)
		}
	})
	x.mu.Lock()
	x.pop.anchor = pid
	x.mu.Unlock()
	if id.Clicked {
		x.togglePopover()
	}
}

// popover is the queue under the pill: its filters, a row for every item waiting, the selected one open under its row
// to answer there, the snoozed ones folded at the foot, and what plugins put there.
func (x *Needs) popover(c *ui.Ctx) {
	x.mu.Lock()
	open, anchor, filter := x.pop.open, x.pop.anchor, x.pop.filter
	x.mu.Unlock()
	if !open || anchor == 0 {
		return
	}
	th := c.Theme()
	rows := x.queue(needsFilters[filter].keep)
	asleep := x.sleeping()
	widget.Popover(c, "queue", anchor, &open, widget.PopoverOpts{Width: 480, Label: "What needs you", Help: needsHelp + "#queue"}, func(c *ui.Ctx) {
		c.Row("head", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
			c.Text("k", fmt.Sprintf("WAITING ON YOU · %d", len(rows)), widget.KickerFont(th.C(theme.FgFaint)))
			c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
			c.Text("keys", "⏎ go · z snooze", widget.MonoFont(10, th.C(theme.FgGhost)))
		})
		c.Row("filters", ui.Style{W: ui.Flex(1), Gap: 6, ScrollX: true, Clip: true, Role: ui.RoleTabList, Label: "Show"}, func(c *ui.Ctx) {
			for i, f := range needsFilters {
				if widget.ToggleChip(c, i, f.label, filter == i, widget.ToggleChipOpts{Help: needsHelp + "#filters"}) {
					x.mu.Lock()
					x.pop.filter = i
					x.mu.Unlock()
				}
			}
		})
		x.queueList(c, rows)
		if len(asleep) > 0 {
			x.sleepers(c, asleep)
		}
		x.foot(c)
	})
	if !open {
		x.mu.Lock()
		x.pop.open = false
		x.mu.Unlock()
	}
}

// queueList is the popover's rows, the selected one's item open under it.
func (x *Needs) queueList(c *ui.Ctx, rows []*needsRow) {
	th := c.Theme()
	x.mu.Lock()
	sel := x.pop.sel
	x.mu.Unlock()
	now := c.Now()
	widget.Scrolled(c, "list", &x.pop.list, ui.Style{W: ui.Flex(1), H: ui.Size{Max: 520}, Focusable: true, DefaultFocus: true, KeyMode: NeedsKeyMode,
		Role: ui.RoleList, Label: "What needs you", Help: needsHelp + "#queue"}, ui.Style{Gap: 2}, func(c *ui.Ctx, block func(string) ui.ID) {
		if len(rows) == 0 {
			c.Box("empty", ui.Style{W: ui.Flex(1), Pad: ui.PadXY(4, 10)}, func(c *ui.Ctx) {
				widget.Wrap(c, "t", "Nothing needs you. Questions, permissions, replies, review requests and failing checks show here as they come.",
					440, widget.UIFont(12, th.C(theme.FgFaint)))
			})
		}
		for _, r := range rows {
			k := r.item.Key()
			block(k)
			c.Column(k, ui.Style{W: ui.Flex(1)}, func(c *ui.Ctx) {
				if x.row(c, r, k == sel, now) {
					x.choose(r)
				}
				if k == sel {
					c.Box("open", ui.Style{W: ui.Flex(1), Pad: ui.Insets{L: 4, R: 4, B: 8}}, func(c *ui.Ctx) {
						x.draw(c, r, uireg.ItemPlace{Listed: true, UnderRow: true})
					})
				}
			})
		}
	})
}

// row is an item's line in the queue: its icon, title, where it's from and when, and its snooze. It reports a click.
func (x *Needs) row(c *ui.Ctx, r *needsRow, on bool, now time.Time) bool {
	return x.rowWith(c, r, on, now, nil)
}

// rowWith is row with trail drawn at its end, before snooze: an item's actions, where it has nothing more to show.
func (x *Needs) rowWith(c *ui.Ctx, r *needsRow, on bool, now time.Time, trail func(c *ui.Ctx)) bool {
	th := c.Theme()
	tone := toneOf(th, r.item)
	fill := render.Color{}
	if on {
		fill = th.C(tNeedsRowSel)
	}
	clicked := false
	c.Row("line", ui.Style{W: ui.Flex(1), Gap: 6, Cross: ui.Center, Fill: fill, Radius: 6}, func(c *ui.Ctx) {
		clicked = widget.Clickable(c, "row", ui.Style{Dir: ui.Row, W: ui.Flex(1), Pad: ui.PadXY(8, 8), Gap: 10, Selected: on, Label: r.item.Title,
			Help: needsHelp + "#queue"}, func(c *ui.Ctx) {
			c.Row("icon", ui.Style{W: ui.Px(24), H: ui.Px(24), Radius: 5, Stroke: theme.WithAlpha(tone, .5), Border: 1, Main: ui.Center, Cross: ui.Center},
				func(c *ui.Ctx) { icons.Icon(c, x.h, "g", cmp.Or(r.item.Icon, "!"), 13, tone) })
			c.Column("text", ui.Style{W: ui.Flex(1), Gap: 3}, func(c *ui.Ctx) {
				c.Row("t", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) { c.Text("t", r.item.Title, widget.UIFont(12.5, th.C(theme.Fg))) })
				if sub := x.subOf(r.item); sub != "" {
					c.Row("s", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) { c.Text("s", sub, widget.MonoFont(10, th.C(theme.FgFaint))) })
				}
			})
			widget.Ago(c, "when", r.when(), widget.AgoOpts{Now: now, Text: ui.TextStyle{Font: typeset.FontSpec{Family: typeset.Mono, Size: 9.5},
				Color: th.C(theme.FgGhost)}})
		}).Clicked
		if trail != nil {
			trail(c)
		}
		k := r.item.Key()
		if widget.IconButton(c, "snooze", "z", widget.IconButtonOpts{Label: "Snooze " + r.item.Title, Tooltip: "Snooze until it changes (z); for an hour (⇧Z)",
			Help: needsHelp + "#snooze", Size: 20}) {
			kit.RunOrNotify(x.h, "needs", "needs.snooze.set", registry.Args{"id": k})
		}
	})
	return clicked
}

// subOf is an item's second line: its own, with its session's name when it doesn't say.
func (x *Needs) subOf(it uireg.NeedsItem) string {
	if it.Sub != "" || it.Session == "" {
		return it.Sub
	}
	if s, ok := x.h.State().Session(core.SessionID(it.Session)); ok {
		return s.Name()
	}
	return ""
}

// choose is a row picked: an item answered somewhere of its own takes you there; another opens under its row, or
// closes again.
func (x *Needs) choose(r *needsRow) {
	k := r.item.Key()
	if r.item.Go != nil {
		kit.RunOrNotify(x.h, "needs", "needs.go.run", registry.Args{"id": k})
		return
	}
	x.mu.Lock()
	if x.pop.sel == k {
		x.pop.sel = ""
	} else {
		x.pop.sel = k
	}
	x.mu.Unlock()
}

// move selects the popover's next or previous row.
func (x *Needs) move(d int) {
	x.mu.Lock()
	keep := needsFilters[x.pop.filter].keep
	x.mu.Unlock()
	rows := x.queue(keep)
	if len(rows) == 0 {
		return
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	i := slices.IndexFunc(rows, func(r *needsRow) bool { return r.item.Key() == x.pop.sel })
	switch {
	case i < 0 && d < 0:
		i = len(rows) - 1
	case i < 0:
		i = 0
	default:
		i = min(max(i+d, 0), len(rows)-1)
	}
	x.pop.sel = rows[i].item.Key()
	x.pop.list.Reveal = x.pop.sel
}

// sleepers is the foot's snoozed items: folded to a count, unfolded each with Wake.
func (x *Needs) sleepers(c *ui.Ctx, rows []*needsRow) {
	th := c.Theme()
	x.mu.Lock()
	unfolded := x.pop.sleepers
	x.mu.Unlock()
	widget.Rule(c, "zrule")
	glyph := "▸"
	if unfolded {
		glyph = "▾"
	}
	if widget.Clickable(c, "snoozed", ui.Style{Dir: ui.Row, W: ui.Flex(1), Gap: 6, Cross: ui.Center, Label: fmt.Sprintf("%d snoozed", len(rows)),
		Help: needsHelp + "#snooze"}, func(c *ui.Ctx) {
		c.Text("g", glyph, widget.MonoFont(10, th.C(theme.FgFaint)))
		c.Text("t", fmt.Sprintf("%d snoozed", len(rows)), widget.MonoFont(10.5, th.C(theme.FgMuted)))
	}).Clicked {
		x.mu.Lock()
		x.pop.sleepers = !x.pop.sleepers
		x.mu.Unlock()
	}
	if !unfolded {
		return
	}
	for _, r := range rows {
		k := r.item.Key()
		c.Row(k, ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center, Pad: ui.Insets{L: 14}}, func(c *ui.Ctx) {
			c.Row("t", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) { c.Text("t", r.item.Title, widget.UIFont(12, th.C(theme.FgMuted))) })
			if widget.Button(c, "wake", "Wake", widget.ButtonOpts{Ghost: true, Help: needsHelp + "#snooze"}) {
				x.wake(k)
			}
		})
	}
}

// foot is what plugins put at the queue's foot: agentbus's presence.
func (x *Needs) foot(c *ui.Ctx) {
	inds := uireg.Indicators(x.h, uireg.SlotNeedsFoot)
	is, ok := kit.IndicatorsOf(x.h)
	if !ok || len(inds) == 0 {
		return
	}
	widget.Rule(c, "frule")
	c.Row("foot", ui.Style{W: ui.Flex(1), H: ui.Px(36), Gap: 10, Cross: ui.Center, Clip: true, Help: needsHelp + "#foot"}, func(c *ui.Ctx) {
		for _, ind := range inds {
			if n := is.Node(c, ind); n != nil {
				c.Row(ind.Name, ui.Style{W: ui.Flex(1), H: ui.Flex(1), Cross: ui.Center}, func(c *ui.Ctx) { c.Node(n) })
			}
		}
	})
}

// peek is a session's first item waiting on you, under its tab while the pointer rests on it: answerable there, and
// Open goes to it.
func (x *Needs) peek(c *ui.Ctx, session core.SessionID) bool {
	var first *needsRow
	for _, r := range x.queue(nil) {
		if r.item.Session == string(session) {
			first = r
			break
		}
	}
	if first == nil {
		return false
	}
	th := c.Theme()
	k := first.item.Key()
	c.Column("needs", ui.Style{W: ui.Flex(1), Gap: 8}, func(c *ui.Ctx) {
		c.Box(k, ui.Style{W: ui.Flex(1)}, func(c *ui.Ctx) { x.draw(c, first, uireg.ItemPlace{Listed: true}) })
		c.Row("go", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
			if n, _ := x.Count(string(session)); n > 1 {
				c.Text("more", fmt.Sprintf("%d more here", n-1), widget.MonoFont(10, th.C(theme.FgFaint)))
			}
			c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
			if widget.Button(c, "open", "Open", widget.ButtonOpts{Ghost: true, Key: "⏎", Help: needsHelp + "#peek"}) {
				kit.RunOrNotify(x.h, "needs", "needs.go.run", registry.Args{"id": k})
			}
		})
	})
	return true
}

// switching says the switcher is up: shown, its keys walking it.
func (x *Needs) switching() bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.sw.open && x.sw.shown
}

// next is ⌘J: the switcher opens on the first thing waiting (outside except), and each ⌘J or ↓ while it's open moves
// on (d -1, ↑, back). Let go of ⌘, and it goes there.
func (x *Needs) next(except string, d int) error {
	rows := x.queue(nil)
	if except != "" {
		rows = slices.DeleteFunc(rows, func(r *needsRow) bool { return r.item.Session == except })
	}
	if len(rows) == 0 { // the queue says so
		x.mu.Lock()
		x.pop.open = except == "" && d > 0
		x.mu.Unlock()
		return nil
	}
	now := kit.WindowNow(x.h)
	x.mu.Lock()
	defer x.mu.Unlock()
	if !x.sw.open {
		x.sw = switcher{open: true, at: now}
		for _, r := range rows {
			x.sw.keys = append(x.sw.keys, r.item.Key())
		}
		return nil
	}
	x.sw.shown = true
	x.sw.sel = (x.sw.sel + d + len(x.sw.keys)) % len(x.sw.keys)
	return nil
}

// switchGo goes to the switcher's selected item, and closes it.
func (x *Needs) switchGo() {
	x.mu.Lock()
	sw := x.sw
	x.sw = switcher{}
	x.mu.Unlock()
	if !sw.open || sw.sel >= len(sw.keys) {
		return
	}
	if err := x.goTo(x.target(sw.keys[sw.sel])); err != nil {
		kit.NotifyError(x.h, "needs", err, true)
	}
}

func (x *Needs) switchCancel() {
	x.mu.Lock()
	x.sw = switcher{}
	x.mu.Unlock()
}

// switcherView is the ⌘J switcher in the middle of the window, while ⌘ is held: the queue down the left, the selected
// item answerable at the right. Letting go of ⌘ goes; a quick ⌘J goes without it showing.
func (x *Needs) switcherView(c *ui.Ctx) {
	x.mu.Lock()
	sw := x.sw
	x.mu.Unlock()
	if !sw.open {
		return
	}
	if c.Held()&render.ModSuper == 0 {
		x.switchGo()
		return
	}
	if !sw.shown {
		if due := sw.at.Add(switcherDelay); c.Now().Before(due) {
			c.WakeAt(due)
			return
		}
		x.mu.Lock()
		x.sw.shown = true
		x.mu.Unlock()
	}
	var rows []*needsRow
	for _, k := range sw.keys {
		if r := x.target(k); r != nil {
			rows = append(rows, r)
		}
	}
	if len(rows) == 0 {
		x.switchCancel()
		return
	}
	sel := min(sw.sel, len(rows)-1)
	th := c.Theme()
	mid := widget.AreaFloat(c, widget.AreaMain, render.Point{X: .5, Y: .4}, render.Point{X: .5, Y: .5}, render.Point{})
	c.Column("switcher", ui.Style{W: ui.Px(760), Pad: ui.Pad(14), Gap: 10, Z: ui.LayerDialog, Float: mid, Fill: th.C(theme.BgRaised),
		Stroke: th.C(theme.LineStrong), Border: 1, Radius: 10, Role: ui.RoleDialog, Label: "What needs you", Help: needsHelp + "#switcher"}, func(c *ui.Ctx) {
		c.Row("head", ui.Style{W: ui.Flex(1), Gap: 10, Cross: ui.Center}, func(c *ui.Ctx) {
			c.Text("k", fmt.Sprintf("NEEDS YOU · %d", len(rows)), widget.KickerFont(th.C(tNeedsPill)))
			c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
			c.Text("keys", "J or ↓ next · ↑ before · let go of ⌘ to go · esc stays", widget.MonoFont(10, th.C(theme.FgGhost)))
		})
		c.Row("body", ui.Style{W: ui.Flex(1), Gap: 12}, func(c *ui.Ctx) {
			c.Column("list", ui.Style{W: ui.Px(300), Gap: 2}, func(c *ui.Ctx) {
				for i, r := range rows {
					x.switcherRow(c, r, i == sel)
				}
			})
			c.Column("preview", ui.Style{W: ui.Flex(1)}, func(c *ui.Ctx) {
				c.Box(rows[sel].item.Key(), ui.Style{W: ui.Flex(1)}, func(c *ui.Ctx) { x.draw(c, rows[sel], uireg.ItemPlace{Listed: true}) })
			})
		})
	})
}

// switcherRow is an item in the switcher's list: its session and title.
func (x *Needs) switcherRow(c *ui.Ctx, r *needsRow, on bool) {
	th := c.Theme()
	fill, title := render.Color{}, th.C(theme.FgMuted)
	if on {
		fill, title = th.C(tNeedsRowSel), th.C(theme.Fg)
	}
	c.Row(r.item.Key(), ui.Style{W: ui.Flex(1), Pad: ui.PadXY(8, 6), Gap: 8, Cross: ui.Center, Fill: fill, Radius: 6, Role: ui.RoleListItem, Selected: on,
		Label: r.item.Title}, func(c *ui.Ctx) {
		c.Box("dot", ui.Style{W: ui.Px(7), H: ui.Px(7), Radius: 3.5, Fill: toneOf(th, r.item)}, nil)
		c.Column("t", ui.Style{W: ui.Flex(1), Gap: 2, Clip: true}, func(c *ui.Ctx) {
			c.Text("t", r.item.Title, widget.UIFont(12.5, title))
			if sub := x.subOf(r.item); sub != "" {
				c.Text("s", sub, widget.MonoFont(10, th.C(theme.FgFaint)))
			}
		})
	})
}
