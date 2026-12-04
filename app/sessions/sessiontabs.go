package sessions

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/draw"
	"github.com/liamg/oriel/app/kit/icons"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/internal/words"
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

var (
	// The band the tabs sit on is a step deeper than the surface under it, so the tab in front, filled with that
	// surface, reads as the top of the window below it.
	// A step from the window toward the text: lighter than a dark window, darker than a light one, so the band always
	// stands apart and the tab in front reads as cut from the window under it.
	tTitleBg   = theme.Declare("titlebar.bg", "mix(bg.surface, fg, 8%)")
	tTitleLine = theme.Declare("titlebar.line", "line.strong")
	tTabOn     = theme.Declare("session.tab.active.bg", "bg.surface")
	tTabHover  = theme.Declare("session.tab.hover.bg", "alpha(bg.surface, 55%)")
	tTabName   = theme.Declare("session.tab.fg", "fg.muted")
	tTabNameOn = theme.Declare("session.tab.active.fg", "fg")
	tTabMini   = theme.Declare("session.tab.mini", "fg.faint")
	tTabKey    = theme.Declare("session.tab.key", "fg.ghost")
	// tTabCalling is how strong a tab behind calling for you is washed at its pulses' peak; its colour is the prompt's.
	tTabCalling = theme.Declare("session.tab.calling.bg", "alpha(status.permission, 34%)")
)

// statusWord is what a tab says beside its name: the status, unless it's working (then its kind) or quiet.
func statusWord(s core.Session) string {
	switch s.Status() {
	case core.StatusNeedsYou:
		return "needs you"
	case core.StatusPermission:
		return "permission"
	case core.StatusCI:
		return "ci"
	case core.StatusReviewer:
		return "in review"
	case core.StatusOff:
		return "off"
	case core.StatusWorking:
		return string(s.Kind())
	}
	return ""
}

// SessionTabs is the titlebar with a tab per session open in the window, in the order they opened; ⌘1–9 focus them.
type SessionTabs struct {
	kit.Disposer
	renaming core.SessionID // the session whose tab is being renamed
	rename   widget.Rename
	// The tab behind the pointer rests on, since when, and the one peeked at.
	hoverTab   core.SessionID
	hoverSince time.Time
	peekTab    core.SessionID
	fullW      map[core.SessionID]float32 // each tab's width in full, as last drawn so
	more       overflowMenu
}

// peekDelay is how long the pointer rests on a tab behind before its peek opens, as a hold brings the HUD.
const peekDelay = 400 * time.Millisecond

func (t *SessionTabs) Manifest() plugin.Manifest { return plugin.Manifest{ID: "session-tabs"} }

