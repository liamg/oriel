package tickets

import (
	"fmt"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// nowShown is how many tickets Home › Now lists; Tickets has them all.
const nowShown = 5

// nowTickets is Home › Now's Tickets: those assigned to you, each with Plan to start on it, or Continue into its
// session; a click on one opens it in Home's Tickets.
func (x *Tickets) nowTickets() uireg.Indicator {
	return uireg.Indicator{Name: "now.tickets", Slot: uireg.SlotNowSide, Order: 20, Title: "Tickets assigned", Help: ticketsHelp + "#home",
		Note: func() string {
			if n := len(x.assigned()); n > 0 {
				return fmt.Sprint(n)
			}
			return ""
		},
		Build: func(registry.Ctx) (ui.Node, error) { return &ui.Func{Key: "tickets-now", Fn: x.nowList}, nil }}
}

// assigned are the rows that are tickets.
func (x *Tickets) assigned() []ticketRow {
	var out []ticketRow
	for _, r := range x.rows() {
		if r.ticket != nil {
			out = append(out, r)
		}
	}
	return out
}

func (x *Tickets) nowList(c *ui.Ctx) {
	th := c.Theme()
	rows := x.assigned()
	c.Column("tickets", ui.Style{W: ui.Flex(1), Gap: 2}, func(c *ui.Ctx) {
		if len(rows) == 0 {
			c.Text("none", "No ticket assigned to you.", widget.UIFont(12, th.C(theme.FgFaint)))
			return
		}
		for _, r := range rows[:min(len(rows), nowShown)] {
			c.Row(r.ticket.Key, ui.Style{W: ui.Flex(1), Gap: 6, Cross: ui.Center}, func(c *ui.Ctx) {
				if widget.Clickable(c, "open", ui.Style{W: ui.Flex(1), Label: r.ticket.Key + " " + r.ticket.Title, Help: ticketsHelp + "#home"}, func(c *ui.Ctx) {
					x.ticketRowView(c, r, false)
				}).Clicked {
					x.page.sel = r.ticket.Key
					kit.RunOrNotify(x.h, "tickets", "tickets.open", nil)
				}
				label := "Plan"
				if se, ok := kit.TicketSession(x.h, r.ticket.Key); ok {
					label = kit.ContinueLabel(se)
				}
				if widget.Button(c, "act", label, widget.ButtonOpts{Help: ticketsHelp + "#home"}) {
					x.act(r, core.KindPlan, true)
				}
			})
		}
		if len(rows) > nowShown && widget.Link(c, "all", fmt.Sprintf("all %d →", len(rows)), ticketsHelp+"#home") {
			kit.RunOrNotify(x.h, "tickets", "tickets.open", nil)
		}
	})
}
