package sessions

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/draw"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/services"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

var (
	tCard     = theme.Declare("home.session.card", "bg.raised")
	tCardLine = theme.Declare("home.session.card.line", "line")
	tCardCall = theme.Declare("home.session.card.calling", "alpha(status.needs_you, 55%)")
)

const cardW = 264

// nowSessions is Home › Now's Your sessions: a card for each session with a tab open, in the tabs' order.
func nowSessions(h plugin.Host) uireg.Indicator {
	return uireg.Indicator{Name: "now.sessions", Slot: uireg.SlotNowMain, Order: 20, Title: "Your sessions", Help: "shell/home#sessions",
		Note:  func() string { return fmt.Sprint(len(openTabs(h.State()))) },
		Shown: func() bool { return len(openTabs(h.State())) > 0 }, // none open, the start box stands for it
		Build: func(registry.Ctx) (ui.Node, error) {
			return &ui.Func{Key: "sessions-now", Fn: func(c *ui.Ctx) { sessionCards(c, h) }}, nil
		}}
}

// sessionCards are the cards, then one to start a session.
func sessionCards(c *ui.Ctx, h plugin.Host) {
	peeks := slices.DeleteFunc(registry.ContributionsOf[uireg.TabPeek](h), func(p uireg.TabPeek) bool { return !p.Card })
	slices.SortStableFunc(peeks, func(a, b uireg.TabPeek) int { return a.Order - b.Order })
	c.Row("cards", ui.Style{W: ui.Flex(1), Gap: 10, Wrap: true}, func(c *ui.Ctx) {
		for i, s := range openTabs(h.State()) {
			sessionCard(c, h, i, s, peeks)
		}
		if h.Available("session.new", nil) {
			newCard(c, h)
		}
	})
}

// sessionCard is a session's card: its mark, name and kind; what its card peeks draw; its state, what's waiting in
// it and its key. A click brings it to the front.
func sessionCard(c *ui.Ctx, h plugin.Host, i int, s core.Session, peeks []uireg.TabPeek) {
	th := c.Theme()
	line := th.C(tCardLine)
	n, tone := 0, ""
	if needs, ok := services.NeedsOf(h); ok {
		n, tone = needs.Count(string(s.ID()))
	}
	if n > 0 {
		line = th.C(tCardCall)
	}
	if widget.Clickable(c, s.ID(), ui.Style{Dir: ui.Column, W: ui.Px(cardW), Pad: ui.Pad(12), Gap: 9, Fill: th.C(tCard), Stroke: line, Border: 1, Radius: 8,
		Label: s.Name(), Subject: kit.SessionSubject + string(s.ID()), Help: "shell/home#sessions"}, func(c *ui.Ctx) {
		c.Row("top", ui.Style{W: ui.Flex(1), Gap: 7, Cross: ui.Center}, func(c *ui.Ctx) {
			draw.StatusMark(c, "mark", s.Status(), 9)
			c.Row("name", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
				c.Text("t", s.Name(), ui.TextStyle{Font: typeset.FontSpec{Family: typeset.UI, Size: 13, Weight: typeset.SemiBold}, Color: th.C(theme.Fg)})
			})
			kind := string(s.Kind())
			if sk, ok := registry.KindOf(h, s.Kind()); ok {
				kind = strings.ToLower(cmp.Or(sk.Spec().Title, kind))
			}
			c.Text("kind", kind, widget.MonoFont(10, th.C(theme.FgFaint)))
		})
		c.Column("peek", ui.Style{W: ui.Flex(1), Gap: 4, Clip: true}, func(c *ui.Ctx) {
			for _, p := range peeks {
				registry.IgnorePanic(func() { p.Draw(c, s.ID()) })
			}
		})
		c.Row("foot", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
			if w := statusWord(s); w != "" {
				c.Text("state", w, widget.MonoFont(10, th.C(kit.StatusTokens[s.Status()])))
			}
			if n > 0 {
				draw.CountPill(c, "asks", n, kit.TokenColour(th, tone, th.C(theme.StatusPermission)))
			}
			c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
			if i < 9 {
				c.Text("key", fmt.Sprintf("⌘%d", i+1), widget.MonoFont(9.5, th.C(tTabKey)))
			}
		})
	}).Clicked {
		kit.RunOrNotify(h, "sessions", "session.focus", registry.Args{"id": string(s.ID())})
	}
}

// newCard starts a session: the launcher.
func newCard(c *ui.Ctx, h plugin.Host) {
	th := c.Theme()
	key := kit.BoundKey(h, "session.new", nil)
	if widget.Clickable(c, "new", ui.Style{Dir: ui.Column, W: ui.Px(cardW), H: ui.Px(112), Gap: 6, Main: ui.Center, Cross: ui.Center, Stroke: th.C(tCardLine), Border: 1,
		Radius: 8, Label: "New session", Help: kit.NewSessionHelp}, func(c *ui.Ctx) {
		c.Text("plus", "+", widget.UIFont(18, th.C(theme.FgFaint)))
		c.Text("t", "New session", widget.UIFont(13, th.C(theme.FgMuted)))
		if key != "" {
			c.Text("k", key+" · or start from a review or ticket", widget.MonoFont(10, th.C(theme.FgFaint)))
		}
	}).Clicked {
		kit.RunOrNotify(h, "sessions", "session.new", nil)
	}
}
