package hostapi

import (
	"context"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/agent/prompts"
	"github.com/liamg/oriel/agent/usage/stats"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/gitx"
	"github.com/liamg/oriel/sandbox"
)

// The session host's calls, part by part, as the app's plugins make them: each part is the registry service of its
// own name, and a plugin takes only the part it uses.
const (
	HostSessionsService  = "host.sessions"
	HostSandboxesService = "host.sandboxes"
	HostShipsService     = "host.ships"
	HostCodeHostsService = "host.codehosts"
	HostReposService     = "host.repos"
	HostJobsService      = "host.jobs"
	HostStatsService     = "host.stats"
	// HostWiringService connects the host to the app: only the sessions plugin, which answers for the app, uses it.
	HostWiringService = "host.wiring"
)

// SessionCalls start, steer and end sessions: the registry's "host.sessions" service.
type SessionCalls interface {
	Start(ctx context.Context, spec core.SessionSpec) (core.SessionID, error)
	StartWork(ctx context.Context, r StartWorkReq) error
	Stop(ctx context.Context, id core.SessionID) error
	Resume(ctx context.Context, id core.SessionID) error
	Archive(ctx context.Context, id core.SessionID) error
	Delete(ctx context.Context, id core.SessionID) error
	End(ctx context.Context, r EndReq) error
	Configure(ctx context.Context, r ConfigureReq) error
	Interrupt(id core.SessionID) error
	StopProcess(ctx context.Context, r StopProcessReq) error
	Rename(r SessionRenameReq) error
	Fork(ctx context.Context, r ForkReq) (string, error)
	AddRepo(ctx context.Context, r AddRepoReq) error
	Send(r SendReq) error
	Answer(r AnswerReq) error
	StartLogin(ctx context.Context, provider string) (string, error)
	Ask(ctx context.Context, r AskReq) (Verdict, error)
	Comment(ctx context.Context, r CommentReq) (core.ThreadID, error)
	SetThread(r ThreadReq) error
	EditQueued(r QueuedReq) error
	Unqueue(r UnqueueReq) error
	Workspace(ctx context.Context, id core.SessionID) (Workspace, error)
	Terminal(ctx context.Context, id core.SessionID) (<-chan []byte, error)
	TermInput(r TermReq) error
	ProviderInfo(ctx context.Context) []ProviderInfo
	StartUtility(ctx context.Context, spec UtilitySpec) (Utility, error)
	Attach(r AttachReq) (string, error)
	SetPrompts(o prompts.Overrides) error
	SetRestartOnExit(on bool)
}

// Wiring connects the session host to the app: the registry's "host.wiring" service.
type Wiring interface {
	// Connect gives the host all of what it asks the app at once, then resumes the agents handed over at the last
	// quit; an empty Connection takes it all back.
	Connect(c Connection)
}

// Connection is what the host asks the app: its tools and permission answers, the kinds of session its registry
// has, and the agents it offers beside the host's own.
type Connection struct {
	App       App
	Kinds     KindSource
	Providers func() []agent.Provider
}

// ToolAction is a session's own rule for a gateway tool; "" drops it.
type ToolAction string

// Tool rules: the gateway's own actions.
const (
	ToolAllow ToolAction = "allow"
	ToolAsk   ToolAction = "ask"
	ToolDeny  ToolAction = "deny"
)

// NetAction is a session's own rule for a host; "" drops it.
type NetAction string

// Network rules.
const (
	NetAllow NetAction = "allow"
	NetBlock NetAction = "block"
)

// NetRuleReq allows or blocks Host[:Port] for the rest of a session (NetAllow, NetBlock), or drops the session's rule
// for it ("").
type NetRuleReq struct {
	Session core.SessionID
	Host    string
	Port    int // 0 for every port
	Action  NetAction
	Private bool // an allow reaches private and tailnet addresses too
}

// SandboxCalls are the sessions' sandboxes and what they may do: the registry's "host.sandboxes" service.
type SandboxCalls interface {
	AddRule(kind core.AskKind, rule string) error
	RemoveRule(kind core.AskKind, rule string) error
	Permissions(ctx context.Context, id core.SessionID) (Permissions, error)
	SetToolRule(id core.SessionID, tool string, action ToolAction) error
	SetNetRule(r NetRuleReq) error
	RestartSandbox(id core.SessionID) error
	RebuildSandbox(ctx context.Context, id core.SessionID) error
	SandboxShell(ctx context.Context, id core.SessionID, cwd string) (sandbox.Command, error)
	SetSandboxConfig(cfg sandbox.Config) error
}

