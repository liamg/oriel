package shell

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/icons"
	"github.com/liamg/oriel/app/kit/statefile"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry/uireg"

	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/layout"
	"github.com/liamg/oriel/ui/layout/panes"
	"github.com/liamg/oriel/ui/widget"
)

// layoutPlugin is the layout every view lives in, and the commands and ⌃W keys that move views
// around it. view.open is how anything, built-in or plugin, puts a view on screen.
type layoutPlugin struct {
	kit.Disposer
	sh    *shell
	h     plugin.Host
	root  *layout.Root
	panes panes.Panes
	rects map[*layout.Node]render.Rect
	snaps map[string]layout.Snapshot
	menu  bool
	asked bool // the menu asked for focus

	restored bool
	kept     []byte                     // the layout as last written
	live     map[string]layout.Snapshot // each directory left, by its state file: its layout, its views still open
	keptAt   map[string][]byte          // and its layout as last written
	saved    []byte                     // the layout kept for the directory the window is on, as its file has it
	state    *statefile.StateFile       // that file
}

func (l *layoutPlugin) Manifest() plugin.Manifest { return plugin.Manifest{ID: "layout"} }

var movePlacements = []struct {
	label, keys string
	args        registry.Args
}{
	{"Dock bottom", "<C-w>J", registry.Args{"place": "dock", "edge": "bottom"}},
	{"Split in main, right", "<C-w>L", registry.Args{"place": "split", "side": "right"}},
	{"Tab in main", "<C-w>T", registry.Args{"place": "tab"}},
	{"Float", "<C-w>F", registry.Args{"place": "float"}},
	{"Zoom (toggle)", "<C-w>Z", nil},
	{"Drop-down (quake)", "<C-`>", registry.Args{"place": "dropdown"}},
}

func (l *layoutPlugin) Activate(_ context.Context, h plugin.Host) error {
	l.h, l.root, l.snaps = h, layout.New(), map[string]layout.Snapshot{}
	l.live, l.keptAt = map[string]layout.Snapshot{}, map[string][]byte{}
	path := func() string { return "" }
	if l.sh != nil {
		path = func() string { return l.sh.dirState("layout") }
	}
	l.state = statefile.NewStateFile(h, statefile.StateFileOpts{Name: "layout", Path: path, Load: func(b []byte) { l.saved = b }})
	l.Add(registry.DisposeFunc(l.state.Close))
	// A view put in front is what the user asked to see: the page over the layout gives way to it.
	l.root.OnShow(func(layout.ViewRef) { uireg.ClosePlaces(h) })
	l.Add(h.DeclareEvent(registry.EventInfo{Name: registry.EventName[kit.DirChanged](), Fired: true, Payload: kit.DirChanged{},
		Doc: "The window moved onto another directory, as a session in another one came to the front; plugins live on across it, and one that keeps something per directory swaps it here. The new directory's layout comes back after its hooks, in place of any view one opens. { dir, was, session }"}))
	h.Do(func() { // once every plugin has registered its views, and what they hold it for is read
		if l.sh != nil {
			l.sh.arriveWhenReady()
		} else {
			l.arrive()
		}
	})
	l.panes = l.newPanes(h)
	l.Add(h.Option(registry.OptionSpec{Name: companionOption, Type: registry.Enum, Values: []string{"auto", "beside", "tabs"}, Default: "auto",
		Scopes: registry.ScopeUser, Help: "Where a view's companion goes (a work session's changes beside its conversation, a plan's code beside its doc): beside it, as a tab in its group, or auto, beside it in a main area " + fmt.Sprint(companionRoom) + "px wide or more. ⌘\\ flips a session's by hand."}))
	for _, c := range append(l.commands(h), l.panelCommands()...) {
		l.Add(h.Command(c))
	}
	for _, k := range layoutKeys() {
		l.Add(h.Keymap(k))
	}
	l.Add(h.View(kit.RootView, l.view(h)))
	return nil
}

