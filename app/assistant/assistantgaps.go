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

// Gaps: what code spots over the links map that someone has likely forgotten, each said as a tip: a bubble written
// in code with what Ori can offer to do about it, with no turn and no thread. A gap isn't raised again for gapAgain,
// or ever once dismissed.

const (
	gapAgain    = 24 * time.Hour
	gapStale    = 48 * time.Hour   // a started ticket of the user's with nothing on it
	gapUnraised = 30 * time.Minute // a session's work pushed, no PR, nothing happening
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

// checkGaps brings the map up to date, lets go of the tips about gaps that have closed, and raises each gap found
// that's not been raised lately.
func (x *Assistant) checkGaps() {
	x.refreshLinks()
	gaps := x.findGaps()
	x.dropClosedTips(gaps)
	for _, g := range gaps {
		if x.links.Never[g.key] {
			continue
		}
		if _, ok := x.links.Raised[g.key]; ok {
			continue
		}
		now := x.h.Clock().Now()
		x.links.Raised[g.key], x.links.dirty = now, true
		x.add(moment{Kind: momentGap, Text: g.text, Ticket: g.ticket, URL: g.url, Notable: true, Seen: true, Key: g.key, Offers: g.offers})
		x.queueBubble(bubble{text: tipText(g.text), at: now, items: g.offers, gaps: []string{g.key}, prio: prioNews, tip: true})
	}
	x.saveLinks()
}

// dropClosedTips lets go of the queued tips whose gaps aren't among gaps any more: a ticket moved on since, say. One
// that's up goes down.
func (x *Assistant) dropClosedTips(gaps []gap) {
	open := func(key string) bool { return slices.ContainsFunc(gaps, func(g gap) bool { return g.key == key }) }
	closed := func(o bubble) bool { return o.tip && len(o.gaps) > 0 && !slices.ContainsFunc(o.gaps, open) }
	b := &x.bubbles
	if b.shown && len(b.queue) > 0 && closed(b.queue[0]) {
		b.shown = false
	}
	b.queue = slices.DeleteFunc(b.queue, closed)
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
			if t.Mine && t.Stage != stageGone && x.firstMerged(t.ID, near) == n.ID {
				out = append(out, gap{key: "merged:" + n.ID + ":" + t.ID, ticket: t.ID, url: n.URL,
					text:   fmt.Sprintf("%s merged, but its ticket %s is still %s", n.ID, t.ID, cmp.Or(t.Status, "open")),
					offers: []conversation.Item{toolItem("Move "+t.ID+" to Done", t.Label, "ticket_move", map[string]any{"key": t.ID, "to": "done"})}})
			}
		}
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

// firstMerged is the first, by id, of a ticket's merged pull requests: the one its gap is raised on, so a ticket of
// several is asked about once.
func (x *Assistant) firstMerged(ticket string, near func(id, kind string) []*linkNode) string {
	first := ""
	for _, p := range near(ticket, nodePR) {
		if p.Status == string(core.PRMerged) && (first == "" || p.ID < first) {
			first = p.ID
		}
	}
	return first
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

// tipText is a gap said as a tip: a sentence, stopped. Its first word is a name, so its case stays.
func tipText(s string) string {
	if s == "" || strings.HasSuffix(s, ".") {
		return s
	}
	return s + "."
}

// sessionGaps are sessions quiet a while whose next step is plain: their work pushed with no PR, their tasks done
// with work not yet pushed, or their PR approved and not merged.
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
		open := []conversation.Item{{Title: n.Label, Text: "open the session", Session: string(se.ID)}}
		own, done, loose := false, true, false
		for _, p := range ships.For(se) {
			if p.ReadOnly {
				continue
			}
			own = true
			if p.PR != nil || !p.Pushed || p.Unpushed > 0 || len(p.Files) > 0 || p.Commits == 0 {
				done = false
			}
			loose = loose || p.Unpushed > 0 || len(p.Files) > 0
			if g, ok := x.approvedGap(se, n, p, open); ok {
				out = append(out, g)
			}
		}
		switch {
		case own && done:
			out = append(out, gap{key: "unraised:" + string(se.ID), text: n.Label + " looks ready for a pull request: its work is pushed, and there's none yet",
				offers: open})
		case loose && tasksDone(se):
			out = append(out, gap{key: "unpushed:" + string(se.ID), text: n.Label + "'s tasks are all done, but its work isn't committed and pushed yet",
				offers: open})
		}
	}
	return out
}

func tasksDone(se core.SessionState) bool {
	return len(se.Tasks) > 0 && !slices.ContainsFunc(se.Tasks, func(t core.Task) bool { return t.Status != core.TaskCompleted })
}

// approvedGap is p's open PR approved, with no changes asked for since, and not merged.
func (x *Assistant) approvedGap(se core.SessionState, n *linkNode, p services.ProjectShip, open []conversation.Item) (gap, bool) {
	if !p.PR.Open() || p.PR.Draft || p.PR.URL == "" {
		return gap{}, false
	}
	approved := false
	for _, r := range services.ReviewVerdicts(x.h, se.ID, p.PR.URL) {
		switch {
		case r.State == registry.ReviewChanges:
			return gap{}, false
		case r.State == registry.ReviewApproved && !r.Behind:
			approved = true
		}
	}
	if !approved {
		return gap{}, false
	}
	return gap{key: "approved:" + p.PR.URL, url: p.PR.URL,
		text: fmt.Sprintf("%s's #%d is approved, and nobody's asked for changes: it can merge", n.Label, p.PR.Number), offers: open}, true
}

// agoWords is a long while, roughly: "3 days", "26 hours".
func agoWords(d time.Duration) string {
	if d >= 48*time.Hour {
		return fmt.Sprintf("%d days", int(d.Hours()/24))
	}
	return fmt.Sprintf("%d hours", int(d.Hours()))
}
