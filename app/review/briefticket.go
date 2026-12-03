package review

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// maxPRTickets bounds the words a pull request's Brief asks the trackers about.
const maxPRTickets = 8

// prKey is a word a pull request names that may be a ticket's key; from says where.
type prKey struct{ key, from string }

// prTicketKeys are the words a pull request names that a tracker takes, each once: in its branch's name, its title,
// then its description. They're only candidates until a tracker finds them.
func prTicketKeys(r registry.Contributions, full registry.ReviewDetail) []prKey {
	var out []prKey
	for _, src := range []struct{ text, from string }{
		{cmp.Or(full.Head, full.Request.Head), "linked from the branch name"},
		{full.Request.Title, "named in the title"},
		{full.Body, "named in the description"},
	} {
		for _, k := range registry.TicketKeysIn(src.text) {
			seen := slices.ContainsFunc(out, func(p prKey) bool { return p.key == k })
			if _, ok := registry.TrackerFor(r, k); ok && !seen && len(out) < maxPRTickets {
				out = append(out, prKey{k, src.from})
			}
		}
	}
	return out
}

// briefTicket is a word the Brief asked the trackers about: found once one has it.
type briefTicket struct {
	found bool
	t     registry.Ticket
}

// ticket is what the trackers say of key, asked the first time it's wanted.
func (x *PRReview) ticket(key string) briefTicket {
	x.mu.Lock()
	defer x.mu.Unlock()
	if t, ok := x.tickets[key]; ok {
		return *t
	}
	t := &briefTicket{}
	x.tickets[key] = t
	x.busy.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		got, found := registry.FindTicket(ctx, x.h, key)
		x.mu.Lock()
		t.t, t.found = got, found
		x.mu.Unlock()
		x.h.Redraw()
	})
	return *t
}

// ticketCard is the tickets the PR names that a tracker found, as it has them: each's key, title, state, and where
// the PR names it. A word no tracker finds (GPT-4) isn't a ticket and isn't shown; the card waits for the answers.
func (x *PRReview) ticketCard(c *ui.Ctx, full registry.ReviewDetail) {
	var found []briefTicket
	var from []string
	for _, k := range prTicketKeys(x.h, full) {
		if t := x.ticket(k.key); t.found {
			found, from = append(found, t), append(from, k.from)
		}
	}
	if len(found) == 0 {
		return
	}
	reviewCard(c, "ticket", "TICKET", ui.Flex(1), func(c *ui.Ctx) {
		c.Column("list", ui.Style{W: ui.Flex(1), Gap: 10, Role: ui.RoleGroup, Label: "Tickets the PR names"}, func(c *ui.Ctx) {
			for i, t := range found {
				c.Column(t.t.Key, ui.Style{W: ui.Flex(1), Gap: 8}, func(c *ui.Ctx) { x.ticketRow(c, t.t, from[i]) })
			}
		})
	})
}

// ticketRow is one ticket on the card; its key opens it in a tab of its own, and its tracker's button in the browser.
func (x *PRReview) ticketRow(c *ui.Ctx, t registry.Ticket, from string) {
	th := c.Theme()
	c.Row("head", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
		if widget.Link(c, "k", t.Key, readingHelp) {
			x.run("ticket.open", registry.Args{"ticket": t.Key})
		}
		c.Row("t", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
			c.Text("t", t.Title, widget.UIFont(13, th.C(theme.Fg)))
		})
		if t.State != "" {
			widget.Chip(c, "state", t.State, kit.TokenColour(th, kit.TicketStageTone(t.Stage), th.C(theme.FgMuted)), readingHelp)
		}
	})
	var facts []string
	for _, f := range []string{t.Tracker, t.PriorityLabel, t.Project, from} {
		if f != "" {
			facts = append(facts, strings.ToLower(f))
		}
	}
	c.Row("facts", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
		c.Row("f", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
			c.Text("t", strings.Join(facts, " · "), widget.MonoFont(10.5, th.C(theme.FgFaint)))
		})
		if t.URL != "" && widget.Button(c, "open", "Open in "+cmp.Or(t.Tracker, "its tracker"), widget.ButtonOpts{Ghost: true, Help: readingHelp}) {
			x.run("system.open", registry.Args{"url": t.URL})
		}
	})
}