// arrive lays out the directory the window is on: the layout saved for it, then, with nothing laid out, the session
// it's on started the way its kind opens if it never has, then what was asked to run once the window got there.
func (l *layoutPlugin) arrive() {
	h := l.h
	if !l.back(h) {
		l.restore(h)
	}
	l.restored = true
	f := h.State().Focus
	if l.sh != nil && l.sh.openedFor != "" {
		f = l.sh.openedFor // the session it moved for, though another may be in front by now
	}
	if f != "" && slices.ContainsFunc(h.Commands(), func(c registry.Command) bool { return c.ID == "session.layout.apply" }) {
		kit.RunCalls(h, []kit.Call{{Command: "session.layout.apply", Args: registry.Args{"id": string(f)}}})
	}
	if l.sh != nil && l.sh.afterOpen != nil && l.sh.afterOpen.session == f {
		calls := l.sh.afterOpen.calls
		l.sh.afterOpen = nil
		kit.RunCalls(h, calls)
	}
}

// leave saves the layout for the directory the window is leaving, keeps it as it is for the window's return, and
// empties it for the next one's; the pages over it close, as the layout under them goes.
func (l *layoutPlugin) leave() {
	uireg.ClosePlaces(l.h)
	l.keep(l.h) // to the directory's file it's leaving: the state file follows the window after
	if p := l.state.Path(); l.restored && p != "" {
		l.live[p], l.keptAt[p] = l.root.Save(), l.kept
	}
	l.restored, l.kept = false, nil
	if err := l.root.Load(layout.New().Save()); err != nil {
		l.h.Log().Warn("emptying the layout", "err", err)
	}
}

// newPanes is how the layout draws: what fills the empty main area, and each tab's title, mark, lead colour and tip.
func (l *layoutPlugin) newPanes(h plugin.Host) panes.Panes {
	var panes panes.Panes
	panes.Empty = func(c *ui.Ctx) {
		id := StartView
		switch {
		case l.sh == nil:
		case l.sh.heading.Load() != nil:
			id = OpeningView
		case l.sh.cfg.WorkDir != "":
			id = kit.OverviewView
		}
		if v, ok := h.ViewByID(id); ok {
			c.Column(id, ui.Style{W: ui.Flex(1), H: ui.Flex(1)}, func(c *ui.Ctx) { c.Node(v.Build(uireg.ViewCtx{})) })
		}
	}
	panes.Title = func(v layout.ViewRef) string {
		if view, ok := h.ViewByID(v.ID); ok {
			if t, ok := view.(uireg.Titled); ok {
				return t.Title(v.Instance)
			}
		}
		return ""
	}
	panes.Mark = func(v layout.ViewRef) (string, render.Color) {
		view, ok := h.ViewByID(v.ID)
		if !ok {
			return "", render.Color{}
		}
		m, ok := uireg.As[uireg.Marked](view)
		if !ok {
			return "", render.Color{}
		}
		text, style := m.Mark(v.Instance)
		if text == "" {
			return "", render.Color{}
		}
		return text, kit.TokenColour(h.CurrentTheme(), style, h.CurrentTheme().C(theme.FgFaint))
	}
	panes.Lead = func(v layout.ViewRef) (render.Color, bool) {
		w := kit.ProjectsHere(h)
		p, ok := kit.ViewProject(h, w, v)
		if !ok || !w.Many() || h.CurrentTheme() == nil {
			return render.Color{}, false
		}
		return w.Colour(h.CurrentTheme(), p.Name), true
	}
	panes.Tip = func(v layout.ViewRef) string {
		w := kit.ProjectsHere(h)
		p, ok := kit.ViewProject(h, w, v)
		if !ok || !w.Many() {
			return ""
		}
		if file := kit.ViewFile(h, v); file != "" {
			if rel, err := filepath.Rel(p.Dir, file); err == nil {
				return p.Name + " · " + filepath.ToSlash(rel)
			}
		}
		return p.Name
	}
	panes.Strip = func(c *ui.Ctx, e layout.Edge, views []layout.ViewRef) bool { return l.strip(c, h, e, views) }
	panes.Keep = func(v layout.ViewRef) bool { return kept(h, v) }
	return panes
}

