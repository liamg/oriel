package assistant

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
)

// The tools that let Ori see what's going on: sessions' conversations, comment threads, notifications and the
// watcher's moments.

func (x *Assistant) awareTools() []registry.AgentTool {
	return []registry.AgentTool{
		{Name: "conversation", ReadOnly: true, Reads: "conversations", Params: map[string]string{"session": "string", "limit": "number?", "since": "string?"},
			Run:  x.toolConversation,
			Desc: "A session's conversation: the user's prompts (user) and its agent's prose (assistant), newest last, without tool calls or thinking. limit is how many (20 by default); since is an RFC 3339 time. session is from sessions."},
		{Name: "threads", ReadOnly: true, Reads: "comment threads", Params: map[string]string{"session": "string?", "open": "boolean?"},
			Run:  x.toolThreads,
			Desc: "Comment threads across sessions (or one): where each is, who spoke last, whether it waits on the user or the agent, and its last comment. open keeps only the open ones."},
		{Name: "notifications", ReadOnly: true, Reads: "notifications", Params: map[string]string{"unread": "boolean?", "limit": "number?"},
			Run:  x.toolNotifications,
			Desc: "Oriel's notifications, newest first: title, text, severity, session, how many times, when, and whether dismissed. unread keeps the ones not dismissed; limit is how many (30 by default)."},
		{Name: "activity", ReadOnly: true, Reads: "activity", Params: map[string]string{"since": "string?"},
			Run:  x.toolActivity,
			Desc: "What happened across the sessions, oldest first: sessions needing the user, merges, failed checks, plans done, what the user and agents said, notifications. since is an RFC 3339 time; the last hour by default. Read it for \"what did I miss?\"."},
	}
}

type convLine struct {
	Role string `json:"role"`
	Text string `json:"text"`
	At   string `json:"at,omitempty"`
}

func (x *Assistant) toolConversation(_ registry.Ctx, p registry.Args) (any, error) {
	s, err := x.session(p.Trimmed("session"))
	if err != nil {
		return nil, err
	}
	since, err := sinceArg(p, time.Time{})
	if err != nil {
		return nil, err
	}
	out := []convLine{}
	for _, it := range s.Transcript {
		if it.Agent != "" || it.Partial || it.Kind != core.ItemUser && it.Kind != core.ItemAssistant || !it.Time.After(since) {
			continue
		}
		if strings.TrimSpace(it.Text) == "" {
			continue
		}
		l := convLine{Role: string(it.Kind), Text: clip(it.Text, 600)}
		if !it.Time.IsZero() {
			l.At = it.Time.Format(time.RFC3339)
		}
		out = append(out, l)
	}
	n := cmp.Or(p.Int("limit"), 20)
	if len(out) > n {
		out = out[len(out)-n:]
	}
	return out, nil
}

// clip cuts s to about n bytes, keeping its lines.
func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && s[cut]&0xC0 == 0x80 {
		cut--
	}
	return s[:cut] + "…"
}

func sinceArg(p registry.Args, or time.Time) (time.Time, error) {
	v := p.Trimmed("since")
	if v == "" {
		return or, nil
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return time.Time{}, fmt.Errorf("since is an RFC 3339 time, like 2026-01-02T15:04:05Z: %w", err)
	}
	return t, nil
}

type threadLine struct {
	Session  string `json:"session"`
	Name     string `json:"name,omitempty"`
	ID       string `json:"id"`
	Where    string `json:"where"`
	Status   string `json:"status"`
	WaitsOn  string `json:"waits_on,omitempty"` // you, agent
	LastBy   string `json:"last_by,omitempty"`
	Last     string `json:"last,omitempty"`
	Pending  int    `json:"undelivered,omitempty"`
	Updated  string `json:"updated,omitempty"`
	Urgent   bool   `json:"urgent,omitempty"`
	From     string `json:"from,omitempty"`
	Comments int    `json:"comments"`
}

func (x *Assistant) toolThreads(_ registry.Ctx, p registry.Args) (any, error) {
	var ss []core.SessionState
	if ref := p.Trimmed("session"); ref != "" {
		s, err := x.session(ref)
		if err != nil {
			return nil, err
		}
		ss = []core.SessionState{s}
	} else {
		for _, s := range x.h.State().Sessions {
			if !s.Archived {
				ss = append(ss, s)
			}
		}
	}
	open, _ := p["open"].(bool)
	out := []threadLine{}
	for _, s := range ss {
		for _, t := range s.Threads {
			if open && !t.Open() || t.Btw {
				continue
			}
			out = append(out, threadOf(s, t))
		}
	}
	slices.SortStableFunc(out, func(a, b threadLine) int { return strings.Compare(b.Updated, a.Updated) })
	return out, nil
}

func threadOf(s core.SessionState, t core.Thread) threadLine {
	l := threadLine{Session: string(s.ID), Name: kit.Label(s), ID: string(t.ID), Where: "general", Status: string(cmp.Or(t.Status, core.ThreadOpen)),
		Pending: len(t.Undelivered()), Urgent: t.Urgent, From: t.From(), Comments: len(t.Comments)}
	if t.Anchor != nil && t.Anchor.File != "" {
		l.Where = fmt.Sprintf("%s:%d", t.Anchor.File, t.Anchor.Line)
	} else if t.Title != "" {
		l.Where = t.Title
	}
	if !t.Updated.IsZero() {
		l.Updated = t.Updated.Format(time.RFC3339)
	}
	if c, ok := t.Last(); ok {
		l.LastBy, l.Last = cmp.Or(c.Name, string(c.Author)), clip(c.Body, 300)
	}
	switch {
	case !t.Open():
	case t.WaitsOnAgent():
		l.WaitsOn = "agent"
	case t.AgentAnswered():
		l.WaitsOn = "you"
	}
	return l
}

type noticeLine struct {
	Title     string `json:"title,omitempty"`
	Text      string `json:"text"`
	Severity  string `json:"severity"`
	Source    string `json:"source,omitempty"`
	Session   string `json:"session,omitempty"`
	Count     int    `json:"count,omitempty"`
	At        string `json:"at"`
	Dismissed bool   `json:"dismissed,omitempty"`
}

func (x *Assistant) toolNotifications(_ registry.Ctx, p registry.Args) (any, error) {
	unread, _ := p["unread"].(bool)
	n := cmp.Or(p.Int("limit"), 30)
	st := x.h.State()
	out := []noticeLine{}
	for _, no := range slices.Backward(st.Notifications) {
		if unread && no.Dismissed || no.AutoClear {
			continue
		}
		out = append(out, noticeLine{Title: no.Title, Text: clip(no.Text, 300), Severity: string(no.Severity), Source: no.Source,
			Session: string(no.Session), Count: no.Count, At: no.Time.Format(time.RFC3339), Dismissed: no.Dismissed})
		if len(out) == n {
			break
		}
	}
	return out, nil
}

func (x *Assistant) toolActivity(_ registry.Ctx, p registry.Args) (any, error) {
	since, err := sinceArg(p, x.h.Clock().Now().Add(-time.Hour))
	if err != nil {
		return nil, err
	}
	ms := x.momentsSince(since)
	if ms == nil {
		ms = []moment{}
	}
	return ms, nil
}
