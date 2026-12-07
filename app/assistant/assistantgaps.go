package assistant

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/liamg/oriel/conversation"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/services"
)

// Gaps: what code spots over the links map that someone has likely forgotten, each a notable moment with what Ori
// can offer to do about it. A gap isn't raised again for gapAgain, or ever once dismissed.

const (
	gapAgain     = 24 * time.Hour
	gapStale     = 48 * time.Hour   // a started ticket of the user's with nothing on it
	gapUnraised  = 30 * time.Minute // a session's work pushed, no PR, nothing happening
	gapReviewFor = 24 * time.Hour   // a review asked of the user, waiting
)

type gap struct {
	key    string
	text   string
	ticket string
	url    string
	offers []conversation.Item
}

func toolItem(title, text, tool string, args map[string]any) conversation.Item {
	b, _ := json.Marshal(args)
	return conversation.Item{Title: title, Text: text, Tool: tool, Args: string(b)}
}

// checkGaps brings the map up to date and raises each gap found that's not been raised lately.
func (x *Assistant) checkGaps() {
	x.refreshLinks()
	for _, g := range x.findGaps() {
		if x.links.Never[g.key] {
			continue
		}
		if _, ok := x.links.Raised[g.key]; ok {
			continue
		}
		x.links.Raised[g.key], x.links.dirty = x.h.Clock().Now(), true
		x.add(moment{Kind: momentGap, Text: g.text, Ticket: g.ticket, URL: g.url, Notable: true, Key: g.key, Offers: g.offers})
	}
	x.saveLinks()
}

// dismissGap is Not now on a gap's bubble: it's never raised again.
func (x *Assistant) dismissGap(keys ...string) {
	for _, k := range keys {
		x.links.Never[k], x.links.dirty = true, true
	}
	x.saveLinks()
}

// findGaps are the gaps in the map now, in a steady order.
func (x *Assistant) findGaps() []gap {
	now := x.h.Clock().Now()
	st := x.h.State()
	live := func(id string) bool {
		se, ok := st.Session(core.SessionID(id))
		return ok && !se.Snapshot().Archived
	}
	var out []gap
	ids := make([]string, 0, len(x.links.Nodes))
	for id := range x.links.Nodes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	near := func(id, kind string) []*linkNode {
		var ns []*linkNode
		for _, s := range x.neighbours(id, 1) {
			if s.Kind == kind {
				ns = append(ns, x.links.Nodes[s.ID])
			}
		}
		return ns
	}
	for _, id := range ids {
		n := x.links.Nodes[id]
		switch n.Kind {
		case nodePR:
			out = append(out, x.prGaps(n, near, now)...)
		case nodeTicket:
			if g, ok := staleTicket(n, near, live, now); ok {
				out = append(out, g)
			}
		}
	}
	out = append(out, x.sessionGaps(st, now)...)
	for _, e := range x.links.Edges {
		if e.Source != "files" || !live(e.A) || !live(e.B) {
			continue
		}
		a, b := x.links.Nodes[e.A], x.links.Nodes[e.B]
		if a == nil || b == nil {
			continue
		}
		out = append(out, gap{key: "clash:" + e.A + "|" + e.B,
			text:   fmt.Sprintf("%s and %s are both changing the same files in one repo", a.Label, b.Label),
			offers: []conversation.Item{{Title: a.Label, Session: e.A}, {Title: b.Label, Session: e.B}}})
	}
	slices.SortStableFunc(out, func(a, b gap) int { return strings.Compare(a.key, b.key) })
	return out
}