// kept says view v is put away rather than closed: one with a shrunk form of its own (uireg.Shrinkable, the agent
// console's ticker) shrinks its dock, or as the main view's companion shrinks to its side.
func kept(h plugin.Host, v layout.ViewRef) bool {
	view, ok := h.ViewByID(v.ID)
	if !ok {
		return false
	}
	_, ok = uireg.As[uireg.Shrinkable](view)
	return ok
}

// closeFocused closes focused view v (with docked, only one outside the main area, or a page on Home); one kept in its
// dock shrinks the dock instead, and one kept as the main view's companion shrinks to its side.
func (l *layoutPlugin) closeFocused(h plugin.Host, v layout.ViewRef, docked bool) {
	w := l.root.Find(v)
	switch {
	case docked && (w == nil || w.Placement == layout.Tab) && !l.onHome(h):
	case w != nil && w.Placement == layout.Docked && kept(h, v):
		l.root.ShrinkDock(w.Edge, true)
	case kept(h, v) && l.root.InPair(v):
		l.root.ShrinkPair()
	default:
		l.root.Close(v)
	}
}

// strip is a shrunk dock's strip: along the bottom, the line of the first of its views to have one (the agent
// console's ticker), else their titles; down a side, each view's icon over its title turned to read down the strip,
// and its count. It answers a click, which opens the dock.
func (l *layoutPlugin) strip(c *ui.Ctx, h plugin.Host, e layout.Edge, views []layout.ViewRef) bool {
	th := c.Theme()
	forms := make([]uireg.Shrunk, len(views))
	titles := make([]string, len(views))
	for i, v := range views {
		titles[i] = cmp.Or(v.Title, v.ID)
		view, ok := h.ViewByID(v.ID)
		if !ok {
			continue
		}
		if t, ok := view.(uireg.Titled); ok {
			titles[i] = cmp.Or(t.Title(v.Instance), titles[i])
		}
		if s, ok := uireg.As[uireg.Shrinkable](view); ok {
			registry.IgnorePanic(func() { forms[i] = s.Shrunk(v.Instance) })
		}
	}
	if e == layout.Bottom {
		for _, f := range forms {
			if f.Line != nil {
				clicked := false
				registry.IgnorePanic(func() { clicked = f.Line(c) })
				return clicked
			}
		}
	}
	if e != layout.Bottom {
		items := make([]widget.SideStripItem, len(forms))
		for i, f := range forms {
			items[i] = widget.SideStripItem{Title: titles[i], Count: f.Count, Tone: kit.TokenColour(th, f.Tone, render.Color{})}
			if icon := f.Icon; icon != "" {
				items[i].Mark = func(c *ui.Ctx) { icons.Icon(c, h, "i", icon, 14, th.C(theme.FgFaint)) }
			}
		}
		return widget.SideStrip(c, "open", widget.SideStripOpts{Items: items, Right: e == layout.Right, Label: "Open " + strings.Join(titles, ", "),
			Help: panes.HelpPane})
	}
	return widget.Clickable(c, "open", ui.Style{Dir: ui.Row, W: ui.Flex(1), H: ui.Flex(1), Pad: ui.Pad(6), Gap: 8, Cross: ui.Center, Label: "Open " + strings.Join(titles, ", "),
		Help: panes.HelpPane}, func(c *ui.Ctx) {
		for i, f := range forms {
			c.Box(i, ui.Style{Tooltip: titles[i]}, func(c *ui.Ctx) {
				c.Text("t", titles[i], widget.MonoFont(10.5, th.C(theme.FgFaint)))
				if f.Count > 0 {
					widget.Badge(c, "n", f.Count, widget.BadgeOpts{Fill: kit.TokenColour(th, f.Tone, render.Color{}), Size: 8})
				}
			})
		}
	}).Clicked
}