func (t *SessionTabs) Activate(_ context.Context, h plugin.Host) error {
	t.fullW = map[core.SessionID]float32{}
	focus := func(id core.SessionID, then ...kit.Call) error { return kit.FrontSession(h, id, then) }
	t.Add(h.Contribute(nowSessions(h)))
	t.Add(h.Command(registry.Command{ID: "session.focus", Grant: registry.Open, Title: "Focus a session: {n} counting from 1, or {id}; {then} is a list of {command, args} run once the window is on it", Args: []registry.Arg{registry.AnyArg("id"), registry.IntArg("n"), registry.AnyArg("then")}, Run: func(_ registry.Ctx, a registry.Args) error {
		if id, _ := a["id"].(string); id != "" {
			then, err := kit.CallsOf(a["then"])
			if err != nil {
				return err
			}
			return focus(core.SessionID(id), then...)
		}
		n := a.Int("n")
		ss := openTabs(h.State())
		if n < 1 || n > len(ss) {
			return fmt.Errorf("no session %d", n)
		}
		return focus(ss[n-1].ID())
	}}))
	t.Add(h.Command(registry.Command{ID: "session.tab.close", Grant: registry.Open, Title: "Close the tab of {id}, or of the session in front; the session stays",
		Available: func(a registry.Args) bool { return len(h.State().Tabs) > 0 },
		Args:      []registry.Arg{registry.StringArg("id")},
		Run:       func(_ registry.Ctx, a registry.Args) error { return t.close(h, core.SessionID(a.String("id"))) }}))
	t.Add(h.Command(registry.Command{ID: "session.tab.move", Grant: registry.Open, Title: "Move the tab of {id}, or of the session in front, to the {index}th place",
		Available: func(a registry.Args) bool { return len(h.State().Tabs) > 1 },
		Args:      []registry.Arg{registry.StringArg("id"), registry.IntArg("index")},
		Run: func(_ registry.Ctx, a registry.Args) error {
			st := h.State()
			if i := a.Int("index"); i < 1 || i > len(st.Tabs) {
				return fmt.Errorf("no place %d among %d tabs", i, len(st.Tabs))
			}
			return h.Apply(core.TabMoved{ID: core.SessionID(cmp.Or(a.String("id"), string(st.Focus))), Index: a.Int("index") - 1})
		}}))
	for n := 1; n <= 9; n++ {
		t.Add(h.Keymap(registry.Keymap{Mode: "global", Keys: fmt.Sprintf("<D-%d>", n), Command: "session.focus", Args: registry.Args{"n": n},
			Desc: fmt.Sprintf("Session %d", n)}))
	}
	t.Add(h.Command(registry.Command{ID: "session.tab.rename", Grant: string(plugin.CapSessionControl), Title: "Rename session {id}, or the one in front, in its tab",
		Available: func(a registry.Args) bool { return len(h.State().Tabs) > 0 },
		Args:      []registry.Arg{registry.StringArg("id")},
		Run: func(_ registry.Ctx, a registry.Args) error {
			id := core.SessionID(cmp.Or(a.String("id"), string(h.State().Focus)))
			s, ok := h.Session(id)
			if !ok {
				return core.NoSession(id)
			}
			t.renaming = id
			t.rename.Start(s.Name())
			return nil
		}}))
	t.Add(h.Contribute(registry.MenuItem{Name: "session.tab.rename", Label: "Rename…", Group: "session", Order: 5,
		When: registry.MenuWhen{Subject: kit.SessionSubject, Help: "shell/tabs"}, Run: func(ctx registry.Ctx, at registry.MenuCtx) error {
			return h.Run(ctx, "session.tab.rename", registry.Args{"id": strings.TrimPrefix(at.Subject, kit.SessionSubject)})
		}}))
	t.Add(h.Picker(sessionsSource(h)))
	t.Add(h.Contribute(uireg.Indicator{Name: "sessions", Slot: uireg.SlotHUD, Order: 30, Title: "Sessions", Help: kit.HUDHelp + "#sessions",
		Note: func() string { return words.Counted(len(h.State().Sessions), "session") },
		Build: func(registry.Ctx) (ui.Node, error) {
			return &ui.Func{Key: "sessions", Fn: func(c *ui.Ctx) { t.sessionsPanel(c, h) }}, nil
		}}))
	t.Add(h.View(kit.TitleBarView, uireg.ViewFunc(func(vc uireg.ViewCtx) ui.Node {
		return &ui.Func{Key: "titlebar", Fn: func(c *ui.Ctx) { t.build(c, h, vc) }}
	})))
	return nil
}

// tabH is a session's tab: its name over its status line, standing on the bottom of the title bar.
const (
	tabH      = 42
	tabRadius = 9
)

