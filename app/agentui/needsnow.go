package agentui

import (
	"fmt"

	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// nowNeeds is Home › Now's Needs you: every item waiting, open to answer in place, oldest first; the snoozed fold at
// its foot.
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
	c.Column("needs", ui.Style{W: ui.Flex(1), Gap: 8}, func(c *ui.Ctx) {
		if len(rows) == 0 {
			c.Text("none", "Nothing needs you. Questions, permissions, replies, review requests and failing checks show here as they come.",
				widget.UIFont(12, th.C(theme.FgFaint)))
		}
		for _, r := range rows {
			k := r.item.Key()
			c.Column(k, ui.Style{W: ui.Flex(1)}, func(c *ui.Ctx) { x.draw(c, r, uireg.ItemPlace{Listed: true}) })
		}
		if len(asleep) > 0 {
			x.sleepers(c, asleep)
		}
	})
}