// commands are view.open and the layout's own.
func (l *layoutPlugin) commands(h plugin.Host) []registry.Command {
	focused := func() (layout.ViewRef, error) {
		if l.root.Focus == nil {
			return layout.ViewRef{}, fmt.Errorf("no view has focus")
		}
		return *l.root.Focus, nil
	}
	viewRegistered := func(a registry.Args) bool {
		id := a.String("id")
		if id == "" {
			return true
		}
		_, ok := h.ViewByID(id)
		_, held := h.Holder(registry.KindView, id)
		return ok || held
	}
	return []registry.Command{
		{ID: "view.open", Grant: registry.Open, Title: "Open a view: {id, instance, place, edge, side, size, beside, title, project}; alone, in a dock, closes what was there; fixed, it can't be dragged away; global, floating, it stays over every session", Available: viewRegistered, Args: []registry.Arg{registry.BoolArg("alone"), registry.StringArg("beside"), registry.StringArg("edge"), registry.BoolArg("fixed"), registry.BoolArg("global"), registry.StringArg("id"), registry.StringArg("instance"), registry.StringArg("place"), registry.StringArg("project"), registry.BoolArg("shrunk"), registry.StringArg("side"), registry.FloatArg("size"), registry.StringArg("title")}, Run: func(_ registry.Ctx, a registry.Args) error {
			id := a.String("id")
			if _, ok := viewFor(h, id); !ok {
				return fmt.Errorf("no view %q", id)
			}
			place := layout.Placement(a.String("place"))
			if place == "" {
				place = layout.Tab
			}
			o := layout.Opts{Edge: layout.Edge(a.String("edge")), Side: layout.Side(a.String("side")), Size: float32(a.Float("size")), Alone: a.Bool("alone"),
				Fixed: a.Bool("fixed"), Shrunk: a.Bool("shrunk"), Global: a.Bool("global")}
			if b := a.String("beside"); b != "" {
				id, inst, _ := strings.Cut(b, "#")
				o.Beside = &layout.ViewRef{ID: id, Instance: inst}
			}
			l.leaveHome(h)
			if place == layout.Docked && edgeOpen(h, string(o.Edge), a) {
				return nil // its edge's host shows it: the navigator, on the left
			}
			return l.root.Open(layout.ViewRef{ID: id, Instance: a.String("instance"), Title: a.String("title"), Project: a.String("project")}, place, o)
		}},
		{ID: "view.toggle", Grant: registry.Open, Title: "Show a view {id} (for a {project}), or close it if it's showing", Available: viewRegistered,
			Args: []registry.Arg{registry.BoolArg("alone"), registry.StringArg("beside"), registry.StringArg("edge"), registry.BoolArg("fixed"), registry.BoolArg("global"), registry.StringArg("id"), registry.StringArg("instance"), registry.StringArg("place"), registry.StringArg("project"), registry.BoolArg("shrunk"), registry.StringArg("side"), registry.FloatArg("size"), registry.StringArg("title")}, Run: func(ctx registry.Ctx, a registry.Args) error {
				if a.String("place") == string(layout.Docked) && !h.State().Home && edgeClose(h, a.String("edge"), a) {
					return nil
				}
				if s, ok := l.matching(a, l.root.Visible()); ok {
					if uireg.PlaceShown(h) {
						// Open under a page or Home: asked for, it's revealed, not put away.
						l.leaveHome(h)
						l.root.Show(s)
						return nil
					}
					l.root.Close(s)
					return nil
				}
				return h.Run(ctx, "view.open", a)
			}},
		{ID: "view.close", Grant: registry.Open, Title: "Close a view: the focused one, or {id, instance, project}; with {docked}, only one outside the main area or a page on Home", Args: []registry.Arg{registry.BoolArg("docked"), registry.StringArg("id"), registry.StringArg("instance"), registry.StringArg("project")}, Run: func(_ registry.Ctx, a registry.Args) error {
			if id := a.String("id"); id != "" {
				if v, ok := l.matching(a, l.root.All()); ok {
					l.root.Close(v)
				}
				for _, e := range []string{string(layout.Left), string(layout.Right), string(layout.Bottom)} {
					edgeClose(h, e, a)
				}
				return nil
			}
			v, err := focused()
			if err != nil {
				return err
			}
			l.closeFocused(h, v, a.Bool("docked"))
			return nil
		}},
		{ID: "layout.move", Grant: registry.Open, Title: "Move the focused view", Args: []registry.Arg{registry.StringArg("edge"), registry.StringArg("place"), registry.StringArg("side")}, Run: func(_ registry.Ctx, a registry.Args) error {
			v, err := focused()
			if err != nil {
				return err
			}
			return l.root.Move(v, layout.Placement(a.String("place")), layout.Opts{Edge: layout.Edge(a.String("edge")), Side: layout.Side(a.String("side"))})
		}},
		{ID: "layout.zoom", Grant: registry.Open, Title: "Zoom the focused view (toggle)", Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error {
			v, err := focused()
			if err == nil {
				l.root.ToggleZoom(v)
			}
			return err
		}},
		{ID: "layout.focus", Grant: registry.Open, Title: "Focus the view in a direction", Args: []registry.Arg{registry.StringArg("dir")}, Run: func(_ registry.Ctx, a registry.Args) error {
			l.root.FocusDir(layout.Dir(a.String("dir")), l.rects)
			return nil
		}},
		{ID: "layout.dock.toggle", Grant: registry.Open, Title: "Toggle a dock", Args: []registry.Arg{registry.StringArg("edge")}, Run: func(_ registry.Ctx, a registry.Args) error {
			l.root.ToggleDock(layout.Edge(a.String("edge")))
			return nil
		}},
		{ID: "layout.equalize", Grant: registry.Open, Title: "Even out the splits", Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error {
			l.root.Equalize()
			return nil
		}},
		{ID: "layout.save", Grant: registry.Open, Title: "Save the layout by name", Args: []registry.Arg{registry.StringArg("name")}, Run: func(_ registry.Ctx, a registry.Args) error {
			l.snaps[a.String("name")] = l.root.Save()
			return nil
		}},
		{ID: "layout.load", Grant: registry.Open, Title: "Restore a saved layout", Args: []registry.Arg{registry.StringArg("name")}, Run: func(_ registry.Ctx, a registry.Args) error {
			s, ok := l.snaps[a.String("name")]
			if !ok {
				return fmt.Errorf("no layout %q", a.String("name"))
			}
			return l.root.Load(s)
		}},
		{ID: "layout.menu.open", Grant: registry.Open, Title: "Move the focused view…", Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error {
			l.menu, l.asked = !l.menu, false
			return nil
		}},
	}
}

