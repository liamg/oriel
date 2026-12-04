package shell

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/draw"
	"github.com/liamg/oriel/app/kit/icons"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// HomeKeyMode is Home's keys, after its section's own.
const HomeKeyMode = "home"

const (
	homeHelp = "shell/home"
	// homeNow is Home's first section, and the one it opens on.
	homeNow  = "now"
	homeColW = 232
	// Narrower than homeNarrow, Home's column folds to its icons, so the section keeps the width.
	homeNarrow = 1100
	homeIconsW = 52
)

var (
	tHomeCol     = theme.Declare("home.column.bg", "bg.surface")
	tHomeRowOn   = theme.DeclareOn("home.section.selected", "alpha(accent, 8%)", "bg.surface")
	tHomeEdgeOn  = theme.Declare("home.section.selected.edge", "accent")
	tHomeLabel   = theme.Declare("home.section.fg", "fg.muted")
	tHomeLabelOn = theme.Declare("home.section.selected.fg", "fg")
	tHomeCount   = theme.Declare("home.section.count", "amber")
)

// homeCommands open Home, on a section, and put it away again behind the session in front.
func (x *frames) homeCommands() []registry.Command {
	return []registry.Command{
		{ID: "home.open", Grant: registry.Open, Title: "Bring Home to the front: what no session owns; {section} opens it on that section (now, reviews, tickets…)",
			Args: []registry.Arg{registry.StringArg("section")}, Run: func(_ registry.Ctx, a registry.Args) error {
				return x.openHome(a.String("section"))
			}},
		{ID: "home.close", Grant: registry.Open, Title: "Put Home away, back to the session in front", Available: func(registry.Args) bool { return x.h.State().Home },
			Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error { return x.h.Apply(core.HomeFocused{Home: false}) }},
	}
}

// homePins are how a Home section is pinned as a tab of its own and put back: home.pinned, home.section.pin, and the
// right-click menus of its row in Home's column and of its tab.
func (x *frames) homePins() {
	h := x.h
	x.Add(h.Option(registry.OptionSpec{Name: kit.HomePinnedOption, Type: registry.List, Default: []string{}, Scopes: registry.ScopeUser,
		Help: "Home's sections pinned as tabs of their own, after Home and before the sessions, by name (reviews, tickets…): each shows the whole window, " +
			"without Home's column, and has left Home's."}))
	x.Add(h.Command(registry.Command{ID: "home.section.pin", Grant: registry.Open,
		Title: "Pin Home's section {name} as a tab of its own, after Home; {pinned} false puts it back in Home", Args: []registry.Arg{registry.StringArg("name"),
			registry.AnyArg("pinned")}, Run: func(_ registry.Ctx, a registry.Args) error {
			name := a.String("name")
			if _, ok := uireg.HomeSectionNamed(h, name); !ok {
				return fmt.Errorf("Home has no section %q", name)
			}
			pins := slices.DeleteFunc(slices.Clone(kit.HomePinned(h)), func(p string) bool { return p == name })
			if on, ok := a["pinned"].(bool); !ok || on {
				pins = append(pins, name)
			} else if x.section == name {
				x.section = homeNow
			}
			return h.Options().Set(kit.HomePinnedOption, registry.LayerUser, registry.At{}, pins)
		}}))
	for _, m := range []registry.MenuItem{
		{Name: "home.section.pin", Label: "Pin as tab", Group: "home", When: registry.MenuWhen{Subject: kit.HomeSectionSubject, Help: homeHelp},
			Run: func(ctx registry.Ctx, at registry.MenuCtx) error {
				return h.Run(ctx, "home.section.pin", registry.Args{"name": strings.TrimPrefix(at.Subject, kit.HomeSectionSubject)})
			}},
		{Name: "home.pin.remove", Label: "Unpin, back into Home", Group: "home", When: registry.MenuWhen{Subject: kit.HomePinnedSubject},
			Run: func(ctx registry.Ctx, at registry.MenuCtx) error {
				return h.Run(ctx, "home.section.pin", registry.Args{"name": strings.TrimPrefix(at.Subject, kit.HomePinnedSubject), "pinned": false})
			}},
	} {
		x.Add(h.Contribute(m))
	}
}

