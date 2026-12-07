package hostapi

import (
	"errors"
	"time"

	"github.com/liamg/oriel/core"
)

// ErrEnding is work refused on a session that's being archived or deleted.
var ErrEnding = errors.New("the session is ending")

// ForwardReq forwards an agent's draft reply on a mirrored thread to its code host.
type ForwardReq struct {
	Session core.SessionID `json:"session"`
	Thread  core.ThreadID  `json:"thread"`
	Comment string         `json:"comment"`
}

// DraftEditReq rewrites a draft reply before it's forwarded.
type DraftEditReq struct {
	Session core.SessionID `json:"session"`
	Thread  core.ThreadID  `json:"thread"`
	Comment string         `json:"comment"`
	Body    string         `json:"body"`
}

// PRSeenReq is what a code host last said of a project's branch: whether its pull request is open.
type PRSeenReq struct {
	Session core.SessionID `json:"session"`
	Project string         `json:"project"`
	Branch  string         `json:"branch"`
	Open    bool           `json:"open,omitempty"`
}

// Ship is a project on its way to a merged pull request.
type Ship struct {
	Project   string `json:"project"`
	Branch    string `json:"branch,omitempty"`
	Base      string `json:"base,omitempty"`      // the branch it merges into: main
	Default   string `json:"default,omitempty"`   // the repo's default branch, when it has it locally: main
	HasOrigin bool   `json:"hasOrigin,omitempty"` // it has an origin to push to
	Origin    string `json:"origin,omitempty"`    // origin's URL
	PushURL   string `json:"pushURL,omitempty"`   // where the branch is pushed when its PR is raised elsewhere: a fork's URL
	PRURL     string `json:"prURL,omitempty"`     // the repo its PR is raised on when that isn't origin's
	// The remotes the branch is pushed to and has its PR raised on, picked from Targets.
	PushRemote string       `json:"pushRemote,omitempty"`
	PRRemote   string       `json:"prRemote,omitempty"`
	Targets    []ShipRemote `json:"targets,omitempty"`   // the repo's remotes, when it has origin and another
	Remotes    []string     `json:"remotes,omitempty"`   // the repo's remotes, when none is origin
	ReadOnly   bool         `json:"readOnly,omitempty"`  // a pinned or read-only worktree, with nothing to ship
	Files      []ShipFile   `json:"files,omitempty"`     // uncommitted
	Behind     int          `json:"behind,omitempty"`    // commits on the base it lacks
	BaseAhead  int          `json:"baseAhead,omitempty"` // commits it has from the local base that the PR remote's lacks: a PR would show them again
	Conflicts  []string     `json:"conflicts,omitempty"`
	Commits    int          `json:"commits,omitempty"` // on the branch since its base
	Unpushed   []ShipCommit `json:"unpushed,omitempty"`
	First      ShipCommit   `json:"first,omitzero"` // the branch's own first commit, pushed or not
	Pushed     bool         `json:"pushed,omitempty"`
	Head       string       `json:"head,omitempty"`     // the commit checked out
	Replaced   int          `json:"replaced,omitempty"` // commits on origin's branch a rebase rewrote: the next push replaces them
	Synced     time.Time    `json:"synced,omitzero"`    // when it was last rebased onto its base from here
	// CommitDraft is the commit message drafted for it (Body), PRDraft the pull request's.
	CommitDraft Draft    `json:"commitDraft,omitzero"`
	PRDraft     Draft    `json:"prDraft,omitzero"`
	Dir         string   `json:"dir,omitempty"`     // the project's checkout
	Changed     []string `json:"changed,omitempty"` // the files the branch changes since its base
	GitError    string   `json:"gitError,omitempty"`
	// Off is set while the worktree is on a branch other than the session's for it, which Oriel won't push.
	Off *OffBranch `json:"off,omitempty"`
}

// ShipFile is an uncommitted file.
type ShipFile struct {
	Path   string `json:"path"`
	Code   string `json:"code"` // git's letter: M, A, D, R, ? (untracked), U (conflicted)
	Add    int    `json:"add,omitempty"`
	Del    int    `json:"del,omitempty"`
	Binary bool   `json:"binary,omitempty"`
}

// ShipCommit is a commit on the branch.
type ShipCommit struct {
	Hash    string `json:"hash"`
	Subject string `json:"subject"`
	Body    string `json:"body,omitempty"`
	Author  string `json:"author,omitempty"`
}

