package agentui

import (
	"fmt"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// nowNeeds is Home › Now's Needs you: every item waiting, oldest first, as the queue's rows (what, whose and where,
// when) that go where it's answered, with what can be answered in place open under its row; the snoozed fold at its
// foot.
func (x *Needs) nowNeeds() uireg.Indicator {
	return uireg.Indicator{Name: "now.needs", Slot: uireg.SlotNowMain, Order: 10, Title: "Needs you", Help: needsHelp + "#home",
		Note: func() string {
			n := len(x.queue(nil))
			if n == 0 {
				return ""
			}
			return fmt.Sprintf("%d · oldest first", n)
		},
		Build: func(registry.Ctx) (ui.Node, error) { return &ui.Func{Key: "needs-now", Fn: x.nowList}, nil }}
}

func (x *Needs) nowList(c *ui.Ctx) {
	th := c.Theme()
	rows := x.queue(nil)
	asleep := x.sleeping()
	now := c.Now()
	c.Column("needs", ui.Style{W: ui.Flex(1), Gap: 8, Role: ui.RoleList, Label: "Needs you"}, func(c *ui.Ctx) {
		if len(rows) == 0 {
			c.Text("none", "Nothing needs you. Questions, permissions, replies, review requests and failing checks show here as they come.",
				widget.UIFont(12, th.C(theme.FgFaint)))
		}
		for _, r := range rows {
			k := r.item.Key()
			c.Column(k, ui.Style{W: ui.Flex(1), Gap: 4}, func(c *ui.Ctx) {
				if x.row(c, r, false, now) {
					kit.RunOrNotify(x.h, "needs", "needs.go.run", registry.Args{"id": k})
				}
				if it := r.item; it.Draw != nil || it.Body != nil || len(it.Actions) > 0 || it.Detail != "" || it.Code != "" {
					c.Box("open", ui.Style{W: ui.Flex(1), Pad: ui.Insets{L: 4, R: 4}}, func(c *ui.Ctx) { x.draw(c, r, uireg.ItemPlace{Listed: true, UnderRow: true}) })
				}
			})
		}
		if len(asleep) > 0 {
			x.sleepers(c, asleep)
		}
	})
}