// openHome brings Home to the front, on section if it names one.
func (x *frames) openHome(section string) error {
	if section != "" {
		if _, ok := uireg.HomeSectionNamed(x.h, section); !ok {
			return fmt.Errorf("Home has no section %q", section)
		}
		x.section = section
	}
	if x.h.State().Home || x.h.State().Focus == "" && !x.workspace() {
		return nil
	}
	return x.h.Apply(core.HomeFocused{Home: true})
}

// workspace says the window is on a directory: Home is a place in front of it, not all there is.
func (x *frames) workspace() bool { return x.sh != nil && x.sh.cfg.WorkDir != "" }

// homeShown says Home is what the window shows: in front, or all there is.
func (x *frames) homeShown() bool {
	st := x.h.State()
	return st.Home || st.Focus == "" && !x.workspace()
}

// current is the section Home shows: the one chosen, else Now, else the first.
func (x *frames) current(sections []uireg.HomeSection) (uireg.HomeSection, bool) {
	if len(sections) == 0 {
		return uireg.HomeSection{}, false
	}
	for _, want := range []string{x.section, homeNow} {
		for _, s := range sections {
			if s.Name == want {
				return s, true
			}
		}
	}
	return sections[0], true
}

// homeView is Home: its column of sections, the one chosen in the main area, and a docked view opened with no
// directory to dock it in, in a window over it.
func (x *frames) homeView(c *ui.Ctx, vc uireg.ViewCtx) {
	th := c.Theme()
	sections := uireg.HomeSections(x.h)
	cur, ok := x.current(sections)
	// Home, column and section, holds the keys as it shows and keeps them: a press anywhere in it that nothing in it
	// takes leaves them here, with the section's own.
	id := c.Next("home")
	c.Row("home", ui.Style{W: ui.Flex(1), H: ui.Flex(1), Focusable: true, DefaultFocus: true, FocusOnOpen: true, KeyMode: cmp.Or(cur.KeyMode, HomeKeyMode),
		Help: homeHelp},
		func(c *ui.Ctx) {
			if !kit.HomeSectionPinned(x.h, cur.Name) { // a pinned section has the whole window
				x.column(c, sections, cur.Name)
				widget.VRule(c, "edge")
			}
			body := ui.Style{W: ui.Flex(1), H: ui.Flex(1), Fill: th.C(theme.BgBase), Selectable: true, Role: ui.RoleRegion, Label: cur.Title + " section",
				Help: homeHelp}
			c.Column("body", body, func(c *ui.Ctx) {
				widget.GridBackdrop(c, "grid")
				if ok && cur.Build != nil {
					build := cur.Build
					if err := registry.RecoverAsError(func() error { build(c, vc); return nil }); err != nil {
						c.Text("err", cur.Title+": "+err.Error(), widget.MonoFont(11, th.C(theme.Error)))
					}
				}
			})
			if widget.Escaped(c, id) { // Escape nothing in the section took: back to the session, else to Now
				switch {
				case x.h.State().Home:
					kit.RunOrNotify(x.h, "home", "home.close", nil)
				case cur.Name != homeNow:
					kit.RunOrNotify(x.h, "home", "home.open", registry.Args{"section": homeNow})
				}
			}
		})
	if !x.workspace() {
		x.floating(c, vc)
	}
}

// column is Home's column: its sections with their counts, Oriel's own below, and Ori and Help at its foot; in a
// narrow window, only their icons, each named in its tooltip.
func (x *frames) column(c *ui.Ctx, sections []uireg.HomeSection, cur string) {
	th := c.Theme()
	icons := c.Size().X < homeNarrow
	w := float32(homeColW)
	if icons {
		w = homeIconsW
	}
	c.Column("sections", ui.Style{W: ui.Px(w), H: ui.Flex(1), Fill: th.C(tHomeCol), Pad: ui.Insets{T: 10, B: 10}, Gap: 2, Role: ui.RoleList,
		Label: "Home sections", Help: homeHelp}, func(c *ui.Ctx) {
		group := ""
		for _, s := range sections {
			if kit.HomeSectionPinned(x.h, s.Name) {
				continue // a tab of its own
			}
			if s.Group != group {
				group = s.Group
				if icons {
					c.Column("g."+group, ui.Style{W: ui.Flex(1), Pad: ui.Insets{L: 12, R: 12, T: 10, B: 10}}, func(c *ui.Ctx) { widget.Rule(c, "rule") })
				} else {
					c.Row("g."+group, ui.Style{W: ui.Flex(1), Pad: ui.Insets{L: 16, T: 18, B: 6}}, func(c *ui.Ctx) {
						c.Text("t", strings.ToUpper(group), widget.KickerFont(th.C(theme.FgFaint)))
					})
				}
			}
			x.sectionRow(c, s, s.Name == cur, icons)
		}
		c.Box("gap", ui.Style{H: ui.Flex(1)}, nil)
		x.foot(c, icons)
	})
}

