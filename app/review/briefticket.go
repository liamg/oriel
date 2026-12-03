package review

import (
	"cmp"
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// ticketWord is a word that may be a ticket's key: ENG-2198, or eng-2198 in a branch's name.
var ticketWord = regexp.MustCompile(`(?i)\b[a-z][a-z0-9]{1,9}-[0-9]{1,6}\b`)

// prTicket is the ticket a pull request names, the first a tracker takes: in its branch's name, its title, then its
// description; from says where.
func prTicket(r registry.Contributions, full registry.ReviewDetail) (key, from string) {
	for _, src := range []struct{ text, from string }{
		{cmp.Or(full.Head, full.Request.Head), "linked from the branch name"},
		{full.Request.Title, "named in the title"},
		{full.Body, "named in the description"},
	} {
		for _, w := range ticketWord.FindAllString(src.text, -1) {
			if _, ok := registry.TrackerFor(r, strings.ToUpper(w)); ok {
				return strings.ToUpper(w), src.from
			}
		}
	}
	return "", ""
}

// briefTicket is a ticket as the Brief shows it, once its tracker has answered.
type briefTicket struct {
	done  bool
	since time.Time // when its tracker was asked
	t     registry.Ticket
	err   string
}

// ticket is key's ticket, asked of its tracker the first time it's wanted.
func (x *PRReview) ticket(key string) briefTicket {
	x.mu.Lock()
	defer x.mu.Unlock()
	if t, ok := x.tickets[key]; ok {
		return *t
	}
	t := &briefTicket{since: kit.WindowNow(x.h)}
	x.tickets[key] = t
	tr, ok := registry.TrackerFor(x.h, key)
	if !ok {
		t.done = true
		return *t
	}
	x.busy.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		got, err := registry.LookupTicket(ctx, tr, key)
		x.mu.Lock()
		t.t, t.done = got, true
		if err != nil {
			t.err = err.Error()
		}
		x.mu.Unlock()
		x.h.Redraw()
	})
	return *t
}

// ticketCard is the ticket the PR is for, as its tracker has it: its key and title, its state, and where the PR names
// it; a click opens it in its tracker.
func (x *PRReview) ticketCard(c *ui.Ctx, full registry.ReviewDetail) {
	key, from := prTicket(x.h, full)
	if key == "" {
		return
	}
	th, t := c.Theme(), x.ticket(key)
	reviewCard(c, "ticket", "TICKET", ui.Flex(1), func(c *ui.Ctx) {
		c.Row("head", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
			c.Text("k", key, widget.MonoFont(12, th.C(theme.Accent)))
			c.Row("t", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
				switch {
				case !t.done:
					widget.Busy(c, "asking", widget.LoadState{Phase: widget.Pending, Since: t.since}, widget.BusyOpts{Label: "Asking its tracker", Size: 11,
						Help: readingHelp})
				case t.err != "":
					c.Text("t", t.err, widget.UIFont(13, th.C(theme.Error)))
				default:
					c.Text("t", t.t.Title, widget.UIFont(13, th.C(theme.Fg)))
				}
			})
			if t.t.State != "" {
				widget.Chip(c, "state", t.t.State, kit.TokenColour(th, kit.TicketStageTone(t.t.Stage), th.C(theme.FgMuted)), readingHelp)
			}
		})
		var facts []string
		for _, f := range []string{t.t.Tracker, t.t.PriorityLabel, t.t.Project, from} {
			if f != "" {
				facts = append(facts, strings.ToLower(f))
			}
		}
		c.Row("facts", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
			c.Row("f", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
				c.Text("t", strings.Join(facts, " · "), widget.MonoFont(10.5, th.C(theme.FgFaint)))
			})
			if t.t.URL != "" && widget.Button(c, "open", "Open in "+cmp.Or(t.t.Tracker, "its tracker"), widget.ButtonOpts{Ghost: true, Help: readingHelp}) {
				x.run("system.open", registry.Args{"url": t.t.URL})
			}
		})
	})
}
