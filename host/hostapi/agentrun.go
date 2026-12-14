package hostapi

import (
	"context"
	"encoding/json"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/core"
)

// StartWorkReq is Start work on a plan, and how; its zero value is the Start work dialog's defaults.
// StopProcessReq stops a process a session's agent left running (core.AgentState.Processes), by its ID.
type StopProcessReq struct {
	Session core.SessionID
	Process string
}

// SessionRenameReq names a session.
type SessionRenameReq struct {
	Session core.SessionID
	Name    string
}

// ForkReq asks a session's agent a side question, outside its conversation.
type ForkReq struct {
	Session core.SessionID
	Prompt  string
}

// AddRepoReq brings a registered repo, by name or path, into a session as a project of its own.
type AddRepoReq struct {
	Session core.SessionID
	Repo    core.RepoID
}

type StartWorkReq struct {
	Session core.SessionID `json:"session"`
	// KeepThreads leaves the plan's threads as they are; otherwise every one but the plan's own goes, the open and
	// deferred ones carried into the work prompt as a note.
	KeepThreads bool `json:"keepThreads,omitempty"`
	// KeepConversation keeps the plan's agent and its context; otherwise a fresh one starts on the work pack.
	KeepConversation bool              `json:"keepConversation,omitempty"`
	Branches         map[string]string `json:"branches,omitempty"` // a project's branch, by its name; its planned one if absent
	Sandbox          *bool             `json:"sandbox,omitempty"`  // nil keeps the session's
	Network          string            `json:"network,omitempty"`  // ask or open; "" keeps the session's
	Model            string            `json:"model,omitempty"`    // a new model runs at Effort, or its default
	Effort           string            `json:"effort,omitempty"`
}

// ConfigureReq switches a session's agent to another model or effort, keeping its conversation.
type ConfigureReq struct {
	Session core.SessionID `json:"session"`
	Model   string         `json:"model,omitempty"`  // "" keeps the agent's; a new model runs at Effort, or its default
	Effort  string         `json:"effort,omitempty"` // "" keeps the agent's, or a new model's default
}

// CommentReq is a comment from the user: on a thread, or opening one (with Anchor, or none for the whole change).
type CommentReq struct {
	Session core.SessionID `json:"session"`
	Thread  core.ThreadID  `json:"thread,omitempty"`
	Anchor  *core.Anchor   `json:"anchor,omitempty"`
	Title   string         `json:"title,omitempty"`
	Body    string         `json:"body"`
	Images  []string       `json:"images,omitempty"`
	Urgent  bool           `json:"urgent,omitempty"` // interrupts the turn
	Btw     bool           `json:"btw,omitempty"`    // a side question, answered by a fork
	// Status opens a new thread in this status rather than open; one that isn't open stays with the user, as a
	// note pinned to its anchor.
	Status   core.ThreadStatus `json:"status,omitempty"`
	Severity string            `json:"severity,omitempty"` // a new thread's rating, as a review finding's (core.Severities)
	Finding  string            `json:"finding,omitempty"`  // the AI review finding a new thread is opened from
	// Outgoing opens a comment for a pull request's author, in the review the user will submit: the agent isn't
	// asked to answer it.
	Outgoing bool `json:"outgoing,omitempty"`
	// By is who wrote it for the user, shown as its author's name: "Ori".
	By string `json:"by,omitempty"`
}

// ThreadReq changes a thread's status: resolve, reopen, defer, dismiss.
type ThreadReq struct {
	Session core.SessionID    `json:"session"`
	Thread  core.ThreadID     `json:"thread"`
	Status  core.ThreadStatus `json:"status,omitempty"`
	Urgent  *bool             `json:"urgent,omitempty"`
	Title   string            `json:"title,omitempty"`
}

// AnswerReq answers an ask: allow, always, deny (with a note for the agent), or a question's answers.
type AnswerReq struct {
	Session  core.SessionID    `json:"session"`
	Ask      string            `json:"ask"`
	Decision Decision          `json:"decision"`
	Note     string            `json:"note,omitempty"`
	Answers  map[string]string `json:"answers,omitempty"`
	Scope    string            `json:"scope,omitempty"` // a network rule's host pattern, or a wider rule that covers the call ("Bash")
	For      string            `json:"for,omitempty"`   // an always's reach: ForAll for every session; this one's by default
}

