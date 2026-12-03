package shell

import (
	"context"
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/services"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// The built-in frames: Home while no session is running, a workspace while one is.
const (
	HomeFrame      = "home"
	WorkspaceFrame = "workspace"
	// HomeView is Home's main area: its sections' column and the section chosen.
	HomeView = "app.home"
)

// frames contributes Home and Workspace, and Home's place: a tab of its own, its sections, home.open.
type frames struct {
	kit.Disposer
	sh      *shell
	h       plugin.Host
	section string // Home's section chosen; "" for Now
	win     widget.WindowState
}

func (x *frames) Manifest() plugin.Manifest { return plugin.Manifest{ID: "frames"} }

func (x *frames) Activate(_ context.Context, h plugin.Host) error {
	x.h = h
	for _, c := range x.homeCommands() {
		x.Add(h.Command(c))
	}
	x.homePins()
	x.Add(h.Keymap(registry.Keymap{Mode: "global", Keys: "<D-0>", Command: "home.open", Desc: "Home"}))
	x.Add(h.Contribute(uireg.StartEntry{Name: "home.open", Command: "home.open", Unlisted: true}))
	x.Add(h.Contribute(x.homePlace()))
	x.Add(h.Contribute(registry.Service{Name: services.HomeService, Impl: homeService{x}}))
	x.Add(h.Picker(x.homeSource()))
	x.Add(h.Contribute(uireg.Frame{ID: WorkspaceFrame, Order: 50, When: sessionRunning, Regions: []uireg.Region{
		{View: kit.TitleBarView, Area: uireg.AreaTop},
		{View: kit.StripView, Area: uireg.AreaTop},
		{View: kit.WaitingView, Area: uireg.AreaTop},
		{View: kit.NavigatorView, Area: uireg.AreaLeft},
		{View: kit.RootView, Area: uireg.AreaMain},
		{View: kit.StatusLineView, Area: uireg.AreaBottom},
		{View: NotificationsView, Area: uireg.AreaOver},
		{View: ModalView, Area: uireg.AreaOver},
	}}))
	x.Add(h.Contribute(uireg.Frame{ID: HomeFrame, Order: 100, Global: true, Regions: []uireg.Region{
		{View: kit.TitleBarView, Area: uireg.AreaTop},
		{View: HomeView, Area: uireg.AreaMain},
		{View: kit.StatusLineView, Area: uireg.AreaBottom},
		{View: NotificationsView, Area: uireg.AreaOver},
		{View: ModalView, Area: uireg.AreaOver},
	}}))
	x.Add(h.View(HomeView, uireg.ViewFunc(func(vc uireg.ViewCtx) ui.Node {
		return &ui.Func{Key: "home", Fn: func(c *ui.Ctx) { x.homeView(c, vc) }}
	})))
	return nil
}

// sessionRunning says a session is running in the window: one is in front, or the window is on a directory (its direct
// session, with a session host).
func sessionRunning(w uireg.Window) bool { return w.Session != nil || w.Dir != "" }

// frameWindow is what the window's frame is chosen by, with st the state and dir the directory the window is on: no
// session and no directory while Home is in front.
func frameWindow(st core.State, dir string) uireg.Window {
	if st.Home {
		return uireg.Window{}
	}
	w := uireg.Window{Dir: dir}
	if se, ok := st.Session(st.Focus); ok {
		if s := se.Snapshot(); !s.Archived {
			w.Session = &s
		}
	}
	return w
}

// buildWindow is the window: win's frame, its top regions over its left ones beside the main area, its bottom ones
// under them, each a widget.Area, and its over regions and every app.overlay.* view floating over it all. The reads
// that landed since the last frame are taken in first, whether or not this one asks for them.
func buildWindow(c *ui.Ctx, reg uireg.Registry, size render.Point, win uireg.Window) {
	if rd, ok := kit.ReadsOf(reg); ok {
		rd.Drain()
	}
	f, _ := uireg.FrameFor(reg, win)
	vc := uireg.ViewCtx{Width: size.X, Height: size.Y, Session: win.Session}
	if f.Global {
		vc.Session, vc.Global = nil, true
	}
	region := func(c *ui.Ctx, a uireg.Area, st ui.Style) {
		for _, r := range f.Regions {
			if v, ok := reg.ViewByID(r.View); ok && r.Area == a {
				c.Box(r.View, st, func(c *ui.Ctx) { c.Node(v.Build(vc)) })
			}
		}
	}
	c.Column("shell", ui.Style{W: ui.Flex(1), H: ui.Flex(1)}, func(c *ui.Ctx) {
		c.Column("paged", ui.Style{W: ui.Flex(1), H: ui.Flex(1)}, func(c *ui.Ctx) {
			widget.Area(c, widget.AreaTop, "top", ui.Style{Dir: ui.Column, W: ui.Flex(1)}, func(c *ui.Ctx) {
				region(c, uireg.AreaTop, ui.Style{W: ui.Flex(1)})
			})
			c.Row("main", ui.Style{W: ui.Flex(1), H: ui.Flex(1)}, func(c *ui.Ctx) {
				widget.Area(c, widget.AreaSide, "side", ui.Style{H: ui.Flex(1)}, func(c *ui.Ctx) {
					region(c, uireg.AreaLeft, ui.Style{H: ui.Flex(1)})
				})
				widget.Area(c, widget.AreaMain, "area", ui.Style{W: ui.Flex(1), H: ui.Flex(1)}, func(c *ui.Ctx) {
					region(c, uireg.AreaMain, ui.Style{W: ui.Flex(1), H: ui.Flex(1)})
				})
			})
		})
		widget.Area(c, widget.AreaBottom, "bottom", ui.Style{Dir: ui.Column, W: ui.Flex(1)}, func(c *ui.Ctx) {
			region(c, uireg.AreaBottom, ui.Style{W: ui.Flex(1)})
		})
	})
	over := ui.Style{W: ui.Px(0), H: ui.Px(0)} // its content floats
	region(c, uireg.AreaOver, over)
	for _, id := range reg.Views() {
		if v, ok := reg.ViewByID(id); ok && strings.HasPrefix(id, kit.OverlayPrefix) {
			c.Box(id, over, func(c *ui.Ctx) { c.Node(v.Build(vc)) })
		}
	}
}
