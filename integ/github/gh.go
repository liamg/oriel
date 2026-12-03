package github

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Repo is a repository on GitHub.
type Repo struct {
	Owner string `json:"owner"`
	Name  string `json:"name"`
}

func (r Repo) String() string { return r.Owner + "/" + r.Name }

// IsZero says the repo isn't one: a remote that isn't GitHub's.
func (r Repo) IsZero() bool { return r.Owner == "" || r.Name == "" }

var scpLike = regexp.MustCompile(`^[\w.-]+@github\.com:([\w.-]+)/([\w.-]+?)(?:\.git)?/?$`)

// ParseRepo is the repository a git remote URL names on github.com: https, ssh or scp-like.
func ParseRepo(remote string) (Repo, bool) {
	remote = strings.TrimSpace(remote)
	if m := scpLike.FindStringSubmatch(remote); m != nil {
		return Repo{Owner: m[1], Name: m[2]}, true
	}
	u, err := url.Parse(remote)
	if err != nil || !strings.EqualFold(u.Hostname(), "github.com") {
		return Repo{}, false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return Repo{}, false
	}
	return Repo{Owner: parts[0], Name: strings.TrimSuffix(parts[1], ".git")}, true
}

// PR is a pull request.
type PR struct {
	Number    int       `json:"number"`
	NodeID    string    `json:"nodeId,omitempty"`
	Title     string    `json:"title"`
	Author    string    `json:"author,omitempty"` // who opened it
	Body      string    `json:"body,omitempty"`
	URL       string    `json:"url,omitempty"`
	State     string    `json:"state,omitempty"` // open or closed
	Draft     bool      `json:"draft,omitempty"`
	Merged    bool      `json:"merged,omitempty"`
	Head      string    `json:"head,omitempty"`      // its branch
	HeadOwner string    `json:"headOwner,omitempty"` // who owns the repo its branch is on: a fork's owner for a PR from a fork
	SHA       string    `json:"sha,omitempty"`       // the commit its branch is at
	Base      string    `json:"base,omitempty"`
	Reviewers []string  `json:"reviewers,omitempty"` // asked for: logins, and org/team for a team
	Created   time.Time `json:"created,omitzero"`
}

// Open says the PR can still be merged.
func (p *PR) Open() bool { return p != nil && p.State == "open" && !p.Merged }

// Check is a check run or a commit status on a ref.
type Check struct {
	ID         int64     `json:"id,omitempty"` // a check run's; an Actions job's for Actions
	Name       string    `json:"name"`
	Status     string    `json:"status"`               // queued, in_progress or completed
	Conclusion string    `json:"conclusion,omitempty"` // success, failure, neutral, cancelled, skipped, timed_out, action_required
	URL        string    `json:"url,omitempty"`
	Started    time.Time `json:"started,omitzero"`
	Completed  time.Time `json:"completed,omitzero"`
	Actions    bool      `json:"actions,omitempty"` // run by GitHub Actions, so its log can be read
	Suite      int64     `json:"suite,omitempty"`   // a check run's check suite: an Actions workflow run's
}

// Check states, as the Ship page shows them.
const (
	CheckPass    = "pass"
	CheckFail    = "fail"
	CheckPending = "pending"
	CheckSkipped = "skipped"
)

// State is the check in one word: pass, fail, pending or skipped.
func (c Check) State() string {
	if c.Status != "completed" {
		return CheckPending
	}
	switch c.Conclusion {
	case "success":
		return CheckPass
	case "skipped", "neutral":
		return CheckSkipped
	}
	return CheckFail
}

// NewPR is a pull request to open.
type NewPR struct {
	Title, Body, Head, Base string
	Draft                   bool
}