// AskReq is something the app asks the user for a session, as its agent's own gate would: an agent tool that asks
// first. The session's rules and the policy hooks answer before the user sees a card; "always" adds Ask.Rule.
type AskReq struct {
	Session core.SessionID `json:"session"`
	Ask     core.Ask       `json:"ask"`
}

// SendReq is a message to the agent outside any thread: the console's composer.
type SendReq struct {
	Session core.SessionID `json:"session"`
	Text    string         `json:"text"`
	Images  []string       `json:"images,omitempty"`
	Urgent  bool           `json:"urgent,omitempty"`
}

type TermReq struct {
	Session core.SessionID `json:"session"`
	Data    []byte         `json:"data,omitempty"`
	Cols    int            `json:"cols,omitempty"`
	Rows    int            `json:"rows,omitempty"`
}

// ToolCall is an agent calling a tool the app offers.
type ToolCall struct {
	Session core.SessionID  `json:"session,omitempty"`
	Agent   string          `json:"agent,omitempty"`
	Tool    string          `json:"tool"`
	Args    json.RawMessage `json:"args"`
}

// Decide asks the app's policy hooks about an ask before it reaches the user (layer 2).
type Decide struct {
	Session core.SessionID `json:"session"`
	Ask     core.Ask       `json:"ask"`
}

// Decision is an answer to an ask, or a policy's verdict on one.
type Decision string

// Allows says the decision lets the ask go ahead.
func (d Decision) Allows() bool { return d == DecisionAllow || d == DecisionAlways }

// Decided says a policy settled the ask itself: allowed or denied, not left to the user.
func (d Decision) Decided() bool { return d == DecisionAllow || d == DecisionDeny }

// Verdict is what the policy hooks said: allow, deny, or "" to ask the user.
type Verdict struct {
	Decision Decision `json:"decision,omitempty"`
	Note     string   `json:"note,omitempty"`
	By       string   `json:"by,omitempty"`
}

// App is what the host calls back in the app: the tools plugins offer agents and the policy hooks (layer 2). A nil func
// is no app: no tools, no hook answers.
type App struct {
	Tools    func(ToolsReq) []agent.Tool
	CallTool func(context.Context, ToolCall) (string, error)
	Decide   func(context.Context, Decide) Verdict
	// GatewayTools are the tools plugins add to a sandboxed agent's gateway, beside its own.
	GatewayTools func() []GatewayTool
}

// GatewayTool is a tool a sandboxed agent calls through the gateway (oriel__ and Name), run on this machine under the
// gateway's rules: asked by default, allowed unless a rule says otherwise when ReadOnly.
type GatewayTool struct {
	Name, Desc  string
	InputSchema json.RawMessage
	ReadOnly    bool
	Run         func(ctx context.Context, c GatewayCall) (string, error)
}

// GatewayCall is a call of a GatewayTool in one of the session's projects: the one its project argument names.
type GatewayCall struct {
	Session core.SessionID
	Project string
	Dir     string   // the project's checkout
	Env     []string // the sandbox's git guard, for git or a host CLI run in Dir
	Args    json.RawMessage
}

// QueuedReq changes a comment of the user's the agent hasn't been given yet: Body in its place, or with Delete, the
// comment taken out. The comments after it stay as they are, after it. Urgent makes its request urgent, interrupting
// the turn, as sending it urgent would have; Btw turns it into a side question, asked of a fork, at the thread's end.
type QueuedReq struct {
	Session core.SessionID `json:"session"`
	Thread  core.ThreadID  `json:"thread"`
	Comment string         `json:"comment"`
	Body    string         `json:"body,omitempty"`
	Delete  bool           `json:"delete,omitempty"`
	Urgent  bool           `json:"urgent,omitempty"`
	Btw     bool           `json:"btw,omitempty"`
}

// UnqueueReq takes a message for the agent out of the session's queue before it's sent: the one at Index, which must
// still be Text.
type UnqueueReq struct {
	Session core.SessionID `json:"session"`
	Index   int            `json:"index"`
	Text    string         `json:"text"`
}

const (
	DecisionAllow   Decision = "allow"   // this once
	DecisionAlways  Decision = "always"  // and from now on, a rule (AnswerReq.For says how far it reaches)
	DecisionDeny    Decision = "deny"    // with a note for the agent
	DecisionAnswer  Decision = "answer"  // a question's answers (AnswerReq.Answers)
	DecisionRecheck Decision = "recheck" // look at a login again
)
