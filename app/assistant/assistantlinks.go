package assistant

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/internal/clock"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/services"
)

// The links map: which sessions, pull requests, tickets, repos and branches belong together. Code builds it from
// facts as they arrive (no agent), keeps it in StateDir/ori/links.json, and the gap checks and the links tool read it.

const (
	linkKeep     = 30 * 24 * time.Hour // an edge not seen for this long is dropped
	linkTickets  = 10 * time.Minute    // how often the trackers' tickets and review requests are read
	linkFirst    = time.Minute         // the first read after starting, once settings.toml has had its say
	linkMaxDepth = 2
)

const (
	nodeSession = "session"
	nodePR      = "pr"
	nodeTicket  = "ticket"
	nodeRepo    = "repo"
	nodeBranch  = "branch"
)

type linkNode struct {
	ID     string    `json:"id"`
	Kind   string    `json:"kind"`
	Label  string    `json:"label,omitempty"`
	Status string    `json:"status,omitempty"`
	URL    string    `json:"url,omitempty"`
	Stage  string    `json:"stage,omitempty"` // a ticket's: registry.TicketStarted…
	Mine   bool      `json:"mine,omitempty"`  // a ticket assigned to the user, a PR they wrote
	Asked  time.Time `json:"asked,omitzero"`  // a review requested of the user: when
	Since  time.Time `json:"since"`           // when Status last changed
	Seen   time.Time `json:"seen"`
}

type linkEdge struct {
	A      string    `json:"a"`
	B      string    `json:"b"`
	Source string    `json:"source"` // session, pr, tracker, files, agent
	Seen   time.Time `json:"seen"`
}

// linkMap is the map, on the loop.
type linkMap struct {
	Nodes  map[string]*linkNode `json:"nodes"`
	Edges  map[string]*linkEdge `json:"edges"`
	Raised map[string]time.Time `json:"raised,omitempty"` // gaps raised, by key: not again for gapAgain
	Never  map[string]bool      `json:"never,omitempty"`  // gaps dismissed for good
	loaded bool
	dirty  bool
	read   time.Time   // when the last read of the trackers that answered started
	timer  clock.Timer // the next read
}

// stageGone is a ticket of the user's the trackers no longer list as open: done, or someone else's.
const stageGone = "gone"

func (x *Assistant) linksFile() string {
	if x.StateDir == "" {
		return ""
	}
	return filepath.Join(x.StateDir, "ori", "links.json")
}

func (x *Assistant) loadLinks() {
	m := &x.links
	if m.loaded {
		return
	}
	m.loaded = true
	if f := x.linksFile(); f != "" {
		if b, err := os.ReadFile(f); err == nil {
			_ = json.Unmarshal(b, m)
		}
	}
	if m.Nodes == nil {
		m.Nodes = map[string]*linkNode{}
	}
	if m.Edges == nil {
		m.Edges = map[string]*linkEdge{}
	}
	if m.Raised == nil {
		m.Raised = map[string]time.Time{}
	}
	if m.Never == nil {
		m.Never = map[string]bool{}
	}
}

// saveLinks drops what's gone stale and writes the map, when it changed.
func (x *Assistant) saveLinks() {
	m := &x.links
	now := x.h.Clock().Now()
	for k, e := range m.Edges {
		if now.Sub(e.Seen) > linkKeep {
			delete(m.Edges, k)
			m.dirty = true
		}
	}
	for id, n := range m.Nodes {
		if now.Sub(n.Seen) > linkKeep {
			delete(m.Nodes, id)
			m.dirty = true
		}
	}
	for k, at := range m.Raised {
		if now.Sub(at) > gapAgain {
			delete(m.Raised, k)
		}
	}
	f := x.linksFile()
	if !m.dirty || f == "" {
		return
	}
	m.dirty = false
	if b, err := json.Marshal(m); err == nil {
		x.places.Write(f, b)
	}
}

