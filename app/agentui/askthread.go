package agentui

import (
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// A question is asked in a thread: it's drawn at the foot of that thread's card wherever threads are drawn (between
// the editor's and the diff's lines, in Requests), and the queue takes you there rather than drawing it over the
// window.

// questionFoot draws the questions waiting in a thread under its comments: each as its card, with its options and a
// field for an answer of your own.
func (x *Console) questionFoot(c *ui.Ctx, session, thread string, _ uireg.ThreadWhere, _ float32) {
	ref, ok := x.h.Session(core.SessionID(session))
	if !ok {
		return
	}
	se := ref.Snapshot()
	for _, a := range se.Asks {
		if a.InThread() && string(a.Thread) == thread {
			c.Box("question."+a.ID, ui.Style{W: ui.Flex(1)}, func(c *ui.Ctx) { x.askCard(c, "card", se, a, uireg.ItemPlace{}, false) })
		}
	}
}

// asksIn says a question waits in thread tid: its card shows, resolved or not, until it's answered.
func asksIn(se core.SessionState, tid core.ThreadID) bool {
	for _, a := range se.Asks {
		if a.InThread() && a.Thread == tid {
			return true
		}
	}
	return false
}

// openThread shows thread tid of session id in Requests, bringing the session to the front first.
func (x *Console) openThread(id core.SessionID, tid core.ThreadID) { openThread(x.h, id, tid) }

// openThread brings request tid to the front, in its session id.
func openThread(h plugin.Host, id core.SessionID, tid core.ThreadID) {
	open := registry.Args{"thread": string(tid)}
	if h.State().Focus == id {
		kit.RunOrNotify(h, "agentui", "request.open", open)
		return
	}
	kit.RunOrNotify(h, "agentui", "session.open", registry.Args{"id": string(id), "then": kit.Then(kit.Call{Command: "request.open", Args: open})})
}

// askedChip marks a comment that's an answered question: the agent's question, or your answer to it.
func askedChip(c *ui.Ctx, cm core.Comment) {
	if !cm.Asked {
		return
	}
	label := "answered"
	if cm.Author == core.AuthorAgent {
		label = "question"
	}
	widget.Chip(c, "asked", label, c.Theme().C(theme.FgMuted), "agent/asks#question")
}
