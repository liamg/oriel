package assistant

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/sessionkit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/host/hostapi"
	"github.com/liamg/oriel/registry"
)

// Ori and the session agents: Ori asks one a side question, which a fork answers with the work going on, or steers it
// with a comment, after a card; an agent tells Ori what it should know with ori_tell. Ori never answers a session's
// asks for the user.

const oriName = "Ori"

func (x *Assistant) agentTools() []registry.AgentTool {
	return []registry.AgentTool{
		{Name: "ask_session", ReadOnly: true, Reads: "conversations", Params: map[string]string{"session": "string", "question": "string"}, Run: x.toolAskSession,
			Desc: "Ask a session's agent a side question: a fork of it answers from its context, with no tools, and its work isn't interrupted. Use it for what only the agent knows (why it chose something, what's left, what it's stuck on). session is an id or name from sessions."},
		{Name: "comment_session", Params: map[string]string{"session": "string", "text": "string", "file": "string?", "line": "number?"},
			Confirm: x.confirmComment, Run: x.toolComment,
			Desc: "Steer a session's agent: post a comment on its thread (or on a file's line), from you on the user's behalf; the agent handles it like any comment. Asks the user first with the exact text. Never use it to answer a session's asks or permissions."},
	}
}

// tellTool is the session agents' ori_tell.
func (x *Assistant) tellTool() registry.AgentTool {
	return registry.AgentTool{Name: "ori_tell", Params: map[string]string{"text": "string", "about": "string?"}, Run: x.toolTell,
		Desc: "Tell Ori, Oriel's assistant that watches every session, something worth knowing beyond this session: that you're blocked on something outside it (another team, a PR, a ticket), a dependency on other work, or the plan changing. about is the ids it concerns, comma separated (ENG-212, acme/api#4410). Fire and forget: Ori doesn't answer."}
}

func (x *Assistant) toolAskSession(ctx registry.Ctx, p registry.Args) (any, error) {
	q := p.Trimmed("question")
	if q == "" {
		return nil, errors.New("ask something")
	}
	var se core.SessionState
	var err error
	if err := kit.OnLoop(ctx, x.h, func() { se, err = x.session(p.Trimmed("session")) }); err != nil {
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	c, err := sessionkit.SessionCalls(x.h)
	if err != nil {
		return nil, err
	}
	out, err := c.Fork(ctx, hostapi.ForkReq{Session: se.ID, Prompt: "Oriel's assistant, Ori, asks on the user's behalf: " + q})
	if err != nil {
		return nil, fmt.Errorf("%s's agent couldn't answer: %w", kit.Label(se), err)
	}
	return out, nil
}

// commentOf is the comment comment_session would post.
func (x *Assistant) commentOf(p registry.Args) (core.SessionState, hostapi.CommentReq, error) {
	text := p.Trimmed("text")
	if text == "" {
		return core.SessionState{}, hostapi.CommentReq{}, errors.New("the comment is empty")
	}
	se, err := x.session(p.Trimmed("session"))
	if err != nil {
		return se, hostapi.CommentReq{}, err
	}
	r := hostapi.CommentReq{Session: se.ID, Body: text, By: oriName}
	if f := p.Trimmed("file"); f != "" {
		r.Anchor = &core.Anchor{File: f, Line: max(1, p.Int("line"))}
		if len(se.Projects) > 1 {
			r.Anchor.Project = se.Projects[0].Name
		}
	}
	return se, r, nil
}

func (x *Assistant) confirmComment(ctx registry.Ctx, p registry.Args) (registry.Confirmation, error) {
	var se core.SessionState
	var r hostapi.CommentReq
	var err error
	if err := kit.OnLoop(ctx, x.h, func() { se, r, err = x.commentOf(p) }); err != nil {
		return registry.Confirmation{}, err
	}
	if err != nil {
		return registry.Confirmation{}, err
	}
	where := "the whole change"
	if r.Anchor != nil {
		where = fmt.Sprintf("%s:%d", r.Anchor.File, r.Anchor.Line)
	}
	return registry.Confirmation{Title: "Comment on a session", Lead: "The assistant wants to post this to the session's agent, from you:",
		Rows:  []registry.ConfirmRow{{Key: "session", Value: kit.Label(se)}, {Key: "on", Value: where}},
		Block: &registry.ConfirmBlock{Label: "The comment", Text: r.Body}, Line: "comment on " + kit.Label(se)}, nil
}

func (x *Assistant) toolComment(ctx registry.Ctx, p registry.Args) (any, error) {
	var se core.SessionState
	var r hostapi.CommentReq
	var err error
	if err := kit.OnLoop(ctx, x.h, func() { se, r, err = x.commentOf(p) }); err != nil {
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	c, err := sessionkit.SessionCalls(x.h)
	if err != nil {
		return nil, err
	}
	tid, err := c.Comment(ctx, r)
	if err != nil {
		return nil, err
	}
	line := "commented on " + kit.Label(se)
	return registry.Acted{Result: "posted; the agent has it as a comment", Line: line, Undo: func(ctx registry.Ctx) error {
		var delivered bool
		if err := kit.OnLoop(ctx, x.h, func() { delivered = x.delivered(se.ID, tid) }); err != nil {
			return err
		}
		if delivered {
			return errors.New("the agent has it already")
		}
		return c.SetThread(hostapi.ThreadReq{Session: se.ID, Thread: tid, Status: core.ThreadDismissed})
	}}, nil
}

// delivered says the agent has been given the thread's comments.
func (x *Assistant) delivered(id core.SessionID, tid core.ThreadID) bool {
	se, ok := x.h.State().Session(id)
	if !ok {
		return false
	}
	i := slices.IndexFunc(se.Snapshot().Threads, func(t core.Thread) bool { return t.ID == tid })
	return i >= 0 && len(se.Snapshot().Threads[i].Undelivered()) == 0
}

func (x *Assistant) toolTell(ctx registry.Ctx, p registry.Args) (any, error) {
	text := p.Trimmed("text")
	if text == "" {
		return nil, errors.New("tell Ori something")
	}
	id := registry.SessionOf(ctx)
	err := kit.OnLoop(ctx, x.h, func() {
		name := id
		if se, ok := x.h.State().Session(core.SessionID(id)); ok {
			name = kit.Label(se.Snapshot())
		}
		x.loadLinks()
		var about []string
		for _, a := range strings.Split(p.Trimmed("about"), ",") {
			if a = strings.TrimSpace(a); a != "" {
				about = append(about, a)
			}
		}
		about = append(about, registry.TicketKeysIn(text)...)
		for _, a := range about {
			x.link(id, x.tellNode(a), "agent")
		}
		x.saveLinks()
		blocked := strings.Contains(strings.ToLower(text), "blocked")
		x.add(moment{Kind: momentAgentTold, Session: id, Name: name, Text: clipLine(text, 300), Notable: blocked, Key: id})
	})
	if err != nil {
		return nil, err
	}
	return "Ori has it.", nil
}

// tellNode is the node an id an agent named stands for, put in the map if it's new: a PR, else a ticket.
func (x *Assistant) tellNode(ref string) string {
	if n, ok := x.resolveLink(ref); ok {
		return n.ID
	}
	if id := prID(ref); strings.Contains(id, "#") {
		return x.node(linkNode{ID: id, Kind: nodePR}).ID
	}
	return x.node(linkNode{ID: strings.ToUpper(ref), Kind: nodeTicket}).ID
}
