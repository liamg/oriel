package assistant

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/conversation"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
)

// The watcher turns what happens across the sessions into moments: the face reacts to each, and a notable one may
// start a remark.

type momentKind string

const (
	momentNeedsYou  momentKind = "needs you"
	momentMerged    momentKind = "merged"
	momentCIFailed  momentKind = "ci failed"
	momentPlanDone  momentKind = "plan done"
	momentYouSaid   momentKind = "you said"
	momentAgentSaid momentKind = "agent said"
	momentNotified  momentKind = "notified"
	momentAgentTold momentKind = "agent told"
	momentGap       momentKind = "gap"
	momentUsage     momentKind = "usage"
)

// maxMoments is how many moments the watcher keeps.
const maxMoments = 200

// moment is something that happened, as the face and the remarks see it.
type moment struct {
	Seq     int                 `json:"-"`
	Kind    momentKind          `json:"kind"`
	Session string              `json:"session,omitempty"`
	Name    string              `json:"name,omitempty"` // the session's
	Text    string              `json:"text"`
	URL     string              `json:"url,omitempty"`
	Ticket  string              `json:"ticket,omitempty"`
	At      time.Time           `json:"at"`
	Notable bool                `json:"notable,omitempty"`
	Urgent  bool                `json:"-"`
	Key     string              `json:"-"`                // what it's about, for joining a topic: a session, PR or ticket
	Offers  []conversation.Item `json:"offers,omitempty"` // a gap's: what Ori can do about it
}

// watcher is the assistant's view of what's going on, kept on the loop; moments is read off it under Assistant.mu.
type watcher struct {
	moments []moment
	seq     int
	status  map[core.SessionID]core.Status
	said    map[string]bool // transcript items and comments seen
	planned map[core.SessionID]bool
	started map[core.SessionID]bool // plans whose Start work was seen
	usage   map[string]float64      // the highest mark raised in each plan window, by usageKey
	seen    int                     // the last moment shown in the window
}

func (x *Assistant) watch() {
	x.catch.seen = map[core.SessionID]time.Time{}
	x.watcher = watcher{status: map[core.SessionID]core.Status{}, said: map[string]bool{}, planned: map[core.SessionID]bool{},
		started: map[core.SessionID]bool{}}
	for _, se := range x.h.State().Sessions {
		x.watcher.status[se.ID] = se.Status
		x.watcher.started[se.ID] = se.Started && se.StartWork
		x.markSaid(se)
		x.catch.seen[se.ID] = x.h.Clock().Now()
	}
	x.catch.focus = x.h.State().Focus
	x.Add(x.h.Subscribe(core.Filter{}, func(ev core.Event) { x.h.Do(func() { x.observe(ev) }) }))
	x.Add(registry.On(x.h, registry.Hook{Kind: registry.Observe, Label: "tells Ori a pull request merged"},
		func(_ registry.Ctx, ev *prui.PrMerged) (registry.Verdict, error) {
			x.loadLinks()
			id := x.linkPR(ev.Project, registry.PR{Number: ev.Number, Title: ev.Title, URL: ev.URL, State: core.PRClosed, Merged: true})
			x.link(ev.Session, id, nodeSession)
			x.linkTicket(id, ev.Ticket, nodePR)
			x.add(moment{Kind: momentMerged, Session: ev.Session, Text: prText(ev.Project, ev.Number, ev.Title) + " merged",
				URL: ev.URL, Ticket: ev.Ticket, Notable: true, Key: ev.URL})
			return registry.Verdict{}, nil
		}))
	x.Add(registry.On(x.h, registry.Hook{Kind: registry.Observe, Label: "tells Ori a pull request's checks failed"},
		func(_ registry.Ctx, ev *prui.PrChecksFailed) (registry.Verdict, error) {
			text := prText(ev.Project, ev.Number, ev.Title) + ": checks failed"
			if len(ev.Failing) > 0 {
				text += " (" + strings.Join(ev.Failing, ", ") + ")"
			}
			x.add(moment{Kind: momentCIFailed, Session: ev.Session, Text: text, URL: ev.URL, Ticket: ev.Ticket, Notable: true, Urgent: true, Key: ev.URL})
			return registry.Verdict{}, nil
		}))
}

func prText(project string, n int, title string) string {
	return strings.TrimSpace(fmt.Sprintf("%s#%d %s", project, n, clipLine(title, 80)))
}

// markSaid marks what a session has said already as seen, so only what comes next is a moment.
func (x *Assistant) markSaid(se core.SessionState) {
	for _, it := range se.Transcript {
		x.watcher.said[string(se.ID)+"/"+it.ID] = true
	}
	for _, t := range se.Threads {
		for _, c := range t.Comments {
			x.watcher.said[string(se.ID)+"/"+c.ID] = true
		}
	}
}