func (t *SessionTabs) build(c *ui.Ctx, h plugin.Host, vc uireg.ViewCtx) {
	th := c.Theme()
	st := h.State()
	c.Row("titlebar", ui.Style{W: ui.Flex(1), H: ui.Px(kit.TitleH), Cross: ui.Center, Fill: th.C(tTitleBg), Role: ui.RoleToolbar, Label: "Sessions"}, func(c *ui.Ctx) {
		c.Row("brand", ui.Style{H: ui.Flex(1), Pad: ui.PadXY(10, 0), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
			kit.BarSlot(c, h, uireg.SlotTitleBrand, vc)
		})
		// Home's tabs stand on the bottom of the bar, as the sessions' do: the one in front joins what's under it.
		c.Row("home", ui.Style{H: ui.Flex(1), Cross: ui.End}, func(c *ui.Ctx) {
			t.homeTab(c, h)
			for _, name := range kit.HomePinned(h) {
				if s, ok := uireg.HomeSectionNamed(h, name); ok {
					t.pinnedTab(c, h, s)
				}
			}
		})
		// Tabs shrink, then fold into the overflow, to fit; past even that, they scroll sideways.
		open := openTabs(st)
		shown, folded, compact := t.fit(c, h, open)
		o := widget.StripOpts{Help: "shell/tabs"}
		for _, s := range shown {
			o.Items = append(o.Items, s.ID())
		}
		if st.Focus != "" {
			o.Active = st.Focus
		}
		widget.Strip(c, "tabs", ui.Style{H: ui.Flex(1), W: ui.Flex(1), Cross: ui.End, Role: ui.RoleTabList, Label: "Sessions"}, o, func(c *ui.Ctx) {
			c.Box("lead", ui.Style{W: ui.Px(tabRadius + 1)}, nil) // room for the first tab's foot
			for j, s := range shown {
				if j > 0 {
					// The tabs behind are split by a short rule, left out beside the one in front, which needs no edge.
					rule := th.C(tTitleLine)
					if s.ID() == st.Focus || shown[j-1].ID() == st.Focus {
						rule = color.NRGBA{}
					}
					c.Row(fmt.Sprint("sep", j), ui.Style{W: ui.Px(tabSepW), H: ui.Px(tabH), Main: ui.Center, Cross: ui.Center}, func(c *ui.Ctx) {
						c.Box("rule", ui.Style{W: ui.Px(1), H: ui.Px(18), Fill: rule}, nil)
					})
				}
				t.tab(c, h, slices.IndexFunc(open, func(o core.Session) bool { return o.ID() == s.ID() }), s, s.ID() == st.Focus && !st.Home, compact)
			}
			if len(folded) > 0 {
				t.overflow(c, h, open, folded)
			}
			if h.Available("session.new", nil) {
				c.Row("new", ui.Style{H: ui.Px(tabH), Pad: ui.Insets{L: tabRadius + 4, R: 8}, Cross: ui.Center}, func(c *ui.Ctx) {
					tip := "New session"
					if k := kit.BoundKey(h, "session.new", nil); k != "" {
						tip += " " + k
					}
					if k := kit.BoundKey(h, "session.quick.start", nil); k != "" {
						tip += " · quick session " + k + ", or right-click"
					}
					if widget.IconButton(c, "b", "+", widget.IconButtonOpts{Label: "New session", Tooltip: tip, Help: kit.NewSessionHelp, Size: 22}) {
						kit.RunOrNotify(h, "shell", "session.new", nil)
					}
				})
			}
		})
		c.Row("right", ui.Style{Pad: ui.PadXY(14, 0), Gap: 14, Cross: ui.Center}, func(c *ui.Ctx) {
			kit.BarSlot(c, h, uireg.SlotTitleBar, vc)
		})
	})
}

// homeTab is Home's tab, first and pinned: its mark, with what needs you that no session's tab counts beside it, in
// front while Home shows.
func (t *SessionTabs) homeTab(c *ui.Ctx, h plugin.Host) {
	th := c.Theme()
	showing := services.HomeShowing(h)
	on := showing != "" && !kit.HomeSectionPinned(h, showing)
	n := 0
	if needs, ok := services.NeedsOf(h); ok {
		var tabs []string
		for _, id := range h.State().Tabs {
			tabs = append(tabs, string(id))
		}
		n = needs.Outside(tabs)
	}
	mark := th.C(tTabName)
	if on {
		mark = th.C(tTabNameOn)
	}
	tip := "Home"
	if key := kit.BoundKey(h, "home.open", nil); key != "" {
		tip += " " + key
	}
	if n > 0 {
		tip += fmt.Sprintf(" · %d %s you", n, words.Plural(n, "needs", "need"))
	}
	in := widget.Clickable(c, "home", ui.Style{Dir: ui.Row, H: ui.Px(tabH), Pad: ui.PadXY(14, 0), Gap: 7, Cross: ui.Center,
		NoHover: true, Help: "shell/home", Role: ui.RoleTab, Selected: on, Label: "Home", Tooltip: tip, NoFocus: true}, func(c *ui.Ctx) {
		if on {
			widget.Joined(c, "surface", th.C(tTabOn), tabRadius)
		} else if widget.PointerIn(c) {
			widget.Joined(c, "surface", th.C(tTabHover), tabRadius)
		}
		icons.Icon(c, h, "mark", "home", 16, mark)
		if n > 0 {
			draw.CountPill(c, "needs", n, th.C(theme.StatusNeedsYou))
		}
	})
	if in.Clicked {
		kit.RunOrNotify(h, "shell", "home.open", nil)
	}
}

