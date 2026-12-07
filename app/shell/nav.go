package shell

import (
	"context"
	"slices"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/ui/layout"
)

// navStop is somewhere the window's been: the session in front ("" for none), the place showing ("" for none), the
// view in front of the main area and the spot in it (uireg.Located).
type navStop struct {
	session core.SessionID
	place   string
	view    layout.ViewRef
	mark    string
	at      string // where in the view it was last, kept up to date while the rest stays
}

// same says s and o are one stop, wherever in it each was.
func (s navStop) same(o navStop) bool {
	return s.arrived(o) && s.mark == o.mark
}

// arrived says s is where a move to o lands: the same session, place and view, its spot put back.
func (s navStop) arrived(o navStop) bool {
	return s.session == o.session && s.place == o.place && s.view.String() == o.view.String()
}

// navHistory is the window's stops, back and forward, like a browser's. It's the shell's, so it outlives the plugins
// starting again on another session's directory.
type navHistory struct {
	stops []navStop
	at    int
	// going is the stop a move is putting up, until the window gets there or settles elsewhere by until.
	going *navStop
	until time.Time
}

const (
	navDepth  = 100
	navSettle = 3 * time.Second // a move to a session in another directory starts the plugins again first
)

// see records where the window is now, and says when a move just got to the stop it was going to. While a move
// settles, where it lands takes that stop's place.
func (n *navHistory) see(s navStop, now time.Time) (landed *navStop) {
	if len(n.stops) == 0 {
		n.stops, n.at = []navStop{s}, 0
		return nil
	}
	if n.going != nil {
		if s.arrived(*n.going) {
			landed = n.going
			n.going = nil
		} else if now.After(n.until) {
			n.going = nil
		}
		n.stops[n.at] = s
		return landed
	}
	if cur := &n.stops[n.at]; cur.same(s) {
		cur.at = s.at
		return nil
	}
	n.stops = append(n.stops[:n.at+1], s)
	if len(n.stops) > navDepth {
		n.stops = n.stops[len(n.stops)-navDepth:]
	}
	n.at = len(n.stops) - 1
	return nil
}

// step moves dir stops along, past those ok turns down, and says where to.
func (n *navHistory) step(dir int, ok func(navStop) bool, now time.Time) (navStop, bool) {
	for i := n.at + dir; i >= 0 && i < len(n.stops); i += dir {
		if s := n.stops[i]; ok(s) {
			n.at, n.going, n.until = i, &s, now.Add(navSettle)
			return s, true
		}
	}
	return navStop{}, false
}

// seeNav records where the window is, before each frame, and puts a view's spot back once a move gets to its stop.
func (sh *shell) seeNav(r uireg.Registry, now time.Time) {
	place, ok := uireg.ShownPlace(r)
	if !ok {
		return
	}
	s := navStop{session: sh.store.Focus(), place: place}
	sh.showGoingView(s)
	if v, ok := sh.frontView(); ok {
		s.view = v
		s.mark, s.at = spotOf(r, v)
	}
	landed := sh.nav.see(s, now)
	if landed == nil || landed.at == "" || landed.at == s.at {
		return
	}
	if l, ok := located(r, landed.view); ok {
		registry.IgnorePanic(func() { l.Return(landed.view.Instance, landed.at) })
		cur := &sh.nav.stops[sh.nav.at]
		cur.mark, cur.at = spotOf(r, landed.view)
	}
}

// spotOf is where in v it is, for a uireg.Located view.
func spotOf(r uireg.Registry, v layout.ViewRef) (mark, at string) {
	l, ok := located(r, v)
	if !ok {
		return "", ""
	}
	var spot uireg.Spot
	registry.IgnorePanic(func() { spot = l.Spot(v.Instance) })
	return spot.Mark, spot.At
}

// showGoingView puts the view a move is going to in front, once its session is: a move to another session gets there
// before its layout does. Behind a page, the view waits: showing it would put the page away.
func (sh *shell) showGoingView(s navStop) {
	g := sh.nav.going
	if g == nil || g.view.ID == "" || g.place != "" || g.session != s.session || s.place != "" || sh.layout == nil || sh.layout.root == nil {
		return
	}
	root := sh.layout.root
	if f := root.Focus; f != nil && f.String() == g.view.String() {
		return
	}
	if root.Find(g.view) != nil {
		root.Show(g.view)
	}
}

// frontView is the view in front of the main area: the focused one when it's there, else the one the history last
// saw while it's still shown, else the first shown. Views in docks and floats aren't stops.
func (sh *shell) frontView() (layout.ViewRef, bool) {
	if sh.layout == nil || sh.layout.root == nil {
		return layout.ViewRef{}, false
	}
	root := sh.layout.root
	if f := root.Focus; f != nil {
		if w := root.Find(*f); w != nil && root.InMain(w.Leaf) {
			return *f, true
		}
	}
	shown := root.Shown()
	if len(sh.nav.stops) > 0 {
		last := sh.nav.stops[sh.nav.at].view
		if slices.ContainsFunc(shown, func(v layout.ViewRef) bool { return v.String() == last.String() }) {
			return last, true
		}
	}
	if len(shown) > 0 {
		return shown[0], true
	}
	return layout.ViewRef{}, false
}

