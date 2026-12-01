package review

import (
	"fmt"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// nowShown is how many requests Home › Now lists; Reviews has them all.
const nowShown = 5

// nowReviews is Home › Now's Reviews waiting on you: the oldest asks first, each with Review to start it; a click on
// one opens it in Home's Reviews.
func (x *Reviews) nowReviews() uireg.Indicator {
	return uireg.Indicator{Name: "now.reviews", Slot: uireg.SlotNowSide, Order: 10, Title: "Reviews waiting on you", Help: reviewsHelp + "#home",
		Note: func() string {
			if n := x.count(); n > 0 {
				return fmt.Sprint(n)
			}
			return ""
		},
		Build: func(registry.Ctx) (ui.Node, error) { return &ui.Func{Key: "reviews-now", Fn: x.nowList}, nil }}
}

func (x *Reviews) nowList(c *ui.Ctx) {
	th := c.Theme()
	var waiting []reviewRow
	for _, r := range x.rows() {
		if r.waiting() {
			waiting = append(waiting, r)
		}
	}
	c.Column("reviews", ui.Style{W: ui.Flex(1), Gap: 2}, func(c *ui.Ctx) {
		if len(waiting) == 0 {
			c.Text("none", "No review waiting on you.", widget.UIFont(12, th.C(theme.FgFaint)))
			return
		}
		many := len(x.pageSources()) > 1
		for _, r := range waiting[:min(len(waiting), nowShown)] {
			c.Row(r.req.URL, ui.Style{W: ui.Flex(1), Gap: 6, Cross: ui.Center}, func(c *ui.Ctx) {
				if widget.Clickable(c, "open", ui.Style{W: ui.Flex(1), Label: r.req.Title, Help: reviewsHelp + "#home"}, func(c *ui.Ctx) {
					x.reviewRowView(c, r, many)
				}).Clicked {
					kit.RunOrNotify(x.h, "reviews", "reviews.open", registry.Args{"url": r.req.URL})
				}
				if widget.Button(c, "review", "Review", widget.ButtonOpts{Help: reviewsHelp + "#home"}) {
					x.act(r)
				}
			})
		}
		if len(waiting) > nowShown && widget.Link(c, "all", fmt.Sprintf("all %d →", len(waiting)), reviewsHelp+"#home") {
			kit.RunOrNotify(x.h, "reviews", "reviews.open", nil)
		}
	})
}