// tab is s's tab: its name over a line of its state, the asks waiting in it and its key. The one in front is the
// surface under the title bar, joined to it; the others sit on the band.
func (t *SessionTabs) tab(c *ui.Ctx, h plugin.Host, i int, s core.Session, on bool, shrunk float32) {
	compact := shrunk > 0
	th := c.Theme()
	name := th.C(tTabName)
	if on {
		name = th.C(tTabNameOn)
	}
	mono := func(size float32, w typeset.Weight) typeset.FontSpec {
		return typeset.FontSpec{Family: typeset.Mono, Size: size, Weight: w}
	}
	// Under the pointer, the tab keeps the width it had before, and its ✕ takes room from the end of its name.
	st := ui.Style{Dir: ui.Column, H: ui.Px(tabH), Pad: ui.Insets{L: 12, T: 5, R: 14, B: 5}, Gap: 4, Main: ui.Center,
		NoHover: true, Help: "shell/tabs", Role: ui.RoleTab, Selected: on, Label: s.Name(), Subject: kit.SessionSubject + string(s.ID()),
		Drag: &ui.DragData{Kind: tabDragKind, Data: s.ID(), Label: s.Name()}, Drop: []string{tabDragKind}, NoFocus: true}
	id := c.Next(s.ID())
	switch r, ok := c.Rect(id); {
	case compact:
		st.W, st.Dir, st.Cross, st.Tooltip = ui.Px(shrunk), ui.Row, ui.Center, s.Name()
	case ok && c.PointerOver(id):
		st.W = ui.Px(r.Dx())
	case ok:
		t.fullW[s.ID()] = r.Dx()
	}
	in := widget.Clickable(c, s.ID(), st, func(c *ui.Ctx) {
		hover := widget.PointerIn(c)
		switch {
		case on:
			widget.Joined(c, "surface", th.C(tTabOn), tabRadius)
		case hover:
			widget.Joined(c, "surface", th.C(tTabHover), tabRadius)
		}
		if s.Status() == core.StatusWorking {
			widget.Shimmer(c, "shimmer", widget.ShimmerOpts{Tone: th.C(theme.StatusWorking), Radius: tabRadius})
		}
		var call float32
		var callTone render.Color
		if !on {
			call, callTone = callFrom(c, h, s)
		}
		top := ui.Style{H: ui.Px(16), Gap: 7, Cross: ui.Center}
		if hover || compact {
			top.W = ui.Flex(1)
		}
		c.Row("top", top, func(c *ui.Ctx) {
			mark := draw.StatusMark(c, "mark", s.Status(), 9)
			if call > 0 {
				widget.GlowRing(c, "glow", mark, theme.WithAlpha(callTone, float64(call)))
			}
			if t.renaming == s.ID() {
				t.nameField(c, h, s)
			} else if hover {
				c.Row("name", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
					c.Text("name", s.Name(), ui.TextStyle{Font: typeset.FontSpec{Family: typeset.UI, Size: 12.5, Weight: weight(on)}, Color: name})
				})
				if widget.IconButton(c, "close", "✕", widget.IconButtonOpts{Label: "Close " + s.Name(), Help: "shell/tabs", Size: 16}) {
					closeSession(h, s.ID())
				}
			} else {
				c.Row("name", ui.Style{W: map[bool]ui.Size{true: ui.Flex(1)}[compact], Clip: compact}, func(c *ui.Ctx) {
					c.Text("name", s.Name(), ui.TextStyle{Font: typeset.FontSpec{Family: typeset.UI, Size: 12.5, Weight: weight(on)}, Color: name})
				})
			}
		})
		if compact {
			return
		}
		c.Row("state", ui.Style{H: ui.Px(12), Gap: 7, Cross: ui.Center, Pad: ui.Insets{L: 16}}, func(c *ui.Ctx) {
			if w := statusWord(s); w != "" {
				col := th.C(tTabMini)
				if s.Status() == core.StatusNeedsYou || s.Status() == core.StatusPermission {
					col = th.C(kit.StatusTokens[s.Status()])
				}
				c.Text("mini", w, ui.TextStyle{Font: mono(10, typeset.Medium), Color: col})
			}
			if needs, ok := services.NeedsOf(h); ok {
				if n, tone := needs.Count(string(s.ID())); n > 0 {
					fill, ok := th.Color(tone)
					if !ok {
						fill = th.C(theme.StatusPermission)
					}
					draw.CountPill(c, "asks", n, fill)
				}
			}
			if n := s.Unseen(); n > 0 {
				c.Text("errs", fmt.Sprintf("✕%d", n), ui.TextStyle{Font: mono(10, typeset.SemiBold), Color: th.C(theme.Error)})
			}
			if i < 9 {
				c.Text("key", fmt.Sprintf("⌘%d", i+1), ui.TextStyle{Font: mono(9.5, typeset.Medium), Color: th.C(tTabKey)})
			}
		})
	})
	if in.Clicked {
		kit.RunOrNotify(h, "shell", "session.focus", registry.Args{"id": string(s.ID())})
	}
	t.peek(c, h, s, id, on)
	if d := in.Dropped; d != nil {
		if id, ok := d.Data.(core.SessionID); ok && id != s.ID() {
			if err := h.Run(context.Background(), "session.tab.move", registry.Args{"id": string(id), "index": i + 1}); err != nil {
				h.Log().Error("session-tabs", "move", id, "err", err)
			}
		}
	}
}

