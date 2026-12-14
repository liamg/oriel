package agentrun

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/host/hostapi"
	"github.com/liamg/oriel/host/hostcore"
)

// askUser opens an ask and waits for the user's answer, or for ctx.
func (h *session) askUser(ctx context.Context, ask core.Ask) (hostapi.AnswerReq, bool) {
	if ask.ID == "" {
		ask.ID = hostcore.NewID(6)
	}
	ask.Created = h.r.env.Now().UTC()
	ch := make(chan hostapi.AnswerReq, 1)
	h.mu.Lock()
	if h.withdrawn[ask.ID] {
		delete(h.withdrawn, ask.ID)
		h.mu.Unlock()
		return hostapi.AnswerReq{}, false
	}
	h.waiting[ask.ID] = ch
	h.mu.Unlock()
	if err := h.r.st.Emit(core.AskOpened{Session: h.id, Ask: ask}); err != nil {
		return hostapi.AnswerReq{}, false
	}
	hostcore.Restatus(h.r.st, h.id)
	defer hostcore.Restatus(h.r.st, h.id)
	select {
	case a, ok := <-ch:
		return a, ok
	case <-ctx.Done():
		h.mu.Lock()
		delete(h.waiting, ask.ID)
		h.mu.Unlock()
		_ = h.r.st.Emit(core.AskClosed{Session: h.id, ID: ask.ID, Decision: "gone"})
		return hostapi.AnswerReq{}, false
	}
}

// answer is the user's answer to an ask. The ask closes before the asker wakes, so the status it derives no longer counts it.
func (h *session) answer(r hostapi.AnswerReq) error {
	h.mu.Lock()
	ch, ok := h.waiting[r.Ask]
	delete(h.waiting, r.Ask)
	h.mu.Unlock()
	if !ok {
		return fmt.Errorf("nothing is asking %q", r.Ask)
	}
	_ = h.r.st.Emit(core.AskClosed{Session: h.id, ID: r.Ask, Decision: string(r.Decision), Note: r.Note})
	ch <- r
	return nil
}

// withdraw takes down an ask the agent gave up on: an answer would reach nothing. One not yet open never opens.
func (h *session) withdraw(id string) {
	h.mu.Lock()
	ch, ok := h.waiting[id]
	delete(h.waiting, id)
	if !ok {
		if h.withdrawn == nil {
			h.withdrawn = map[string]bool{}
		}
		h.withdrawn[id] = true
	}
	h.mu.Unlock()
	if ok {
		_ = h.r.st.Emit(core.AskClosed{Session: h.id, ID: id, Decision: "gone"})
		close(ch)
	}
}

// permission is layer 1 asking: the session's rules and the app's policy hooks answer first (layer 2), and the
// user only when neither does.
func (h *session) permission(sess agent.Session, p agent.Permission) {
	ask := core.Ask{ID: p.ID, Kind: core.AskPermission, Tool: p.Tool, Summary: p.Summary, Input: string(p.Input), Rule: p.Rule, Diff: p.Diff}
	if ask.Rule == "" {
		ask.Rule = RuleFor(p.Tool, p.Input)
	}
	if v, ok := h.r.policy(h.id, ask); ok {
		_ = sess.Answer(h.ctx, p.ID, agent.Decision{Allow: v.Decision == hostapi.DecisionAllow, Note: v.Note})
		h.appendItem(core.Item{ID: hostcore.NewID(6), Kind: core.ItemSystem, Time: h.r.env.Now().UTC(),
			Text: fmt.Sprintf("%s %s by %s", p.Tool, map[bool]string{true: "allowed", false: "denied"}[v.Decision == hostapi.DecisionAllow], v.By)})
		return
	}
	a, ok := h.askUser(h.ctx, ask)
	if !ok {
		return
	}
	d := agent.Decision{Allow: a.Decision.Allows(), Always: a.Decision == hostapi.DecisionAlways, Note: a.Note}
	if !d.Allow && d.Note == "" {
		d.Note = "Denied by the user in Oriel."
	} else if !d.Allow {
		d.Note = "Denied by the user in Oriel: " + d.Note
	}
	if d.Always {
		h.remember(ask, a)
	}
	_ = sess.Answer(h.ctx, p.ID, d)
}

func (h *session) question(sess agent.Session, q agent.Question) {
	a, ok := h.ask(h.ctx, q.ID, q.Thread, q.Questions)
	if !ok {
		return
	}
	_ = sess.Answer(h.ctx, q.ID, agent.Decision{Allow: true, Answers: a.Answers, Note: a.Note})
}