// node puts a node in the map, or brings it up to date; zero fields keep what was known.
func (x *Assistant) node(n linkNode) *linkNode {
	m := &x.links
	now := x.h.Clock().Now()
	old, ok := m.Nodes[n.ID]
	if !ok {
		n.Since, n.Seen = now, now
		m.Nodes[n.ID], m.dirty = &n, true
		return &n
	}
	if n.Status != "" && n.Status != old.Status {
		old.Status, old.Since, m.dirty = n.Status, now, true
	}
	for _, f := range [][2]*string{{&old.Label, &n.Label}, {&old.URL, &n.URL}, {&old.Stage, &n.Stage}} {
		if *f[1] != "" && *f[1] != *f[0] {
			*f[0], m.dirty = *f[1], true
		}
	}
	if n.Mine && !old.Mine || !n.Asked.IsZero() && !n.Asked.Equal(old.Asked) {
		old.Mine, old.Asked, m.dirty = old.Mine || n.Mine, cmp.Or(n.Asked, old.Asked), true
	}
	old.Seen = now
	return old
}

// link joins a and b, both in the map.
func (x *Assistant) link(a, b, source string) {
	if a == b || a == "" || b == "" {
		return
	}
	if b < a {
		a, b = b, a
	}
	k := a + "|" + b + "|" + source
	m := &x.links
	if e, ok := m.Edges[k]; ok {
		e.Seen = x.h.Clock().Now()
		return
	}
	m.Edges[k], m.dirty = &linkEdge{A: a, B: b, Source: source, Seen: x.h.Clock().Now()}, true
}

var prURL = regexp.MustCompile(`^https?://[^/]+/([^/]+/[^/]+)/(?:pull|pulls|merge_requests)/(\d+)`)

// prID is a pull request's id in the map: owner/name#N, else its URL.
func prID(url string) string {
	if m := prURL.FindStringSubmatch(url); m != nil {
		return m[1] + "#" + m[2]
	}
	return url
}

func repoID(name string) string { return "repo:" + name }

// linkTicket puts a ticket key in the map, as seen in source's text.
func (x *Assistant) linkTicket(from, key, source string) {
	if key = strings.ToUpper(strings.TrimSpace(key)); key == "" {
		return
	}
	x.node(linkNode{ID: key, Kind: nodeTicket})
	x.link(from, key, source)
}

// linkPR puts a pull request in the map, joined to its repo and the tickets it names.
func (x *Assistant) linkPR(repo string, pr registry.PR) string {
	id := prID(pr.URL)
	x.node(linkNode{ID: id, Kind: nodePR, Label: fmt.Sprintf("#%d %s", pr.Number, clipLine(pr.Title, 80)), URL: pr.URL, Status: string(pr.Ended())})
	if repo != "" {
		x.link(id, repoID(repo), nodePR)
	}
	for _, k := range registry.TicketKeysIn(pr.Branch + " " + pr.Title + " " + pr.Body) {
		x.linkTicket(id, k, nodePR)
	}
	return id
}

// refreshLinks reads what the state and Ship know into the map: each session, its ticket, projects, branches and
// pull requests, and the live sessions changing the same files in one repo.
func (x *Assistant) refreshLinks() {
	x.loadLinks()
	ships, _ := services.ShipsOf(x.h)
	files := map[string]map[string][]string{} // repo → file → live sessions changing it
	for _, se := range x.h.State().Sessions {
		if se.Archived {
			continue
		}
		id := string(se.ID)
		x.node(linkNode{ID: id, Kind: nodeSession, Label: kit.Label(se), Status: string(se.Status)})
		x.linkTicket(id, se.Ticket, nodeSession)
		for _, p := range se.Projects {
			x.node(linkNode{ID: repoID(p.Name), Kind: nodeRepo, Label: p.Name})
			x.link(id, repoID(p.Name), nodeSession)
			if p.Branch != "" && !p.Detached {
				b := "branch:" + p.Name + "/" + p.Branch
				x.node(linkNode{ID: b, Kind: nodeBranch, Label: p.Branch})
				x.link(id, b, nodeSession)
				x.link(b, repoID(p.Name), nodeSession)
				for _, k := range registry.TicketKeysIn(p.Branch) {
					x.linkTicket(b, k, nodeSession)
				}
			}
		}
		if ships == nil {
			continue
		}
		for _, ps := range ships.For(se) {
			if ps.PR != nil && ps.PR.URL != "" {
				x.link(id, x.linkPR(ps.Project, *ps.PR), nodeSession)
			}
			for _, f := range ps.Files {
				if files[ps.Project] == nil {
					files[ps.Project] = map[string][]string{}
				}
				files[ps.Project][f] = append(files[ps.Project][f], id)
			}
		}
	}
	for _, byFile := range files {
		for _, ids := range byFile {
			for i := range ids {
				for _, b := range ids[i+1:] {
					x.link(ids[i], b, "files")
				}
			}
		}
	}
}