// peek opens a card under the tab of s, behind, once the pointer has rested on it a moment: what each TabPeek draws
// for it (its first item waiting on you, answerable there; its agent's last activity). It stays while the pointer
// moves into it.
func (t *SessionTabs) peek(c *ui.Ctx, h plugin.Host, s core.Session, anchor ui.ID, on bool) {
	peeks := registry.ContributionsOf[uireg.TabPeek](h)
	if on || len(peeks) == 0 {
		return
	}
	slices.SortStableFunc(peeks, func(a, b uireg.TabPeek) int { return a.Order - b.Order })
	switch over := c.PointerOver(anchor); {
	case over && t.hoverTab != s.ID():
		t.hoverTab, t.hoverSince = s.ID(), c.Now()
	case !over && t.hoverTab == s.ID() && t.peekTab != s.ID():
		t.hoverTab = ""
	}
	if t.peekTab != s.ID() {
		if t.hoverTab != s.ID() {
			return
		}
		if due := t.hoverSince.Add(peekDelay); c.Now().Before(due) {
			c.WakeAt(due)
			return
		}
		t.peekTab = s.ID()
	}
	shown := widget.HoverCard(c, "peek."+string(s.ID()), anchor, widget.HoverCardOpts{Label: "Peek at " + s.Name(), Help: "shell/needs#peek", Width: 420,
		Below: true}, func(c *ui.Ctx) {
		drew := false
		for _, p := range peeks {
			registry.IgnorePanic(func() { drew = p.Draw(c, s.ID()) || drew })
		}
		if !drew {
			c.Text("none", "Nothing here needs you.", widget.UIFont(12, c.Theme().C(theme.FgFaint)))
		}
	})
	if !shown {
		t.peekTab, t.hoverTab = "", ""
	}
}

// callFrom washes the tab of s, behind, in the tone of a prompt waiting in it: a few pulses as each comes, then
// steady until it's seen. It returns how strongly it's calling now, and in what colour.
func callFrom(c *ui.Ctx, h plugin.Host, s core.Session) (float32, render.Color) {
	needs, ok := services.NeedsOf(h)
	if !ok {
		return 0, render.Color{}
	}
	key, tone, ok := needs.Calling(string(s.ID()))
	if !ok {
		return 0, render.Color{}
	}
	th := c.Theme()
	col, ok := th.Color(tone)
	if !ok {
		col = th.C(theme.StatusPermission)
	}
	wash := th.C(tTabCalling)
	strength := widget.Pulse(c, "call", key, widget.PulseOpts{Rest: callRest})
	col.A = uint8(float32(wash.A) * strength)
	widget.Joined(c, "calling", col, tabRadius)
	c.Box("calls", ui.Style{Float: &ui.Float{Fill: true}, W: ui.Flex(1), H: ui.Flex(1), Z: ui.LayerUnder, Role: ui.RoleText, Label: "Calls for you"}, nil)
	return (strength - callRest) / (1 - callRest), col
}

// callRest is the strength a call's pulses settle at.
const callRest = .45

// weight is a tab name's: the one in front's is heavier.
func weight(on bool) typeset.Weight {
	if on {
		return typeset.SemiBold
	}
	return typeset.Normal
}

// tabDragKind is what a session's tab carries as it's dragged along the tabs.
const tabDragKind = "oriel.session-tab"