// observe turns an event into moments.
func (x *Assistant) observe(ev core.Event) {
	if u, ok := ev.(core.UsageSampled); ok {
		x.watchUsage(u.Usage)
	}
	x.watchStuck(ev)
	st := x.h.State()
	x.watchFocus(st)
	se, _ := st.Session(ev.Scope())
	name := ""
	if se != nil {
		name = kit.Label(se.Snapshot())
	}
	for _, s := range st.Sessions {
		if s.Started && s.StartWork && !x.watcher.started[s.ID] {
			x.watcher.started[s.ID] = true
			x.clashSoon(s.ID)
		}
		if s.Status != x.watcher.status[s.ID] || s.ID == ev.Scope() {
			x.statusMoment(s, kit.Label(s))
		}
	}
	if gapsOn(ev) {
		defer x.checkGaps()
	}
	switch e := ev.(type) {
	case core.SessionSynced:
		x.markSaid(e.Session)
	case core.TranscriptAppended:
		for _, it := range e.Items {
			key := string(e.Session) + "/" + it.ID
			if it.Partial || it.Agent != "" || x.watcher.said[key] || strings.TrimSpace(it.Text) == "" {
				continue
			}
			switch it.Kind {
			case core.ItemUser:
				x.watcher.said[key] = true
				x.add(moment{Kind: momentYouSaid, Session: string(e.Session), Name: name, Text: clipLine(it.Text, 200), Key: string(e.Session)})
			case core.ItemAssistant:
				x.watcher.said[key] = true
				x.add(moment{Kind: momentAgentSaid, Session: string(e.Session), Name: name, Text: clipLine(it.Text, 200), Key: string(e.Session)})
			}
		}
	case core.ThreadUpdated:
		for _, c := range e.Thread.Comments {
			key := string(e.Session) + "/" + c.ID
			if x.watcher.said[key] || c.Progress {
				continue
			}
			x.watcher.said[key] = true
			kind := momentAgentSaid
			if c.Author == core.AuthorYou {
				kind = momentYouSaid
			}
			where := ""
			if se != nil {
				where = threadOf(se.Snapshot(), e.Thread).Where + ": "
			}
			x.add(moment{Kind: kind, Session: string(e.Session), Name: name, Text: where + clipLine(c.Body, 200), Key: string(e.Session)})
		}
	case core.Notified:
		if e.Source == "assistant" || e.AutoClear {
			return
		}
		notable := e.Severity == core.SevQuestion || e.Severity == core.SevError
		x.add(moment{Kind: momentNotified, Session: string(e.Session), Name: name, Text: strings.TrimSpace(kit.JoinParts(e.Title, clipLine(e.Text, 200))),
			Notable: notable, Urgent: notable, Key: cmp.Or(string(e.Session), e.ID)})
	}
}

// statusMoment is a moment when a session comes to need you, and checks whether its plan is done.
func (x *Assistant) statusMoment(se core.SessionState, name string) {
	was, ok := x.watcher.status[se.ID]
	x.watcher.status[se.ID] = se.Status
	if needsYou(se.Status) && (!ok || !needsYou(was)) {
		x.add(moment{Kind: momentNeedsYou, Session: string(se.ID), Name: name, Text: name + " needs you: " +
			cmp.Or(kit.StatusDetail(se, x.h.Clock().Now()), string(se.Status)), Notable: true, Urgent: true, Key: string(se.ID)})
	}
	x.planDone(se)
}

func needsYou(s core.Status) bool { return s == core.StatusNeedsYou || s == core.StatusPermission }

// planDone is a moment once a plan session's work is finished: every task done, and the agent quiet.
func (x *Assistant) planDone(se core.SessionState) {
	if !se.StartWork || !se.Started || x.watcher.planned[se.ID] || len(se.Tasks) == 0 || se.Status == core.StatusWorking {
		return
	}
	if slices.ContainsFunc(se.Tasks, func(t core.Task) bool { return t.Status != core.TaskCompleted }) {
		return
	}
	x.watcher.planned[se.ID] = true
	x.add(moment{Kind: momentPlanDone, Session: string(se.ID), Name: kit.Label(se), Text: kit.Label(se) + "'s plan is done: every task finished",
		Notable: true, Key: string(se.ID)})
}

// add keeps a moment, and lets the face and the remarks know.
func (x *Assistant) add(m moment) {
	m.At = x.h.Clock().Now()
	x.mu.Lock()
	x.watcher.seq++
	m.Seq = x.watcher.seq
	x.watcher.moments = append(x.watcher.moments, m)
	if over := len(x.watcher.moments) - maxMoments; over > 0 {
		x.watcher.moments = slices.Delete(x.watcher.moments, 0, over)
	}
	x.mu.Unlock()
	x.react(m)
	if m.Notable {
		x.noteworthy(m)
	}
	x.h.Redraw()
}

// momentsSince are the moments after since, oldest first.
func (x *Assistant) momentsSince(since time.Time) []moment {
	x.mu.Lock()
	defer x.mu.Unlock()
	var out []moment
	for _, m := range x.watcher.moments {
		if m.At.After(since) {
			out = append(out, m)
		}
	}
	return out
}

// newMoments is how many moments came since the window last showed, not counting what you said.
func (x *Assistant) newMoments() int {
	x.mu.Lock()
	defer x.mu.Unlock()
	n := 0
	for _, m := range x.watcher.moments {
		if m.Seq > x.watcher.seen && m.Kind != momentYouSaid {
			n++
		}
	}
	return n
}

// seeMoments marks every moment so far as seen.
func (x *Assistant) seeMoments() {
	x.mu.Lock()
	x.watcher.seen = x.watcher.seq
	x.mu.Unlock()
}

// gapsOn says an event may open or close a gap: a session's status or sync.
func gapsOn(ev core.Event) bool {
	switch ev.(type) {
	case core.SessionStatusChanged, core.SessionSynced:
		return true
	}
	return false
}