// panelCommands shrink a dock to its strip and open it again, and flip the main view's companion.
func (l *layoutPlugin) panelCommands() []registry.Command {
	return []registry.Command{
		{ID: "layout.companion.toggle", Grant: registry.Open, Title: "Put the main view's companion beside it, or fold it into its group as a tab (toggle); kept so for the session",
			Available: func(registry.Args) bool { return l.root.Pair != nil }, Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error {
				l.root.TogglePair()
				return nil
			}},
		{ID: "layout.dock.fold", Grant: registry.Open, Title: "Shrink a dock to its strip along its edge, or open it whole again: the {edge} one, or the focused view's; {folded}, or switch",
			Args: []registry.Arg{registry.StringArg("edge"), registry.AnyArg("folded")}, Run: func(_ registry.Ctx, a registry.Args) error {
				e := layout.Edge(a.String("edge"))
				if e == "" {
					if l.root.Focus == nil {
						return fmt.Errorf("no view has focus")
					}
					v := *l.root.Focus
					w := l.root.Find(v)
					if w == nil || w.Placement != layout.Docked {
						return fmt.Errorf("%s isn't docked", v)
					}
					e = w.Edge
				}
				d, ok := l.root.Docks[e]
				if !ok || !d.Open {
					return fmt.Errorf("no open dock on edge %q", e)
				}
				folded := !d.Shrunk
				if f, ok := a["folded"].(bool); ok {
					folded = f
				}
				l.root.ShrinkDock(e, folded)
				return nil
			}},
	}
}

