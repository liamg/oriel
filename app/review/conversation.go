package review

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// conversation is what others said on the PR, as its code host's threads: who began each, and where.
func conversation(se core.SessionState) []core.Thread {
	var out []core.Thread
	for _, t := range se.Threads {
		if t.Origin == core.OriginCodeHost && len(t.Comments) > 0 && t.Comments[0].Author != core.AuthorYou && t.Comments[0].Author != core.AuthorAgent {
			out = append(out, t)
		}
	}
	return out
}

// conversationSection is the PR's conversation in the navigator: each of its threads in a line, a click to open it.
func (x *PRReview) conversationSection(c *ui.Ctx, vc uireg.ViewCtx) {
	if vc.Session == nil {
		return
	}
	th, ts := c.Theme(), conversation(*vc.Session)
	c.Column("threads", ui.Style{W: ui.Flex(1), Pad: ui.Insets{L: 8, R: 8, B: 8}, Gap: 1, Role: ui.RoleList, Label: "What others said on the PR", Help: readingHelp}, func(c *ui.Ctx) {
		if len(ts) == 0 {
			c.Row("none", ui.Style{W: ui.Flex(1), Pad: ui.PadXY(6, 4), Clip: true}, func(c *ui.Ctx) {
				c.Text("t", "Nobody else has said anything on the PR yet.", widget.UIFont(12, th.C(theme.FgFaint)))
			})
		}
		for i, t := range ts {
			first := t.Comments[0]
			where := "the whole PR"
			if a := t.Anchor; a != nil && a.File != "" {
				where = fmt.Sprintf("%s:%d", a.File, a.Line)
			}
			if !t.Open() {
				where += " · resolved"
			}
			badges, words := prui.Badges(first.Body)
			who, said := cmp.Or(first.Name, "someone")+":", cmp.Or(core.Summary(words), core.Summary(t.Title))
			line := strings.Join(append(append([]string{who}, badges...), said), " ")
			if widget.Clickable(c, i, ui.Style{Dir: ui.Column, W: ui.Flex(1), Pad: ui.PadXY(6, 4), Gap: 2, Radius: 5, Role: ui.RoleListItem, Label: line,
				Help: readingHelp}, func(c *ui.Ctx) {
				c.Row("l", ui.Style{W: ui.Flex(1), Gap: 6, Cross: ui.Center, Clip: true}, func(c *ui.Ctx) {
					if len(badges) == 0 {
						c.Text("t", who+" "+said, widget.UIFont(12, th.C(theme.Fg)))
						return
					}
					c.Text("who", who, widget.UIFont(12, th.C(theme.Fg)))
					for j, b := range badges {
						c.Box(j, ui.Style{Keep: true}, func(c *ui.Ctx) { prui.BadgeChip(c, "b", b, readingHelp) })
					}
					c.Text("t", said, widget.UIFont(12, th.C(theme.Fg)))
				})
				c.Row("w", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) { c.Text("t", where, widget.MonoFont(10.5, th.C(theme.FgFaint))) })
			}).Clicked {
				x.run("request.open", registry.Args{"thread": string(t.ID)})
			}
		}
	})
}