// Client is what Oriel asks of GitHub for the Ship page and review mirroring: the PR for a branch, opening and
// editing one, its reviewers, the checks on a ref, and its review: read, and answered as the user.
type Client interface {
	// PRForBranch is the branch's pull request: its open one, else the newest; nil when it has none. A branch on a
	// fork is named "owner:branch".
	PRForBranch(ctx context.Context, repo Repo, branch string) (*PR, error)
	CreatePR(ctx context.Context, repo Repo, pr NewPR) (*PR, error)
	// EditPR sets a PR's title and body.
	EditPR(ctx context.Context, repo Repo, number int, title, body string) (*PR, error)
	// MarkReady takes a draft PR out of draft.
	MarkReady(ctx context.Context, repo Repo, pr *PR) error
	// RequestReviewers asks people (logins) and teams (org/team) to review.
	RequestReviewers(ctx context.Context, repo Repo, number int, reviewers []string) error
	// Checks are the check runs and statuses on ref (a branch or a commit).
	Checks(ctx context.Context, repo Repo, ref string) ([]Check, error)
	// Log is an Actions check's log.
	Log(ctx context.Context, repo Repo, c Check) (string, error)

	// ReviewComments are the comments on a PR's diff and their replies, oldest first.
	ReviewComments(ctx context.Context, repo Repo, number int) ([]ReviewComment, error)
	// Reviews are a PR's submitted reviews, oldest first.
	Reviews(ctx context.Context, repo Repo, number int) ([]Review, error)
	// IssueComments are a PR's conversation, oldest first.
	IssueComments(ctx context.Context, repo Repo, number int) ([]IssueComment, error)
	// ResolvedThreads says which review threads are resolved, by their first comment's ID.
	ResolvedThreads(ctx context.Context, repo Repo, number int) (map[int64]bool, error)
	// Me is the login the client is signed in as.
	Me(ctx context.Context) (string, error)
	// ResolveThread resolves the review thread that starts with comment root, or reopens it.
	ResolveThread(ctx context.Context, repo Repo, number int, root int64, resolved bool) error
	// ReplyReview replies in the review thread of comment to.
	ReplyReview(ctx context.Context, repo Repo, number int, to int64, body string) (ReviewComment, error)
	// Comment adds a comment to a PR's conversation.
	Comment(ctx context.Context, repo Repo, number int, body string) (IssueComment, error)
	// OrgMember says whether login is a member of org, as far as the caller can see.
	OrgMember(ctx context.Context, org, login string) (bool, error)
	// People are who can be asked to review the repo's PRs: the members of the org that owns it, and its teams; for a
	// repo a user owns, its collaborators.
	People(ctx context.Context, repo Repo) ([]Person, error)
	// SearchPRs finds pull requests across GitHub: SearchMine, SearchReview.
	SearchPRs(ctx context.Context, query string) ([]Found, error)
	// ReviewQueue is the user's review queue: what asks for their review, then what they reviewed that's still open.
	ReviewQueue(ctx context.Context) ([]Asked, error)
	// PRDetails is a pull request in full; PRFiles, the files it changes.
	PRDetails(ctx context.Context, repo Repo, number int) (PRDetails, error)
	PRFiles(ctx context.Context, repo Repo, number int) ([]PRFile, error)
	// PRCommits are a pull request's commits, oldest first.
	PRCommits(ctx context.Context, repo Repo, number int) ([]PRCommit, error)
	// PRTimeline is a pull request's history, oldest first, its commits' checks rolled up.
	PRTimeline(ctx context.Context, repo Repo, number int) ([]Event, error)
	// PRReactions are a pull request's own reactions.
	PRReactions(ctx context.Context, repo Repo, number int) (Reactions, error)
	// ReactPR reacts to a pull request (ReactionNames).
	ReactPR(ctx context.Context, repo Repo, number int, content string) error
	// UnreactPR takes back the signed-in user's reaction to a pull request (ReactionNames), if they have it.
	UnreactPR(ctx context.Context, repo Repo, number int, content string) error
	// CommentReactions are the reactions on comments, by their nodes, and whether the user is among them.
	CommentReactions(ctx context.Context, nodes []string) (map[string]ReactedNode, error)
	// ReactNode adds the user's reaction (ReactionNames) to a comment's node, or takes it back.
	ReactNode(ctx context.Context, node, name string, on bool) error
	// SubmitReview submits the user's review of someone else's pull request.
	SubmitReview(ctx context.Context, repo Repo, number int, in ReviewInput) error
	// MergeState is what merging a PR now would meet; MergePR merges it, DeleteBranch deletes a branch.
	MergeState(ctx context.Context, repo Repo, number int) (MergeState, error)
	MergePR(ctx context.Context, repo Repo, number int, m Merge) error
	DeleteBranch(ctx context.Context, repo Repo, branch string) error
}

// Error is GitHub saying no: its HTTP status and message.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string {
	if e.Status == 0 {
		return "GitHub: " + e.Message // gh failed before GitHub answered
	}
	return fmt.Sprintf("GitHub: %s (HTTP %d)", e.Message, e.Status)
}

// HTTPStatus is the status it was answered with (registry.TokenRefused).
func (e *Error) HTTPStatus() int { return e.Status }

// NotFound reports whether err is, or wraps, GitHub's 404.
func NotFound(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Status == 404
}

var stamp = regexp.MustCompile(`^\d{4}-\d\d-\d\dT[\d:.]+Z\s*`)
var failing = regexp.MustCompile(`(?i)\b(fail(ed|ure)?|error|panic)\b`)

// FailLine is the line of a check's log that says what failed: the first that names a failure, with its timestamp
// cut, a runner's own "##[error]" lines last; "" for none.
func FailLine(log string) string {
	var runner string
	for _, l := range strings.Split(log, "\n") {
		l = strings.TrimSpace(stamp.ReplaceAllString(strings.TrimRight(l, "\r"), ""))
		if rest, ok := strings.CutPrefix(l, "##[error]"); ok {
			if runner == "" {
				runner = rest
			}
			continue
		}
		if !strings.HasPrefix(l, "##[") && failing.MatchString(l) {
			return l
		}
	}
	return runner
}