// linkElsewhere is what the trackers and code hosts say, read off the loop: the user's tickets and the reviews asked
// of them.
type linkElsewhere struct {
	tickets     []registry.Ticket
	asked       []registry.ReviewRequest
	reviewsRead bool      // every review source answered
	read        bool      // the trackers answered
	at          time.Time // when the read started
}

func (x *Assistant) readElsewhere(ctx context.Context) linkElsewhere {
	out := linkElsewhere{at: x.h.Clock().Now()}
	for _, t := range registry.TicketTrackers(x.h) {
		if t.Assigned == nil {
			continue
		}
		if ts, err := registry.AssignedTickets(ctx, t); err == nil {
			out.tickets, out.read = append(out.tickets, ts...), true
		}
	}
	out.asked, out.reviewsRead = services.WaitingReviews(ctx, x.h)
	return out
}

// takeElsewhere puts what readElsewhere found in the map, on the loop.
func (x *Assistant) takeElsewhere(e linkElsewhere) {
	x.loadLinks()
	for _, t := range e.tickets {
		key := strings.ToUpper(t.Key)
		x.node(linkNode{ID: key, Kind: nodeTicket, Label: clipLine(t.Title, 80), URL: t.URL, Status: t.State,
			Stage: cmp.Or(t.Stage, registry.TicketTodo), Mine: true})
		for _, b := range t.BlockedBy {
			x.linkTicket(key, b, "tracker")
		}
		if t.PR != nil && t.PR.URL != "" {
			x.node(linkNode{ID: prID(t.PR.URL), Kind: nodePR, URL: t.PR.URL})
			x.link(key, prID(t.PR.URL), "tracker")
		}
	}
	if e.read {
		x.links.read = e.at
		// An open ticket of the user's no longer listed has moved on: done, or to someone else.
		for _, n := range x.links.Nodes {
			if n.Kind == nodeTicket && n.Mine && n.Stage != stageGone &&
				!slices.ContainsFunc(e.tickets, func(t registry.Ticket) bool { return strings.EqualFold(t.Key, n.ID) }) {
				n.Stage, n.Mine, x.links.dirty = stageGone, false, true
			}
		}
	}
	for _, r := range e.asked {
		id := prID(r.URL)
		x.node(linkNode{ID: id, Kind: nodePR, Label: fmt.Sprintf("#%d %s", r.Number, clipLine(r.Title, 80)), URL: r.URL,
			Status: string(core.PROpen), Asked: cmp.Or(r.Asked, r.Opened)})
		if r.Repo != "" {
			name := r.Repo[strings.LastIndex(r.Repo, "/")+1:]
			x.node(linkNode{ID: repoID(name), Kind: nodeRepo, Label: name})
			x.link(id, repoID(name), nodePR)
		}
	}
	x.checkGaps()
	x.prepReviews(e.asked)
	x.nudgeReviews(e.asked, e.reviewsRead)
}

// pollElsewhere reads the trackers and code hosts now and every linkTickets after, while remarks are on: what it
// finds only matters for the gaps they raise. Called again as they're turned on or off.
func (x *Assistant) pollElsewhere() { x.pollElsewhereIn(0) }

