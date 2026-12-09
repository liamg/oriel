package navigator

import (
	"cmp"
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

const (
	navW      = 300  // wide: the Explorer's width as a panel
	navMinW   = 200  // the narrowest it's dragged to
	navStripW = 44   // folded to its icons: the old rail's size
	navWideAt = 1400 // below, auto folds it
)

var (
	tNavBg      = theme.Declare("navigator.bg", "bg.surface")
	tNavHead    = theme.Declare("navigator.heading", "fg.faint")
	tNavIcon    = theme.Declare("navigator.icon", "fg.faint")
	tNavIconOn  = theme.Declare("navigator.icon.active", "accent")
	tNavIconBg  = theme.DeclareOn("navigator.icon.active.bg", "alpha(accent, 8%)", "bg.surface")
	tNavCount   = theme.Declare("navigator.count", "amber")
	tNavDivider = theme.Declare("navigator.divider", "line")
)

func (x *Navigator) build(c *ui.Ctx, vc uireg.ViewCtx) {
	x.width, x.drawn, x.resizing = vc.Width, x.drawn[:0], false
	defer x.keep()
	se := x.front()
	if x.tool == adhoc && x.isSection(se, x.adhoc.id) {
		x.tool, x.adhoc = "", adhocView{}
	}
	if !x.wide() {
		x.strip(c, vc, se)
		return
	}
	x.column(c, vc, se, x.split.Width(x.splitOpts()))
}

// splitOpts are the limits of the navigator's width: at most half the window, so the content keeps room.
func (x *Navigator) splitOpts() widget.SplitterOpts {
	o := widget.SplitterOpts{Default: navW, Min: navMinW, Label: "Resize the navigator", Help: navHelp}
	if x.width > 0 {
		o.Max = x.width / 2
	}
	return o
}

// column is the navigator wide: its head of tools, then the tool taking it, or its outline of sections.
func (x *Navigator) column(c *ui.Ctx, vc uireg.ViewCtx, se core.SessionState, w float32) {
	th := c.Theme()
	c.Row("navigator", ui.Style{W: ui.Px(w), H: ui.Flex(1), Fill: th.C(tNavBg), Role: ui.RoleRegion, Label: "Navigator", Help: navHelp}, func(c *ui.Ctx) {
		c.Column("in", ui.Style{W: ui.Flex(1), H: ui.Flex(1)}, func(c *ui.Ctx) {
			x.head(c, se, true)
			widget.RuleTone(c, "rule", tNavDivider)
			if x.tool != "" {
				x.toolBody(c, vc)
				return
			}
			x.outline(c, vc, se)
		})
		widget.Splitter(c, "edge", &x.split, x.splitOpts())
	})
}

// head is the navigator's tools as icons, the outline's first, and « or » to fold or widen it.
func (x *Navigator) head(c *ui.Ctx, se core.SessionState, wide bool) {
	dir := ui.Row
	if !wide {
		dir = ui.Column
	}
	c.Box("head", ui.Style{Dir: dir, W: ui.Flex(1), Pad: ui.PadXY(6, 6), Gap: 2, Cross: ui.Center, Role: ui.RoleToolbar, Label: "Tools"}, func(c *ui.Ctx) {
		if !wide {
			if widget.IconButton(c, "form", "»", widget.IconButtonOpts{Label: "Widen the navigator", Help: navHelp, Size: 26}) {
				kit.RunOrNotify(x.h, "navigator", "navigator.form.set", registry.Args{"form": "wide"})
			}
		}
		if x.toolIcon(c, "outline", "Outline", "files", x.tool == "", 0, "") {
			x.tool, x.adhoc = "", adhocView{}
		}
		for _, t := range uireg.NavTools(x.h, se) {
			if t.Hidden {
				continue
			}
			n, tone := 0, ""
			if t.Count != nil {
				registry.IgnorePanic(func() { n, tone = t.Count(se.ID) })
			}
			if x.toolIcon(c, t.Name, t.Title, t.Icon, x.tool == t.Name, n, tone) {
				x.toggleTool(t)
			}
		}
		if wide {
			c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
			if widget.IconButton(c, "form", "«", widget.IconButtonOpts{Label: "Fold the navigator to its icons", Help: navHelp, Size: 22}) {
				kit.RunOrNotify(x.h, "navigator", "navigator.form.set", registry.Args{"form": "narrow"})
			}
		}
	})
}

// toggleTool shows a tool in the column, or puts it away when it's showing; a tool with a command runs it.
func (x *Navigator) toggleTool(t uireg.NavTool) {
	if t.Command != "" {
		kit.RunOrNotify(x.h, "navigator", t.Command, t.Args)
		return
	}
	if x.tool == t.Name {
		x.tool = ""
		return
	}
	kit.RunOrNotify(x.h, "navigator", "navigator.tool.open", registry.Args{"name": t.Name, "project": kit.ProjectsHere(x.h).Scope()})
}

// toolIcon is one of the head's icons, lit while on, with its count; it says whether it was clicked.
func (x *Navigator) toolIcon(c *ui.Ctx, key, title, icon string, on bool, n int, tone string) bool {
	th := c.Theme()
	col, fill := th.C(tNavIcon), render.Color{}
	if on {
		col, fill = th.C(tNavIconOn), th.C(tNavIconBg)
	}
	tip := title
	if k := x.toolKey(key); k != "" {
		tip += "  " + k
	}
	return widget.Clickable(c, key, ui.Style{W: ui.Px(30), H: ui.Px(28), Radius: 6, Fill: fill, Main: ui.Center, Cross: ui.Center, Label: title,
		Tooltip: tip, Selected: on, Help: navHelp}, func(c *ui.Ctx) {
		icons.Icon(c, x.h, "i", cmp.Or(icon, "doc"), 15, col)
		if n > 0 {
			c.Box("n", ui.Style{Float: &ui.Float{At: render.Point{X: 1}, Self: render.Point{X: 1}, Offset: render.Point{X: 1, Y: -1}}}, func(c *ui.Ctx) {
				draw.CountPill(c, "pill", n, kit.TokenColour(th, tone, th.C(tNavCount)))
			})
		}
	}).Clicked
}

// toolKey is the key bound to the tool called name: its command's, for a tool with one.
func (x *Navigator) toolKey(name string) string {
	if t, ok := uireg.NavToolNamed(x.h, name); ok && t.Command != "" {
		return kit.BoundKey(x.h, t.Command, t.Args)
	}
	return kit.BoundKey(x.h, "navigator.tool.open", registry.Args{"name": name})
}

// toolBody is the tool taking the column: a heading with ‹ back to the outline, then its view. A Headed view puts its
// controls on the heading, and is drawn bare.
func (x *Navigator) toolBody(c *ui.Ctx, vc uireg.ViewCtx) {
	th := c.Theme()
	id, title, project := "", "", x.project
	if x.tool == adhoc {
		id, title, project = x.adhoc.id, cmp.Or(x.adhoc.title, x.adhoc.id), x.adhoc.project
	} else if t, ok := uireg.NavToolNamed(x.h, x.tool); ok {
		id, title = t.View, t.Title
	}
	v, ok := x.h.ViewByID(id)
	vc.Project, vc.Instance, vc.Focused = cmp.Or(project, kit.ProjectsHere(x.h).Scope()), "", true
	if x.tool == adhoc {
		vc.Instance = x.adhoc.instance
	}
	hd, headed := uireg.As[uireg.Headed](v)
	vc.Bare = ok && headed
	c.Row("tool", ui.Style{W: ui.Flex(1), H: ui.Px(30), Pad: ui.PadXY(6, 0), Gap: 6, Cross: ui.Center}, func(c *ui.Ctx) {
		if widget.IconButton(c, "back", "‹", widget.IconButtonOpts{Label: "Back to the outline", Help: navHelp, Size: 22}) {
			x.tool, x.adhoc = "", adhocView{}
		}
		c.Text("t", strings.ToUpper(title), widget.KickerFont(th.C(tNavHead)))
		if vc.Bare {
			c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
			if err := registry.RecoverAsError(func() error { hd.Heading(c, vc); return nil }); err != nil {
				x.h.Log().Warn("a navigator tool's heading", "view", id, "err", err)
			}
		}
	})
	if !ok {
		c.Text("none", "Loading "+title+"…", widget.UIFont(12, th.C(theme.FgFaint)))
		return
	}
	x.drawView(c, "view", id, v, vc, x.asked[toolAsk])
}

// drawView draws a view the navigator shows, filling the room it's given, and notes where for a right-click; each
// time asked rises, it takes focus.
func (x *Navigator) drawView(c *ui.Ctx, key, id string, v uireg.View, vc uireg.ViewCtx, asked int) {
	n := c.Next(key)
	c.Column(key, ui.Style{W: ui.Flex(1), H: ui.Flex(1), FocusOnOpen: asked > 0, Reopened: asked}, func(c *ui.Ctx) { c.Node(v.Build(vc)) })
	if r, ok := c.Rect(n); ok {
		x.drawn = append(x.drawn, drawnView{rect: r, id: id, instance: vc.Instance, project: vc.Project})
	}
}

// outline is the session's sections, folded or open, each with its count: a widget.Outline.
func (x *Navigator) outline(c *ui.Ctx, vc uireg.ViewCtx, se core.SessionState) {
	th := c.Theme()
	navs := uireg.NavSections(x.h, se)
	sections := make([]widget.OutlineSection, 0, len(navs))
	for _, s := range navs {
		n, tone := 0, ""
		if s.Count != nil {
			registry.IgnorePanic(func() { n, tone = s.Count(se.ID) })
		}
		sections = append(sections, widget.OutlineSection{Key: s.Name, Title: s.Title, Count: n, Tone: kit.TokenColour(th, tone, render.Color{}),
			Open: !x.isFolded(s), Grow: s.Grow, Control: x.heading(s, vc), Body: func(c *ui.Ctx) { x.sectionBody(c, vc, s) }, Opened: x.asked[s.Name]})
	}
	r := widget.Outline(c, "outline", sections, widget.OutlineOpts{Label: "Sections", Help: navHelp, KeyMode: KeyMode, Shares: x.shares})
	x.resizing = r.Resizing
	if r.Toggled >= 0 {
		x.folded[navs[r.Toggled].Name] = !x.isFolded(navs[r.Toggled])
	}
}

// heading is a section's controls: its view's, when the view is Headed.
func (x *Navigator) heading(s uireg.NavSection, vc uireg.ViewCtx) func(c *ui.Ctx) {
	v, ok := x.h.ViewByID(s.View)
	if !ok {
		return nil
	}
	hd, ok := uireg.As[uireg.Headed](v)
	if !ok {
		return nil
	}
	vc.Project, vc.Bare = kit.ProjectsHere(x.h).Scope(), true
	return func(c *ui.Ctx) {
		if err := registry.RecoverAsError(func() error { hd.Heading(c, vc); return nil }); err != nil {
			x.h.Log().Warn("a navigator heading", "section", s.Name, "err", err)
		}
	}
}

// sectionBody draws a section: its Build, else its view.
func (x *Navigator) sectionBody(c *ui.Ctx, vc uireg.ViewCtx, s uireg.NavSection) {
	if s.Build != nil {
		if err := registry.RecoverAsError(func() error { s.Build(c, vc); return nil }); err != nil {
			c.Text("err", s.Title+": "+err.Error(), widget.MonoFont(11, c.Theme().C(theme.Error)))
		}
		return
	}
	if v, ok := x.h.ViewByID(s.View); ok {
		vc.Project, vc.Bare = kit.ProjectsHere(x.h).Scope(), true
		x.drawView(c, "view", s.View, v, vc, 0)
	}
}

// strip is the navigator folded: » to widen it, then its tools and sections as icons with their counts. While the
// pointer rests on it, the navigator shows over the content beside it, without moving anything.
func (x *Navigator) strip(c *ui.Ctx, vc uireg.ViewCtx, se core.SessionState) {
	th := c.Theme()
	id := c.Next("strip")
	c.Row("strip", ui.Style{W: ui.Px(navStripW), H: ui.Flex(1), Fill: th.C(tNavBg), Role: ui.RoleRegion, Label: "Navigator", Help: navHelp}, func(c *ui.Ctx) {
		c.Column("in", ui.Style{W: ui.Flex(1), H: ui.Flex(1), Cross: ui.Center}, func(c *ui.Ctx) {
			x.head(c, se, false)
			widget.RuleTone(c, "rule", tNavDivider)
			c.Column("sections", ui.Style{W: ui.Flex(1), Pad: ui.PadXY(6, 6), Gap: 2, Cross: ui.Center}, func(c *ui.Ctx) {
				for _, s := range uireg.NavSections(x.h, se) {
					n, tone := 0, ""
					if s.Count != nil {
						registry.IgnorePanic(func() { n, tone = s.Count(se.ID) })
					}
					if x.toolIcon(c, "s."+s.Name, s.Title, s.Icon, false, n, tone) {
						x.tool, x.folded[s.Name] = "", false
						x.reveal(s.Name)
					}
				}
			})
		})
		widget.VRule(c, "edge")
	})
	over := c.PointerOver(id)
	peekID := c.Next("peek")
	// A drag of its edge runs past it before it has grown: it stays shown until the drag is let go.
	if x.peek && !over && !c.PointerOver(peekID) && !x.split.Dragging() {
		x.peek = false
	}
	if over {
		x.peek = true
	}
	if !x.peek {
		return
	}
	r, ok := c.Rect(id)
	if !ok {
		return
	}
	at, w := render.Point{X: r.Max.X, Y: r.Min.Y}, x.split.Width(x.splitOpts())
	c.Box("peek", ui.Style{W: ui.Px(w), H: ui.Px(r.Dy()), Z: ui.LayerPane, Float: &ui.Float{Point: &at}, Interactive: true}, func(c *ui.Ctx) {
		x.column(c, vc, se, w)
	})
	_ = th
}