// ask asks the user questions in a thread (questionThread's) and waits for the answer. A thread opened for the
// question keeps the answer and is resolved once it's given.
func (h *session) ask(ctx context.Context, id string, named core.ThreadID, qs []core.Question) (hostapi.AnswerReq, bool) {
	tid, opened, err := h.questionThread(named, qs)
	if err != nil {
		return hostapi.AnswerReq{}, false
	}
	asked := h.r.env.Now().UTC()
	a, ok := h.askUser(ctx, core.Ask{ID: id, Kind: core.AskQuestion, Summary: questionSummary(qs), Questions: qs, Thread: tid})
	if !ok {
		return a, ok
	}
	_, _ = h.r.mutateThread(h.id, tid, func(t *core.Thread) error {
		if !opened {
			t.Comments = append(t.Comments, h.questionComment(qs, asked))
		}
		if body := answerComment(qs, a); body != "" {
			t.Comments = append(t.Comments, core.Comment{ID: hostcore.NewID(6), Author: core.AuthorYou, Name: hostcore.WhoAmI(ctx), Body: body,
				Time: h.r.env.Now().UTC(), Delivered: true, Asked: true})
		}
		if opened {
			t.Status, t.Busy, t.Active = core.ThreadResolved, false, false
		}
		return nil
	})
	if opened {
		hostcore.Restatus(h.r.st, h.id)
	}
	return a, ok
}

// questionComment is the agent's questions as a comment in their thread, asked at when.
func (h *session) questionComment(qs []core.Question, when time.Time) core.Comment {
	se, _ := h.r.st.Session(h.id)
	return core.Comment{ID: hostcore.NewID(6), Author: core.AuthorAgent, Name: se.Agent.Provider, Body: questionsText(qs), Time: when,
		Model: modelLabel(se.Agent, h.ranModel()), Asked: true}
}

// questionThread is the thread a question is asked in: the one named if it's there; else the one the agent is on (an
// active thread, the latest touched), else one it was handed and is busy with, else the session's request (its first
// open general thread). With none, it opens a general thread holding the question, and says so.
func (h *session) questionThread(named core.ThreadID, qs []core.Question) (core.ThreadID, bool, error) {
	se, err := h.r.st.Session(h.id)
	if err != nil {
		return "", false, err
	}
	if t, ok := se.Thread(named); ok && named != "" {
		return t.ID, false, nil
	}
	mine := func(t core.Thread) bool { return t.Open() && !t.Btw && !t.Outgoing }
	for _, want := range []func(core.Thread) bool{
		func(t core.Thread) bool { return t.Active },
		func(t core.Thread) bool { return t.Busy },
	} {
		var best *core.Thread
		for i, t := range se.Threads {
			if mine(t) && want(t) && (best == nil || t.Updated.After(best.Updated)) {
				best = &se.Threads[i]
			}
		}
		if best != nil {
			return best.ID, false, nil
		}
	}
	for _, t := range se.Threads {
		if mine(t) && t.Anchor == nil && len(t.Comments) > 0 {
			return t.ID, false, nil
		}
	}
	now := h.r.env.Now().UTC()
	t := core.Thread{ID: core.ThreadID(hostcore.NewID(8)), Title: questionSummary(qs), Status: core.ThreadOpen, Created: now, Updated: now,
		Comments: []core.Comment{h.questionComment(qs, now)}}
	if err := h.r.st.Emit(core.ThreadUpdated{Session: h.id, Thread: t}); err != nil {
		return "", false, err
	}
	return t.ID, true, nil
}