func (x *Assistant) prGaps(n *linkNode, near func(id, kind string) []*linkNode, now time.Time) []gap {
	var out []gap
	tickets := near(n.ID, nodeTicket)
	if n.Status == string(core.PRMerged) && !x.links.read.IsZero() && x.links.read.After(n.Since) {
		for _, t := range tickets {
			if t.Mine && t.Stage != stageGone {
				out = append(out, gap{key: "merged:" + n.ID + ":" + t.ID, ticket: t.ID, url: n.URL,
					text:   fmt.Sprintf("%s merged, but its ticket %s is still %s", n.ID, t.ID, cmp.Or(t.Status, "open")),
					offers: []conversation.Item{toolItem("Move "+t.ID+" to Done", t.Label, "ticket_move", map[string]any{"key": t.ID, "to": "done"})}})
			}
		}
	}
	if !n.Asked.IsZero() && n.Status == string(core.PROpen) && now.Sub(n.Asked) > gapReviewFor && now.Sub(n.Seen) < 2*linkTickets {
		out = append(out, gap{key: "review:" + n.ID, url: n.URL,
			text:   fmt.Sprintf("your review of %s %s has waited %s", n.ID, n.Label, agoWords(now.Sub(n.Asked))),
			offers: []conversation.Item{toolItem("Review "+n.ID, n.Label, "review_pr", map[string]any{"pr": n.URL})}})
	}
	if n.Status == string(core.PROpen) && len(tickets) == 0 && n.Asked.IsZero() {
		for _, r := range near(n.ID, nodeRepo) {
			with := 0
			for _, sib := range near(r.ID, nodePR) {
				if sib.ID != n.ID && sib.Status == string(core.PROpen) && len(near(sib.ID, nodeTicket)) > 0 {
					with++
				}
			}
			if with >= 2 {
				out = append(out, gap{key: "noticket:" + n.ID, url: n.URL,
					text: fmt.Sprintf("%s names no ticket, while %d other open PRs in %s do", n.ID, with, r.Label)})
				break
			}
		}
	}
	return out
}

func staleTicket(n *linkNode, near func(id, kind string) []*linkNode, live func(string) bool, now time.Time) (gap, bool) {
	if !n.Mine || n.Stage != registry.TicketStarted || now.Sub(n.Since) < gapStale {
		return gap{}, false
	}
	for _, s := range near(n.ID, nodeSession) {
		if live(s.ID) {
			return gap{}, false
		}
	}
	for _, p := range near(n.ID, nodePR) {
		if p.Status == string(core.PROpen) {
			return gap{}, false
		}
	}
	return gap{key: "stale:" + n.ID, ticket: n.ID, url: n.URL,
		text: fmt.Sprintf("%s %s is in progress and yours, but has had no session or PR for %s", n.ID, n.Label, agoWords(now.Sub(n.Since))),
		offers: []conversation.Item{toolItem("Start on "+n.ID, n.Label, "new_session",
			map[string]any{"kind": "work", "prompt": n.ID + ": " + n.Label})}}, true
}

// sessionGaps are sessions whose work is pushed with no PR, and nothing has happened in them for a while.
func (x *Assistant) sessionGaps(st core.State, now time.Time) []gap {
	ships, ok := services.ShipsOf(x.h)
	if !ok {
		return nil
	}
	var out []gap
	for _, se := range st.Sessions {
		n := x.links.Nodes[string(se.ID)]
		if se.Archived || n == nil || needsYou(se.Status) || se.Status == core.StatusWorking || now.Sub(n.Since) < gapUnraised {
			continue
		}
		ps := ships.For(se)
		done := len(ps) > 0
		for _, p := range ps {
			if p.ReadOnly {
				continue
			}
			if p.PR != nil || !p.Pushed || p.Unpushed > 0 || len(p.Files) > 0 || p.Commits == 0 {
				done = false
			}
		}
		if done {
			out = append(out, gap{key: "unraised:" + string(se.ID),
				text:   fmt.Sprintf("%s has its work pushed, but no pull request", n.Label),
				offers: []conversation.Item{{Title: n.Label, Text: "open the session", Session: string(se.ID)}}})
		}
	}
	return out
}

// agoWords is a long while, roughly: "3 days", "26 hours".
func agoWords(d time.Duration) string {
	if d >= 48*time.Hour {
		return fmt.Sprintf("%d days", int(d.Hours()/24))
	}
	return fmt.Sprintf("%d hours", int(d.Hours()))
}