// foot is Ori and Help, at the column's foot.
func (x *frames) foot(c *ui.Ctx, iconsOnly bool) {
	th := c.Theme()
	for _, f := range []struct{ icon, title, command string }{{"agent", "Ori", "assistant.toggle"}, {"question", "Help", "help.open"}} {
		if !x.h.Available(f.command, nil) {
			continue
		}
		tip := ""
		if iconsOnly {
			tip = f.title
		}
		if widget.Clickable(c, f.title, ui.Style{Dir: ui.Row, W: ui.Flex(1), H: ui.Px(32), Pad: ui.PadXY(16, 0), Gap: 10, Cross: ui.Center, Label: f.title,
			Help: homeHelp, Tooltip: tip}, func(c *ui.Ctx) {
			icons.Icon(c, x.h, "i", f.icon, 14, th.C(tHomeLabel))
			if !iconsOnly {
				c.Text("t", f.title, widget.UIFont(13, th.C(tHomeLabel)))
			}
		}).Clicked {
			kit.RunOrNotify(x.h, "home", f.command, nil)
		}
	}
}

// sectionRow is a section in Home's column: its icon, title and count, or only its icon and a dot for a count; a click
// shows it.
func (x *frames) sectionRow(c *ui.Ctx, s uireg.HomeSection, on, iconOnly bool) {
	th := c.Theme()
	fill, edge, fg := render.Color{}, render.Color{}, th.C(tHomeLabel)
	if on {
		fill, edge, fg = th.C(tHomeRowOn), th.C(tHomeEdgeOn), th.C(tHomeLabelOn)
	}
	n, tone := 0, ""
	if s.Count != nil {
		registry.IgnorePanic(func() { n, tone = s.Count() })
	}
	note := ""
	if s.Note != nil && n == 0 {
		registry.IgnorePanic(func() { note = s.Note() })
	}
	tip := ""
	if k := kit.BoundKey(x.h, s.Command, nil); s.Command != "" && k != "" {
		tip = s.Title + "  " + k
	}
	if iconOnly {
		tip = kit.JoinParts(cmp.Or(tip, s.Title), cmp.Or(note, countWord(n)))
	}
	if widget.Clickable(c, s.Name, ui.Style{Dir: ui.Row, W: ui.Flex(1), H: ui.Px(34), Fill: fill, Cross: ui.Center, Role: ui.RoleListItem, Selected: on,
		Label: s.Title, Subject: kit.HomeSectionSubject + s.Name, Help: homeHelp, Tooltip: tip, NoFocus: true}, func(c *ui.Ctx) {
		c.Box("edge", ui.Style{W: ui.Px(2), H: ui.Flex(1), Fill: edge}, nil)
		c.Row("in", ui.Style{W: ui.Flex(1), Pad: ui.Insets{L: 14, R: 14}, Gap: 10, Cross: ui.Center}, func(c *ui.Ctx) {
			icons.Icon(c, x.h, "i", cmp.Or(s.Icon, "doc"), 14, fg)
			if iconOnly {
				if n > 0 {
					c.Box("dot", ui.Style{W: ui.Px(6), H: ui.Px(6), Radius: 3, Fill: kit.TokenColour(th, tone, th.C(tHomeCount))}, nil)
				}
				return
			}
			c.Row("t", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) { c.Text("t", s.Title, widget.UIFont(13, fg)) })
			switch {
			case n > 0:
				draw.CountPill(c, "n", n, kit.TokenColour(th, tone, th.C(tHomeCount)))
			case note != "":
				c.Text("note", note, widget.MonoFont(10, th.C(theme.FgFaint)))
			}
		})
	}).Clicked {
		if s.Command != "" && x.h.Available(s.Command, nil) {
			kit.RunOrNotify(x.h, "home", s.Command, nil)
			return
		}
		kit.RunOrNotify(x.h, "home", "home.open", registry.Args{"section": s.Name})
	}
}

