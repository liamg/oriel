package agentui

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/services"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/theme"
)

// replyItems are the requests the agent has answered, from every session, waiting on you to read its reply. Each says
// who asked what, what the agent answered, and in which session and where; it opens its request, or resolves it from
// the queue. A question asked in a thread is its ask's item, not one of these.
func (x *Requests) replyItems() []uireg.NeedsItem {
	var out []uireg.NeedsItem
	for _, se := range x.h.State().Sessions {
		agent := services.ProviderTitle(x.h, se.Agent.Provider)
		for _, t := range se.Threads {
			if kit.GroupOf(t) != kit.GroupNeedsYou || slices.ContainsFunc(se.Asks, func(a core.Ask) bool { return a.InThread() && a.Thread == t.ID }) {
				continue
			}
			id, tid := se.ID, t.ID
			reply, _ := t.Last()
			out = append(out, uireg.NeedsItem{ID: string(se.ID) + "/" + string(t.ID), Type: "reply", Group: uireg.GroupAgents, Mine: true,
				Session: string(se.ID), Icon: "requests", Tone: theme.StatusNeedsYou.Name(), Title: t.Heading(),
				Sub:    kit.JoinParts(askedBy(t, agent)+" asked", agent+" answered", kit.Label(se), replyPlace(t)),
				Detail: agent + ": " + core.Summary(reply.Body), Created: t.Updated,
				Actions: []uireg.NeedsAction{{Label: "Open", Primary: true, Run: func() { openThread(x.h, id, tid) }},
					{Label: "Resolve", Command: "request.resolve", Args: registry.Args{"id": string(id), "thread": string(tid)}}},
				Go: func() { openThread(x.h, id, tid) }})
		}
	}
	return out
}

// askedBy is who started thread t: you, a reviewer on the code host by name, or the agent.
func askedBy(t core.Thread, agent string) string {
	if len(t.Comments) == 0 {
		return "you"
	}
	switch c := t.Comments[0]; c.Author {
	case core.AuthorHost:
		return cmp.Or(c.Name, "a reviewer")
	case core.AuthorAgent:
		return agent
	}
	return "you"
}

// replyPlace is where thread t is about: its repo's file and line, or the whole change.
func replyPlace(t core.Thread) string {
	if t.Anchor == nil {
		return "whole change"
	}
	at := fmt.Sprintf("%s:%d", filepath.Base(t.Anchor.File), t.Anchor.Line)
	if t.Anchor.Project == "" {
		return at
	}
	return t.Anchor.Project + "/" + at
}