// questionsText is questions as a comment: each on its own line, with its options.
func questionsText(qs []core.Question) string {
	var lines []string
	for _, q := range qs {
		line := q.Question
		if len(q.Options) > 0 {
			line += " (" + strings.Join(q.Options, " / ") + ")"
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n\n")
}

// answerText is the user's answers to questions as the ask tool's result: each question and its answer.
func answerText(qs []core.Question, a hostapi.AnswerReq) string {
	var lines []string
	for _, q := range qs {
		if ans, ok := a.Answers[q.Question]; ok {
			lines = append(lines, q.Question+" → "+ans)
		}
	}
	if n := strings.TrimSpace(a.Note); n != "" {
		lines = append(lines, n)
	}
	return strings.Join(lines, "\n\n")
}

// answerComment is the user's answers as their comment in the thread, under the questions: one question's answer
// alone; several each under the question's header (else the question).
func answerComment(qs []core.Question, a hostapi.AnswerReq) string {
	var lines []string
	for _, q := range qs {
		ans, ok := a.Answers[q.Question]
		switch {
		case !ok:
		case len(qs) == 1:
			lines = append(lines, ans)
		default:
			lines = append(lines, cmp.Or(q.Header, q.Question)+": "+ans)
		}
	}
	if n := strings.TrimSpace(a.Note); n != "" {
		lines = append(lines, n)
	}
	return strings.Join(lines, "\n\n")
}

func questionSummary(qs []core.Question) string {
	if len(qs) == 0 {
		return "The agent has a question"
	}
	return qs[0].Question
}

// approve is layer 3 asking: a connection or gateway call waits while the user decides.
func (h *session) approve(ctx context.Context, ask core.Ask) (hostapi.Approval, error) {
	if v, ok := h.r.policy(h.id, ask); ok {
		return hostapi.Approval{Allow: v.Decision == hostapi.DecisionAllow, By: v.By, Note: v.Note}, nil
	}
	a, ok := h.askUser(ctx, ask)
	if !ok {
		return hostapi.Approval{}, ctx.Err()
	}
	if a.Decision == hostapi.DecisionAlways {
		h.remember(ask, a)
	}
	return hostapi.Approval{Allow: a.Decision.Allows(), Scope: a.Scope, All: a.For == ForAll, By: "the user",
		Note: a.Note}, nil
}

// remember keeps the rule an always makes of ask: the session's, or with ForAll every session's. One for all sessions
// that can't be saved still allows the call, and the transcript says so. A scope widens the rule: a network ask's host
// pattern, or a wider rule that still covers the call ("Bash", every command).
func (h *session) remember(ask core.Ask, a hostapi.AnswerReq) {
	rule := ask.Rule
	switch {
	case ask.Kind == core.AskNetwork && a.Scope != "":
		rule = "net(" + a.Scope + ")"
	case a.Scope != "" && matchRule(a.Scope, ask):
		rule = a.Scope
	}
	if a.For != ForAll {
		_ = h.r.addRule(h.id, rule)
		return
	}
	if err := h.r.AddRule(ask.Kind, rule); err != nil {
		h.r.env.Log.Warn("a rule for all sessions was not saved", "session", h.id, "rule", rule, "err", err)
		h.appendItem(core.Item{ID: hostcore.NewID(6), Kind: core.ItemError, Time: h.r.env.Now().UTC(),
			Text: cmp.Or(ask.Host, ask.Summary, ask.Tool) + ": allowed, but the rule for all sessions was not saved: " + err.Error()})
	}
}

// RuleFor is the rule "Always" makes of a tool call: the command's first two words for a shell, the tool for
// the rest.
func RuleFor(tool string, input json.RawMessage) string {
	a := hostcore.ParseArgs(input)
	if cmd := a.Str("command"); cmd != "" {
		f := strings.Fields(cmd)
		if len(f) > 2 {
			f = f[:2]
		}
		return tool + "(" + strings.Join(f, " ") + ":*)"
	}
	return tool
}

// matchRule reports whether rule lets the ask through.
func matchRule(rule string, ask core.Ask) bool {
	if ask.Kind == core.AskNetwork {
		pat, ok := strings.CutPrefix(rule, "net(")
		if !ok {
			return false
		}
		return hostMatch(strings.TrimSuffix(pat, ")"), ask.Host)
	}
	tool, arg, hasArg := strings.Cut(rule, "(")
	if tool != ask.Tool {
		return false
	}
	if !hasArg {
		return true
	}
	arg = strings.TrimSuffix(arg, ")")
	cmd := hostcore.ParseArgs(json.RawMessage(ask.Input)).Str("command")
	if prefix, ok := strings.CutSuffix(arg, ":*"); ok {
		return simpleCommand(cmd) && (cmd == prefix || strings.HasPrefix(cmd, prefix+" "))
	}
	return cmd == arg
}

// simpleCommand says cmd is one command alone: nothing chained, piped, backgrounded, redirected or substituted, any
// of which could run more than a rule for its first words allows. One that isn't asks.
func simpleCommand(cmd string) bool {
	return !strings.ContainsAny(cmd, ";&|<>`\n\r") && !strings.Contains(cmd, "$(")
}

func hostMatch(pattern, host string) bool {
	if pattern == host {
		return true
	}
	if rest, ok := strings.CutPrefix(pattern, "*."); ok {
		h, _, _ := strings.Cut(host, ":")
		p, port, hasPort := strings.Cut(rest, ":")
		if hasPort && !strings.HasSuffix(host, ":"+port) {
			return false
		}
		return h == p || strings.HasSuffix(h, "."+p)
	}
	return false
}

func (x *Runner) addRule(id core.SessionID, rule string) error {
	if rule == "" {
		return nil
	}
	return x.st.Emit(core.RuleAdded{Session: id, Rule: rule})
}

// policy is layer 2: the session's rules, the rules for all sessions, then the app's hooks. ok is false when neither answers.
func (x *Runner) policy(id core.SessionID, ask core.Ask) (hostapi.Verdict, bool) {
	se, err := x.st.Session(id)
	if err != nil {
		return hostapi.Verdict{}, false
	}
	for _, r := range se.Rules {
		if matchRule(r, ask) {
			return hostapi.Verdict{Decision: hostapi.DecisionAllow, By: "rule " + r}, true
		}
	}
	if r, ok := x.allRule(ask); ok {
		return hostapi.Verdict{Decision: hostapi.DecisionAllow, By: "rule " + r + " for all sessions"}, true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if v, ok := x.decide(ctx, hostapi.Decide{Session: id, Ask: ask}); ok {
		if v.By == "" {
			v.By = "policy"
		}
		return v, true
	}
	return hostapi.Verdict{}, false
}