// ShipCalls review a session's work and ship it: the registry's "host.ships" service.
type ShipCalls interface {
	SetReviewed(r core.HunksReviewed) error
	SetReviewDraft(r core.ReviewDrafted) error
	SetFindings(r core.FindingsRecorded) error
	RecordVerified(v core.Verified) error
	AIReview(ctx context.Context, r AIReviewReq) (string, error)
	ShipRead(ctx context.Context, r ShipReq) ([]Ship, error)
	ShipDraft(ctx context.Context, r DraftReq) error
	ShipCommit(ctx context.Context, r ShipCommitReq) (string, error)
	ShipPush(ctx context.Context, r ShipRef) error
	ShipSync(ctx context.Context, r ShipRef) error
	ShipRename(ctx context.Context, r RenameReq) error
	ShipSwitchBack(ctx context.Context, r ShipRef) error
	ShipAdopt(ctx context.Context, r ShipRef) error
	NewBranch(ctx context.Context, r NewBranchReq) (string, error)
	ShipMergeDefault(ctx context.Context, r ShipRef) (gitx.Merge, error)
	NextPR(ctx context.Context, r NextPRReq) error
	UpdatePR(ctx context.Context, r UpdatePRReq) (map[string]PRMove, error)
	ShipBranch(ctx context.Context, r ShipRef) (string, error)
	ShipSetRemotes(ctx context.Context, r RemotesReq) error
	SawPR(r PRSeenReq) error
}

// CodeHostCalls are the code hosts' pull requests and review threads: the registry's "host.codehosts" service.
type CodeHostCalls interface {
	// ProjectRemote is the URL of the remote a session's project raises its PR on: origin's, unless the branch picks
	// another.
	ProjectRemote(ctx context.Context, r ShipRef) (string, error)
	// ProjectPushURL is the URL a session's project's branch is pushed to when its PR is raised elsewhere; "" when not.
	ProjectPushURL(ctx context.Context, r ShipRef) (string, error)
	MarkHostResolved(r ResolveReq) error
	MirrorReview(ctx context.Context, r MirrorReviewReq) error
	DraftOf(r ForwardReq) (core.Thread, string, error)
	EditDraft(r DraftEditReq) error
	ForwardHost(ctx context.Context, r ForwardReq, post func(ctx context.Context, t core.Thread, body string) (string, error)) (core.Comment, error)
}

// RepoCalls add, clone, tidy and tag the host's repositories: the registry's "host.repos" service.
type RepoCalls interface {
	Repos() []core.Repo
	AddRepoPath(ctx context.Context, path string) (core.Repo, error)
	CheckRepoPath(ctx context.Context, p string) RepoCheck
	CloneParent() string
	CloneTarget(ctx context.Context, r CloneReq) (CloneTarget, error)
	CloneRepo(ctx context.Context, r CloneReq) (core.Repo, error)
	FetchRepo(ctx context.Context, id core.RepoID) error
	RemoveRepo(id core.RepoID) error
	ScanRepos(ctx context.Context, all bool) ([]core.Repo, error)
	SetReposDir(dir string)
	RepoFacts(ctx context.Context, id core.RepoID) (RepoFacts, error)
	Housekeeping(ctx context.Context, req HousekeepReq) (HousekeepPlan, error)
	Housekeep(ctx context.Context, req HousekeepReq) ([]Cleaned, error)
	TagPreview(ctx context.Context, id core.RepoID, branch string) (TagPreview, error)
	Tag(ctx context.Context, req TagReq) (Tagged, error)
	PushTag(ctx context.Context, id core.RepoID, name string) error
}

// JobCalls are the scheduled jobs: the registry's "host.jobs" service.
type JobCalls interface {
	Jobs() []Job
	SaveJob(j Job) (Job, error)
	DeleteJob(name string) error
	RunJob(ctx context.Context, name string) (core.SessionID, error)
}

// StatsCalls read the agents' usage and the sessions' stats: the registry's "host.stats" service.
type StatsCalls interface {
	ReadUsage(ctx context.Context) error
	StatsQuery(q stats.Query) stats.Report
	SessionStats(r StatsSessionReq) (stats.Detail, error)
	UsageHistory(r UsageHistoryReq) []core.ProviderUsage
}