// layoutKeys are ⌃W's keys, everywhere, and q and Escape on a view with none of its own.
func layoutKeys() []registry.Keymap {
	var out []registry.Keymap
	for _, k := range []registry.Keymap{
		{Keys: "<C-w>J", Command: "layout.move", Args: registry.Args{"place": "dock", "edge": "bottom"}},
		{Keys: "<C-w>L", Command: "layout.move", Args: registry.Args{"place": "split", "side": "right"}},
		{Keys: "<C-w>T", Command: "layout.move", Args: registry.Args{"place": "tab"}},
		{Keys: "<C-w>F", Command: "layout.move", Args: registry.Args{"place": "float"}},
		{Keys: "<C-w>Z", Command: "layout.zoom"},
		{Keys: "<C-w>S", Command: "layout.dock.fold"},
		{Keys: "<D-Bslash>", Command: "layout.companion.toggle", Desc: "The companion beside, or as a tab"},
		{Keys: "<C-w>=", Command: "layout.equalize"},
		{Keys: "<C-w>M", Command: "layout.menu.open"},
		{Keys: "<C-w>h", Command: "layout.focus", Args: registry.Args{"dir": "h"}},
		{Keys: "<C-w>j", Command: "layout.focus", Args: registry.Args{"dir": "j"}},
		{Keys: "<C-w>k", Command: "layout.focus", Args: registry.Args{"dir": "k"}},
		{Keys: "<C-w>l", Command: "layout.focus", Args: registry.Args{"dir": "l"}},
		{Keys: "<C-j>", Command: "layout.dock.toggle", Args: registry.Args{"edge": "bottom"}},
		{Keys: "<C-`>", Command: "layout.move", Args: registry.Args{"place": "dropdown"}},
		{Keys: "<D-w>", Command: "view.close", Desc: "Close the tab in front"},
	} {
		k.Mode = "global"
		out = append(out, k)
	}
	for _, k := range []registry.Keymap{
		{Keys: "q", Command: "view.close", Desc: "Close"},
		{Keys: "<C-w>c", Command: "view.close", Desc: "Close"},
		{Keys: "<C-w>q", Command: "view.close", Desc: "Close"},
		{Keys: "<Esc>", Command: "view.close", Args: registry.Args{"docked": true}, Desc: "Close a docked view"},
	} {
		k.Mode = ViewKeyMode
		out = append(out, k)
	}
	return out
}

// view is the layout's root view: the panes, and ⌃W M's menu over them.
func (l *layoutPlugin) view(h plugin.Host) uireg.View {
	return uireg.ViewFunc(func(vc uireg.ViewCtx) ui.Node {
		return &ui.Func{Key: "layout", Fn: func(c *ui.Ctx) {
			l.fitPair(h, vc.Width)
			l.rects = l.panes.RectsIn(c)
			panes.View(c, "panes", l.root, &l.panes, func(c *ui.Ctx, v layout.ViewRef, focused bool) {
				view, ok := h.ViewByID(v.ID)
				if !ok {
					c.Text("missing", "no view "+v.ID, ui.TextStyle{})
					return
				}
				pad := ui.Pad(10)
				if _, edge := uireg.As[uireg.EdgeToEdge](view); edge {
					pad = ui.Insets{}
				}
				vc := vc
				vc.Instance, vc.Focused, vc.Project = v.Instance, focused, v.Project
				c.Column("view", ui.Style{W: ui.Flex(1), H: ui.Flex(1), Pad: pad}, func(c *ui.Ctx) {
					c.Node(view.Build(vc))
				})
			})
			if l.menu {
				l.moveMenu(c, h)
			}
			l.keep(h) // after the views, which take their keys as they're built
		}}
	})
}

// companionOption pins where a companion goes; companionRoom is the main area's width a companion sits beside the main
// view in, by itself.
const (
	companionOption = "layout.companion"
	companionRoom   = 1100
)

// fitPair lays the main view's companion out for the room there is, or where layout.companion pins it, unless it was
// flipped by hand.
func (l *layoutPlugin) fitPair(h plugin.Host, width float32) {
	p := l.root.Pair
	if p == nil {
		return
	}
	front, ok := l.root.PairFront()
	if ok && wideView(h, front.ID) {
		l.root.FoldPairBehind() // a page that wants the width: the companion waits behind it
		return
	}
	if p.Behind {
		if ok && slices.Contains(p.Views, front) {
			return // a companion's view picked from the folded group: it stays folded
		}
		p.Behind = false
		if !p.Pinned || !p.Tabs {
			l.root.UnfoldPair()
		}
	}
	if p.Pinned {
		return
	}
	switch m, _ := registry.Option[string](h.Options(), companionOption, registry.At{}); m {
	case "beside":
		l.root.UnfoldPair()
	case "tabs":
		l.root.FoldPair()
	default:
		l.root.FitPair(width >= companionRoom)
	}
}