// pollElsewhereIn is pollElsewhere, its first read d from now.
func (x *Assistant) pollElsewhereIn(d time.Duration) {
	if x.links.timer != nil {
		x.links.timer.Stop()
		x.links.timer = nil
	}
	if !x.remarking() || x.work.Ctx().Err() != nil {
		return
	}
	if d > 0 {
		x.links.timer = x.h.Clock().AfterFunc(d, func() { x.h.Do(x.pollElsewhere) })
		return
	}
	x.work.Go(func(ctx context.Context) {
		e := x.readElsewhere(ctx)
		x.h.Do(func() { x.takeElsewhere(e) })
	})
	x.links.timer = x.h.Clock().AfterFunc(linkTickets, func() { x.h.Do(x.pollElsewhere) })
}

// resolveLink is the node an id the agent gave names: a session, owner/name#N or a PR's URL, a ticket, a repo.
func (x *Assistant) resolveLink(id string) (*linkNode, bool) {
	id = strings.TrimSpace(id)
	for _, k := range []string{id, prID(id), strings.ToUpper(id), repoID(id)} {
		if n, ok := x.links.Nodes[k]; ok {
			return n, true
		}
	}
	return nil, false
}

// neighbours are the nodes within depth steps of id, nearest first, each with how it's reached.
func (x *Assistant) neighbours(id string, depth int) []linkSeen {
	adj := map[string][]*linkEdge{}
	for _, e := range x.links.Edges {
		adj[e.A], adj[e.B] = append(adj[e.A], e), append(adj[e.B], e)
	}
	seen := map[string]bool{id: true}
	var out []linkSeen
	frontier := []string{id}
	for d := 1; d <= depth; d++ {
		var next []string
		for _, from := range frontier {
			for _, e := range adj[from] {
				to := e.A
				if to == from {
					to = e.B
				}
				n, ok := x.links.Nodes[to]
				if seen[to] || !ok {
					continue
				}
				seen[to] = true
				next = append(next, to)
				out = append(out, linkSeen{linkNode: *n, Steps: d, Via: from, By: e.Source})
			}
		}
		slices.Sort(next)
		frontier = next
	}
	slices.SortStableFunc(out, func(a, b linkSeen) int { return cmp.Or(cmp.Compare(a.Steps, b.Steps), strings.Compare(a.ID, b.ID)) })
	return out
}

// linkSeen is a neighbour as the links tool gives it.
type linkSeen struct {
	linkNode
	Steps int    `json:"steps"`
	Via   string `json:"via"`
	By    string `json:"by"` // what joins it: session, pr, tracker, files, agent
}

func (x *Assistant) linkTools() []registry.AgentTool {
	return []registry.AgentTool{{Name: "links", ReadOnly: true, Reads: "links", Params: map[string]string{"id": "string"}, Run: x.toolLinks,
		Desc: "What belongs with a session, pull request (owner/name#N or URL), ticket (ENG-212) or repo, two steps out: its sessions, PRs, tickets, repos and branches, each with its status and what joins them. Use it to connect a moment to the wider work: the plan or ticket a merge moves on, a PR's siblings, what else touches a repo."}}
}

func (x *Assistant) toolLinks(ctx registry.Ctx, p registry.Args) (any, error) {
	type answer struct {
		Node       linkNode   `json:"node"`
		Neighbours []linkSeen `json:"neighbours"`
	}
	var out answer
	err := kit.OnLoop(ctx, x.h, func() {
		x.refreshLinks()
		n, ok := x.resolveLink(p.Trimmed("id"))
		if !ok {
			return
		}
		out = answer{Node: *n, Neighbours: x.neighbours(n.ID, linkMaxDepth)}
	})
	if err != nil {
		return nil, err
	}
	if out.Node.ID == "" {
		return nil, fmt.Errorf("nothing known as %q: give a session's id, owner/name#N, a ticket's key or a repo's name", p.Trimmed("id"))
	}
	if out.Neighbours == nil {
		out.Neighbours = []linkSeen{}
	}
	return out, nil
}