// nameField edits s's name in its tab: ⏎ renames it, Escape leaves it as it was.
func (t *SessionTabs) nameField(c *ui.Ctx, h plugin.Host, s core.Session) {
	name, done := widget.RenameField(c, "rename", &t.rename, widget.InputOpts{Label: "Rename " + s.Name(), Width: ui.Px(180), Help: "shell/tabs"})
	if !t.rename.On {
		t.renaming = ""
	}
	if done && name != "" && name != s.Name() {
		if err := h.Run(context.Background(), "session.rename", registry.Args{"id": string(s.ID()), "name": name}); err != nil {
			kit.NotifyError(h, "session.rename", err, true)
		}
	}
}

// openTabs is the sessions with a tab, in the order they opened.
func openTabs(st core.State) []core.Session {
	var out []core.Session
	for _, id := range st.Tabs {
		if s, ok := st.Session(id); ok {
			out = append(out, s)
		}
	}
	return out
}

// closeSession is a session tab's ✕: session.close, which ends the session, or with nothing contributing it, closing
// its tab.
func closeSession(h plugin.Host, id core.SessionID) {
	args := registry.Args{"id": string(id)}
	cmd := "session.close"
	if !h.Available(cmd, args) {
		cmd = "session.tab.close"
	}
	if err := h.Run(context.Background(), cmd, args); err != nil {
		kit.NotifyError(h, cmd, err, true)
	}
}

// close closes id's tab, or the front one's. The one in front hands the front to its neighbour, or to the start view.
func (t *SessionTabs) close(h plugin.Host, id core.SessionID) error {
	st := h.State()
	if id == "" {
		id = st.Focus
	}
	i := slices.Index(st.Tabs, id)
	if i < 0 {
		return fmt.Errorf("no tab for %q", id)
	}
	if err := h.Apply(core.TabClosed{ID: id}); err != nil {
		return err
	}
	if id != st.Focus {
		return nil
	}
	rest := slices.Delete(slices.Clone(st.Tabs), i, i+1)
	if len(rest) == 0 {
		w, ok := kit.WindowOf(h)
		if !ok {
			return errors.New("no window to go back to the start in")
		}
		return w.Reopen("", "")
	}
	return h.Run(context.Background(), "session.focus", registry.Args{"id": string(rest[min(i, len(rest)-1)])})
}

// sessionsSource is the sessions, the ones that need you first.
func sessionsSource(h plugin.Host) uireg.PickerSource {
	boost := map[core.Status]int{core.StatusNeedsYou: 40, core.StatusPermission: 30, core.StatusReviewer: 10}
	return uireg.PickerSource{ID: "sessions", Title: "Sessions", Order: 10,
		Key: func() any { return h.State().Seq },
		Items: func(registry.Ctx, string) []uireg.PickerItem {
			var out []uireg.PickerItem
			tabs := map[core.SessionID]int{}
			for i, s := range openTabs(h.State()) {
				tabs[s.ID()] = i
			}
			for _, s := range h.Sessions() {
				it := uireg.PickerItem{ID: string(s.ID()), Label: s.Name(), Detail: string(s.Kind()), Note: statusWord(s),
					IconStyle: "status." + string(s.Status()), Boost: boost[s.Status()], Data: s}
				if i, ok := tabs[s.ID()]; ok && i < 9 {
					it.Key = fmt.Sprintf("⌘%d", i+1)
				}
				out = append(out, it)
			}
			return out
		},
		Preview: func(it uireg.PickerItem) ui.Node {
			s, ok := uireg.PickerData[core.Session](it)
			if !ok {
				return nil
			}
			return &ui.Func{Key: "session", Fn: func(c *ui.Ctx) {
				th := c.Theme()
				c.Column("p", ui.Style{W: ui.Flex(1), Gap: 12}, func(c *ui.Ctx) {
					tone := ui.TextStyle{Color: th.C(kit.StatusTokens[s.Status()])}
					draw.PreviewHead(c, strings.ReplaceAll(string(s.Status()), "_", " "), tone, s.Name())
					draw.PreviewField(c, "kind", string(s.Kind()))
					draw.PreviewField(c, "session", string(s.ID()))
					if n := s.Unseen(); n > 0 {
						draw.PreviewField(c, "errors", fmt.Sprintf("%d unseen", n))
					}
				})
			}}
		},
		Run: func(ctx registry.Ctx, it uireg.PickerItem) error {
			return h.Run(ctx, "session.open", registry.Args{"id": it.ID})
		},
	}
}