// floating is the view opened last with no directory to dock it in (the log), in a window over Home; closing the
// window closes the view.
func (x *frames) floating(c *ui.Ctx, vc uireg.ViewCtx) {
	shown := x.h.Layout().Visible()
	if len(shown) == 0 {
		return
	}
	ref := shown[len(shown)-1]
	v, ok := x.h.ViewByID(ref.ID)
	if !ok {
		return
	}
	title := cmp.Or(ref.Title, ref.ID)
	if t, ok := uireg.As[uireg.Titled](v); ok {
		title = cmp.Or(t.Title(ref.Instance), title)
	}
	size := c.Size()
	// A window of the view's own takes the keys as it opens.
	res := widget.Window(c, "view:"+ref.ID+"#"+ref.Instance, &x.win, widget.WindowOpts{Title: title, Close: true, FocusOnOpen: true, Label: title + " window", Help: homeHelp,
		Default: render.Rect{Min: render.Point{X: size.X * .2, Y: size.Y * .12}, Max: render.Point{X: size.X * .8, Y: size.Y * .82}}},
		func(c *ui.Ctx) {
			vc := vc
			vc.Instance, vc.Focused, vc.Project = ref.Instance, true, ref.Project
			c.Column("view", ui.Style{W: ui.Flex(1), H: ui.Flex(1), Pad: ui.Pad(10)}, func(c *ui.Ctx) { c.Node(v.Build(vc)) })
		})
	if res.Closed {
		x.h.Layout().Close(ref)
	}
}

// homePlace is Home in the window's history: back from a session goes to it, and on from it.
func (x *frames) homePlace() uireg.Place {
	return uireg.Place{Name: "home", Title: "Home", Command: "home.open", Shown: func() bool { return x.h.State().Home },
		Close: func() { _ = x.h.Apply(core.HomeFocused{Home: false}) }, WithinArg: "section",
		Within: func() string { cur, _ := x.current(uireg.HomeSections(x.h)); return cur.Name }}
}

// homeService is Home as services.Home.
type homeService struct{ x *frames }

func (s homeService) Showing() string {
	if !s.x.homeShown() {
		return ""
	}
	cur, _ := s.x.current(uireg.HomeSections(s.x.h))
	return cur.Name
}

// homeSource is the omnibox's Home: each of its sections, with its figure and key.
func (x *frames) homeSource() uireg.PickerSource {
	return uireg.PickerSource{ID: "home", Title: "Home", Order: 15,
		Items: func(registry.Ctx, string) []uireg.PickerItem {
			var out []uireg.PickerItem
			for _, s := range uireg.HomeSections(x.h) {
				detail := ""
				if s.Count != nil {
					registry.IgnorePanic(func() {
						if n, _ := s.Count(); n > 0 {
							detail = fmt.Sprint(n)
						}
					})
				}
				if s.Note != nil && detail == "" {
					registry.IgnorePanic(func() { detail = s.Note() })
				}
				out = append(out, uireg.PickerItem{ID: s.Name, Label: s.Title, Detail: detail, Icon: "▸", Key: kit.BoundKey(x.h, s.Command, nil), Data: s})
			}
			return out
		},
		Run: func(ctx registry.Ctx, it uireg.PickerItem) error {
			s, ok := uireg.PickerData[uireg.HomeSection](it)
			if !ok {
				return uireg.ForeignItem(it)
			}
			if s.Command != "" && x.h.Available(s.Command, nil) {
				return x.h.Run(ctx, s.Command, nil)
			}
			return x.openHome(s.Name)
		},
	}
}

// countWord is a count for a tooltip: "3", or "" for none.
func countWord(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprint(n)
}