// wideView says view id is a page that takes the main area's whole width (uireg.Wide).
func wideView(h plugin.Host, id string) bool {
	v, ok := h.ViewByID(id)
	if !ok {
		return false
	}
	_, wide := uireg.As[uireg.Wide](v)
	return wide
}

// matching is the first of vs that's view {id}, of {instance} and {project} when they're given.
func (l *layoutPlugin) matching(a registry.Args, vs []layout.ViewRef) (layout.ViewRef, bool) {
	for _, v := range vs {
		if v.ID == a.String("id") && (a.String("instance") == "" || v.Instance == a.String("instance")) && v.Project == a.String("project") {
			return v, true
		}
	}
	return layout.ViewRef{}, false
}

// moveMenu is ⌃W M: the placements, with their keys (24-layout).
func (l *layoutPlugin) moveMenu(c *ui.Ctx, h plugin.Host) {
	items := make([]widget.MenuItem, len(movePlacements))
	for i, p := range movePlacements {
		items[i] = widget.MenuItem{Label: p.label, Shortcut: kit.KeyLabel(p.keys), Help: panes.HelpPane}
	}
	at := widget.AreaFloat(c, widget.AreaMain, render.Point{X: 1}, render.Point{}, render.Point{X: -340, Y: 2})
	menu := ui.Child(c.Next("move"), "menu")
	if !l.asked {
		l.asked = true
		c.RequestFocus(menu)
	}
	c.Box("move", ui.Style{Z: ui.LayerPopup, Float: at}, func(c *ui.Ctx) {
		chosen, closed := widget.Menu(c, "menu", items, widget.MenuOpts{Width: 320, Help: panes.HelpPane})
		switch {
		case closed:
			l.menu = false
		case chosen >= 0:
			l.menu = false
			p := movePlacements[chosen]
			if p.args == nil {
				kit.RunOrNotify(h, "shell", "layout.zoom", nil)
			} else {
				kit.RunOrNotify(h, "shell", "layout.move", p.args)
			}
		}
	})
}

// viewFor is the view registered as id, provided first by the placeholder that stands for it, if one does.
func viewFor(h plugin.Host, id string) (uireg.View, bool) {
	if v, ok := h.ViewByID(id); ok {
		return v, true
	}
	if provide, ok := h.Holder(registry.KindView, id); ok {
		if err := provide(); err != nil {
			h.Log().Warn("loading a view", "view", id, "err", err)
			return nil, false
		}
	}
	return h.ViewByID(id)
}

// leaveHome puts Home away when a view opens in the session's layout behind it: what's opened is to be seen. With no
// directory there's no layout behind Home, and the view floats over it.
func (l *layoutPlugin) leaveHome(h plugin.Host) {
	if l.sh != nil && l.sh.cfg.WorkDir != "" && h.State().Home {
		_ = h.Apply(core.HomeFocused{Home: false})
	}
}

// onHome says the window shows Home, where a view opens in a window over it.
func (l *layoutPlugin) onHome(h plugin.Host) bool {
	return l.sh != nil && !sessionRunning(frameWindow(h.State(), l.sh.cfg.WorkDir))
}

// edgeOpen hands a view opened docked on edge to the edge's host, if one takes it.
func edgeOpen(h plugin.Host, edge string, a registry.Args) bool {
	host, ok := uireg.EdgeHostOf(h, edge)
	if !ok || host.Open == nil {
		return false
	}
	shown := false
	registry.IgnorePanic(func() {
		shown = host.Open(a.String("id"), a.String("instance"), a.String("project"), a.String("title"))
	})
	return shown
}

// edgeClose puts a view an edge's host shows away, saying it was showing.
func edgeClose(h plugin.Host, edge string, a registry.Args) bool {
	host, ok := uireg.EdgeHostOf(h, edge)
	if !ok || host.Close == nil {
		return false
	}
	closed := false
	registry.IgnorePanic(func() { closed = host.Close(a.String("id"), a.String("instance"), a.String("project")) })
	return closed
}