// ShipReq reads a session's projects; Fresh fetches first.
type ShipReq struct {
	Session  core.SessionID `json:"session"`
	Fresh    bool           `json:"fresh,omitempty"`
	Projects []string       `json:"projects,omitempty"` // only these projects, in the session's order; every one when empty
}

// ShipRef is one project of a session.
type ShipRef struct {
	Session core.SessionID `json:"session"`
	Project string         `json:"project"`
}

// ShipCommitReq commits files of a project (every change when none) with a message.
type ShipCommitReq struct {
	Session  core.SessionID `json:"session"`
	Project  string         `json:"project"`
	Message  string         `json:"message"`
	Files    []string       `json:"files,omitempty"`    // none commits every change, untracked files too
	Trailers []string       `json:"trailers,omitempty"` // added to the message, as git commit --trailer does
}

// DraftReq saves a project's commit message (Kind "commit": Body) or PR draft (Kind "pr") as the user wrote it, or
// with Drop clears it, so the agent drafts it again.
type DraftReq struct {
	Session core.SessionID `json:"session"`
	Project string         `json:"project"`
	Kind    string         `json:"kind"`
	Title   string         `json:"title,omitempty"`
	Body    string         `json:"body"`
	Drop    bool           `json:"drop,omitempty"`
}

// ShipRemote is one of a repo's remotes, with its URL as configured.
type ShipRemote struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// RemotesReq picks where a project's branch is pushed and where its PR is raised: remotes' names, "" for as it is.
type RemotesReq struct {
	Session core.SessionID `json:"session"`
	Project string         `json:"project"`
	Push    string         `json:"push,omitempty"`
	PR      string         `json:"pr,omitempty"`
}

// RenameReq renames a project's branch.
type RenameReq struct {
	Session core.SessionID `json:"session"`
	Project string         `json:"project"`
	Name    string         `json:"name"`
}

// ResolveReq resolves a thread mirrored from a code host there too, or reopens it, as the user did in Oriel.
type ResolveReq struct {
	Session  core.SessionID `json:"session"`
	Thread   core.ThreadID  `json:"thread"`
	Resolved bool           `json:"resolved"`
}

// MirrorReviewReq brings one PR's review from its code host into a session: Threads as the app read
// them through the host's plugin. A thread with no Key is the PR's conversation.
type MirrorReviewReq struct {
	Session core.SessionID `json:"session"`
	Project string         `json:"project"`
	Host    string         `json:"host"` // the code host's name
	Repo    string         `json:"repo"`
	PR      int            `json:"pr"`
	URL     string         `json:"url,omitempty"`
	Author  string         `json:"author,omitempty"` // the PR's: in a review, what others wrote isn't the agent's to answer
	Threads []ReviewThread `json:"threads"`
}

// ReviewThread is a review thread as its code host has it.
type ReviewThread struct {
	Key      string          `json:"key,omitempty"`
	Path     string          `json:"path,omitempty"`
	Line     int             `json:"line,omitempty"`
	Old      bool            `json:"old,omitempty"` // on the old side of the diff
	Outdated bool            `json:"outdated,omitempty"`
	Resolved *bool           `json:"resolved,omitempty"`
	Reviewer string          `json:"reviewer,omitempty"`
	State    string          `json:"state,omitempty"`
	URL      string          `json:"url,omitempty"`
	Comments []ReviewComment `json:"comments"`
}

// ReviewComment is one comment of a ReviewThread; Trusted says the agent may read it, Mine that the user wrote it.
// Written is its text as written where the host changed it as it was posted.
type ReviewComment struct {
	Key       string          `json:"key"`
	User      string          `json:"user"`
	Body      string          `json:"body"`
	At        time.Time       `json:"at"`
	Trusted   bool            `json:"trusted,omitempty"`
	Mine      bool            `json:"mine,omitempty"`
	Written   string          `json:"written,omitempty"`
	Reactions []core.Reaction `json:"reactions,omitempty"`
}

// ForwardedReq marks a draft reply sent: posted on its thread's code host as HostID.
type ForwardedReq struct {
	Session core.SessionID `json:"session"`
	Thread  core.ThreadID  `json:"thread"`
	Comment string         `json:"comment"`
	HostID  string         `json:"hostId"`
}