func located(r uireg.Registry, v layout.ViewRef) (uireg.Located, bool) {
	if v.ID == "" {
		return nil, false
	}
	view, ok := r.ViewByID(v.ID)
	if !ok {
		return nil, false
	}
	return uireg.As[uireg.Located](view)
}

// navPlugin is back and forward through the window's history: nav.back and nav.forward, on the mouse's side buttons
// wherever the focus has no back of its own. Pages join the history as places (uireg.Place), and views as spots
// within them (uireg.Located).
type navPlugin struct {
	kit.Disposer
	sh *shell
	h  plugin.Host
}

func (x *navPlugin) Manifest() plugin.Manifest { return plugin.Manifest{ID: "nav"} }

func (x *navPlugin) Activate(_ context.Context, h plugin.Host) error {
	x.h = h
	for _, c := range []registry.Command{
		{ID: "nav.back", Grant: registry.Open, Title: "Back to the session, page, view or jump before", Args: registry.NoArgs, Run: func(ctx registry.Ctx, _ registry.Args) error { return x.move(ctx, -1) }},
		{ID: "nav.forward", Grant: registry.Open, Title: "Forward to the session, page, view or jump after", Args: registry.NoArgs, Run: func(ctx registry.Ctx, _ registry.Args) error { return x.move(ctx, 1) }},
	} {
		x.Add(h.Command(c))
	}
	for _, mode := range []string{"global", ViewKeyMode, EmptyKeyMode} {
		x.Add(h.Keymap(registry.Keymap{Mode: mode, Keys: "<X1Mouse>", Command: "nav.back", Desc: "Back"}))
		x.Add(h.Keymap(registry.Keymap{Mode: mode, Keys: "<X2Mouse>", Command: "nav.forward", Desc: "Forward"}))
	}
	return nil
}

func (x *navPlugin) move(ctx context.Context, dir int) error {
	now := x.h.UI().Now()
	x.sh.seeNav(x.sh.cfg.Registry, now)
	if len(x.sh.nav.stops) == 0 {
		return nil
	}
	from := x.sh.nav.stops[x.sh.nav.at]
	to, ok := x.sh.nav.step(dir, x.reachable, now)
	if !ok {
		return nil
	}
	if to.session != from.session {
		return x.toSession(ctx, from, to)
	}
	if to.view.ID != "" && to.view.String() != from.view.String() {
		x.h.Layout().Show(to.view)
	}
	x.toPlace(from, to)
	x.sh.seeNav(x.sh.cfg.Registry, now)
	return nil
}

// toPlace opens to's place, or puts from's away when to has none.
func (x *navPlugin) toPlace(from, to navStop) {
	if to.place != "" && (to.place != from.place || to.view.String() != from.view.String()) {
		if p, args, ok := uireg.PlaceByName(x.h, to.place); ok {
			kit.RunCalls(x.h, []kit.Call{{Command: p.Command, Args: args}})
		}
		return
	}
	x.closePlace(from, to)
}

// closePlace puts from's place away when to has none.
func (x *navPlugin) closePlace(from, to navStop) {
	if to.place == "" && from.place != "" {
		if p, _, ok := uireg.PlaceByName(x.h, from.place); ok && p.Close != nil {
			registry.IgnorePanic(func() { p.Close() })
		}
	}
}

// toSession brings to's session to the front, then its place; its view and spot come back as the window gets there
// (seeNav).
func (x *navPlugin) toSession(ctx context.Context, from, to navStop) error {
	var then []kit.Call
	if to.place != "" && to.place != from.place {
		p, args, _ := uireg.PlaceByName(x.h, to.place)
		then = []kit.Call{{Command: p.Command, Args: args}}
	}
	x.closePlace(from, to)
	if to.session == "" {
		if err := x.h.Apply(core.SessionFocused{}); err != nil {
			return err
		}
		kit.RunCalls(x.h, then)
		return nil
	}
	return x.h.Run(ctx, "session.focus", registry.Args{"id": string(to.session), "then": kit.Then(then...)})
}

// reachable says whether the window can go back to s: its session is still open, and its place and view still there;
// one with no session, while tabs are open, isn't.
func (x *navPlugin) reachable(s navStop) bool {
	if s.session == "" && len(x.h.State().Tabs) > 0 {
		return false // the start view: there's none with tabs open
	}
	if s.session != "" {
		se, ok := x.h.Session(s.session)
		if !ok || se.Snapshot().Archived {
			return false
		}
	}
	if s.place != "" {
		if _, _, ok := uireg.PlaceByName(x.h, s.place); !ok {
			return false
		}
	}
	if s.view.ID != "" && s.session == x.h.State().Focus && x.h.Layout().Find(s.view) == nil {
		return false // closed since
	}
	return true
}
