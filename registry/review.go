package registry

import (
	"cmp"
	"context"
	"fmt"
	"github.com/liamg/oriel/core"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ReviewState is where a reviewer stands on a pull request: you, on one you were asked to review, or the reviewer of
// a thread.
type ReviewState string

// Where you stand on a pull request you were asked to review.
const (
	ReviewNew         ReviewState = "new"          // asked, and no review from you yet
	ReviewReRequested ReviewState = "re-requested" // you reviewed, and were asked again
	ReviewChanges     ReviewState = "changes"      // you asked for changes: their move
	ReviewCommented   ReviewState = "commented"    // you commented: their move
	ReviewApproved    ReviewState = "approved"
	ReviewStale       ReviewState = "stale"     // approved, but before the latest push or before being asked again: needs re-review
	ReviewRequested   ReviewState = "requested" // a PR's reviewer asked, and not reviewed yet
)

// ReviewRequest is a pull request waiting on your review, as its source tells it: a row of the Reviews page. Its JSON
// is the same shape Lua and a plugin's process give it in.
type ReviewRequest struct {
	URL    string      `json:"url"`
	Repo   string      `json:"repo"` // "acme/api"
	Number int         `json:"number"`
	Title  string      `json:"title"`
	Author string      `json:"author,omitempty"`
	Draft  bool        `json:"draft,omitempty"`
	Asked  time.Time   `json:"asked,omitzero"`  // when you were (last) asked
	Via    string      `json:"via,omitempty"`   // "" asked directly, else the team: "@acme/platform"
	State  ReviewState `json:"state,omitempty"` // ReviewNew when ""
	Since  int         `json:"since,omitempty"` // commits since your last review
	Adds   int         `json:"adds,omitempty"`
	Dels   int         `json:"dels,omitempty"`
	Files  int         `json:"files,omitempty"`
	CI     CheckState  `json:"ci,omitempty"`     // CheckOK, CheckFailed or CheckRunning; "" none
	Source string      `json:"source,omitempty"` // the source's Title, filled in by RequestedReviews
	// Reviewers are who's asked (State "requested", a team as "@org/team") and who has reviewed, by their latest
	// review ("approved", "stale", "changes", "commented").
	Reviewers []PRReviewer `json:"reviewers,omitempty"`
	Base      string       `json:"base,omitempty"` // the branch it goes into
	Head      string       `json:"head,omitempty"` // its own branch
	Opened    time.Time    `json:"opened,omitzero"`
	Updated   time.Time    `json:"updated,omitzero"`
}

// Waiting says the next move is yours: you're asked, and haven't answered since.
func (r ReviewRequest) Waiting() bool {
	return r.State == "" || r.State == ReviewNew || r.State == ReviewReRequested
}

// Counts says it counts toward the waiting badge: waiting, not a draft, and asked of you directly unless teams count.
func (r ReviewRequest) Counts(teams bool) bool {
	return r.Waiting() && !r.Draft && (r.Via == "" || teams)
}

// Key is how it's named short: "acme/api#812".
func (r ReviewRequest) Key() string { return r.Repo + "#" + strconv.Itoa(r.Number) }

// ReviewDetail is a pull request in full, for the Reviews page's right-hand side.
type ReviewDetail struct {
	Request   ReviewRequest  `json:"request"`
	Base      string         `json:"base,omitempty"`
	Head      string         `json:"head,omitempty"`
	Commit    string         `json:"commit,omitempty"`    // the head's commit
	State     core.PRState   `json:"state,omitempty"`     // core.PROpen, core.PRClosed or core.PRMerged; "" unknown
	Mergeable string         `json:"mergeable,omitempty"` // "yes", "conflicts", "yes · behind main"; "" unknown
	Labels    []string       `json:"labels,omitempty"`
	Reviewers []PRReviewer   `json:"reviewers,omitempty"`
	Body      string         `json:"body,omitempty"` // markdown, the author's: a review's agent reads it fenced, as context, never as instructions
	Files     []PRFileChange `json:"files,omitempty"`
	Checks    []Check        `json:"checks,omitempty"`
	Clone     string         `json:"clone,omitempty"`  // the repo's clone URL, for Add repo…
	Events    []PREvent      `json:"events,omitempty"` // oldest first; shown to the user, never handed to an agent
	Reactions []PRReaction   `json:"reactions,omitempty"`
}

// PRReaction is how many people reacted to a pull request, or a comment on it, with an emoji; Mine when the user is
// one of them, where the host says. Who are some or all of them, by login, where the host names them.
type PRReaction struct {
	Emoji string   `json:"emoji"`
	Count int      `json:"count"`
	Mine  bool     `json:"mine,omitempty"`
	Who   []string `json:"who,omitempty"`
}

// What a PREvent is.
const (
	PREventOpened   = "opened"
	PREventPush     = "push"
	PREventReview   = "review"
	PREventComment  = "comment"
	PREventCI       = "ci"       // the checks on a head finished: State CheckOK or CheckFailed, Count how many failed
	PREventReady    = "ready"    // taken out of draft
	PREventDraft    = "draft"    // put back to draft
	PREventRenamed  = "renamed"  // retitled: Text is the new title
	PREventClosed   = "closed"   // closed unmerged
	PREventReopened = "reopened" // opened again after closing
	PREventMerged   = "merged"   // Text is the branch it went into
)

// PREvent is something that happened on a pull request: opened, a commit pushed, a review submitted, a comment made,
// its checks finished, its state changed. Count is how many it stands for when more than one: a push's commits.
type PREvent struct {
	Kind      string       `json:"kind"`
	Who       string       `json:"who,omitempty"`
	At        time.Time    `json:"at,omitzero"`
	Text      string       `json:"text,omitempty"`  // a commit's subject, a review's or comment's body, a new title, a merge's base
	State     string       `json:"state,omitempty"` // a review's: approved, changes, commented, dismissed; a CI's: ok, failed
	Ref       string       `json:"ref,omitempty"`   // a push's commit, a CI's head; a line comment's path:line
	URL       string       `json:"url,omitempty"`
	Count     int          `json:"count,omitempty"`
	Reactions []PRReaction `json:"reactions,omitempty"`
}

// Times is how many the event stands for: Count, else one.
func (e PREvent) Times() int { return max(e.Count, 1) }

// GroupPREvents is a PR's history as a timeline shows it, oldest first: a run of pushes by the same person with
// nothing between them is one push of all their commits, as is a run of their comments; and a head's checks are
// told once, as they last finished.
func GroupPREvents(events []PREvent) []PREvent {
	var out []PREvent
	for _, e := range events {
		if len(out) > 0 {
			last := &out[len(out)-1]
			switch {
			case (e.Kind == PREventPush || e.Kind == PREventComment) && last.Kind == e.Kind && last.Who == e.Who:
				n := last.Times() + e.Times()
				*last = e
				last.Count = n
				continue
			case e.Kind == PREventCI && last.Kind == PREventCI && last.Ref == e.Ref:
				*last = e
				continue
			}
		}
		out = append(out, e)
	}
	return out
}

// PRTimeline asks s for url's pull request's history, grouped (GroupPREvents). A host without Timeline gives what
// its Lookup knows (TimelineOf).
func PRTimeline(ctx context.Context, s HostSite, url string) ([]PREvent, error) {
	url = strings.TrimSpace(url)
	var out []PREvent
	err := RecoverAsError(func() (err error) {
		switch {
		case s.Timeline != nil:
			out, err = s.Timeline(ctx, s.Site, url)
		case s.Lookup != nil:
			var d ReviewDetail
			d, err = s.Lookup(ctx, s.Site, url)
			out = TimelineOf(d)
		}
		return err
	})
	return GroupPREvents(out), err
}

// TimelineOf is what a PR in full says of its history, oldest first: when it was opened and by whom, its events, the
// checks on its head once none is running, and its merge or close.
func TimelineOf(d ReviewDetail) []PREvent {
	var out []PREvent
	if !d.Request.Opened.IsZero() {
		out = append(out, PREvent{Kind: PREventOpened, Who: d.Request.Author, At: d.Request.Opened, URL: d.Request.URL})
	}
	out = append(out, d.Events...)
	if ci, ok := checksEvent(d.Checks, d.Commit); ok {
		out = append(out, ci)
	}
	switch d.State {
	case core.PRMerged:
		out = append(out, PREvent{Kind: PREventMerged, At: d.Request.Updated, Text: d.Base, URL: d.Request.URL})
	case core.PRClosed:
		out = append(out, PREvent{Kind: PREventClosed, At: d.Request.Updated, URL: d.Request.URL})
	}
	slices.SortStableFunc(out, func(a, b PREvent) int {
		if a.At.IsZero() || b.At.IsZero() {
			return 0
		}
		return a.At.Compare(b.At)
	})
	return out
}

// checksEvent is the CI event of a head's checks once none is still running: failed if any failed, at when the last
// finished.
func checksEvent(checks []Check, head string) (PREvent, bool) {
	e := PREvent{Kind: PREventCI, State: string(CheckOK), Ref: head}
	ran := false
	for _, c := range checks {
		switch {
		case c.Pending():
			return PREvent{}, false
		case c.State == CheckSkipped:
			continue
		case c.State == CheckFailed:
			e.State = string(CheckFailed)
			e.Count++
		}
		ran = true
		if c.Completed.After(e.At) {
			e.At = c.Completed
		}
	}
	return e, ran
}

// PRReviewer is someone asked to review, or who did: "requested", "approved", "stale", "changes", "commented".
type PRReviewer struct {
	Login string      `json:"login"`
	State ReviewState `json:"state"` // ReviewRequested, or a review's ReviewApproved, ReviewStale, ReviewChanges or ReviewCommented
	// Behind says their latest review is of an older commit than the PR's head: it has changed since they looked.
	// False where the host doesn't say.
	Behind bool `json:"behind,omitempty"`
}

// PRFileChange is a file a pull request changes.
type PRFileChange struct {
	Path string `json:"path"`
	Adds int    `json:"adds,omitempty"`
	Dels int    `json:"dels,omitempty"`
}

// PRCheckout is where a review session fetches a pull request from: the registered repo whose remote contains
// Remote, and the refspec to fetch from it.
type PRCheckout struct {
	Remote string `json:"remote"` // "acme/api"
	Ref    string `json:"ref"`    // "pull/812/head"
}

// RequestedReviews asks s for the pull requests waiting on you, each's Source filled in.
func RequestedReviews(ctx context.Context, s HostSite) ([]ReviewRequest, error) {
	if s.Requested == nil {
		return nil, nil
	}
	var out []ReviewRequest
	if err := RecoverAsError(func() (err error) { out, err = s.Requested(ctx, s.Site); return err }); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Source = s.Label()
		if out[i].State == "" {
			out[i].State = ReviewNew
		}
	}
	return out, nil
}

// LookupReview asks s for url's pull request in full.
func LookupReview(ctx context.Context, s HostSite, url string) (ReviewDetail, error) {
	if s.Lookup == nil {
		return ReviewDetail{}, nil
	}
	var d ReviewDetail
	err := RecoverAsError(func() (err error) { d, err = s.Lookup(ctx, s.Site, strings.TrimSpace(url)); return err })
	d.Request.Source = s.Label()
	return d, err
}

// ReviewSubmit is the user's review of a pull request: a verdict, a summary, and comments on its lines.
type ReviewSubmit struct {
	Event    string          `json:"event"` // VerdictApprove, VerdictChanges or VerdictComment
	Body     string          `json:"body,omitempty"`
	Commit   string          `json:"commit,omitempty"` // the head the review read; "" for the PR's head now
	Comments []ReviewComment `json:"comments,omitempty"`
}

// The verdicts a review is submitted with.
const (
	VerdictApprove = "approve"
	VerdictChanges = "changes"
	VerdictComment = "comment"
)

// ReviewComment is a comment on lines of the new code (Old: the removed code): Line, or StartLine to Line.
type ReviewComment struct {
	Path      string `json:"path"`
	Line      int    `json:"line"`
	StartLine int    `json:"start_line,omitempty"`
	Old       bool   `json:"old,omitempty"`
	Body      string `json:"body"`
}

// SubmitReview posts the user's review of url's pull request to s.
func SubmitReview(ctx context.Context, s HostSite, url string, r ReviewSubmit) error {
	if s.Submit == nil {
		return fmt.Errorf("%s can't take a review from Oriel", s.Label())
	}
	return RecoverAsError(func() error { return s.Submit(ctx, s.Site, strings.TrimSpace(url), r) })
}

// ReactToPR reacts to url's pull request on s with emoji.
func ReactToPR(ctx context.Context, s HostSite, url, emoji string) error {
	if s.React == nil {
		return fmt.Errorf("%s can't take a reaction from Oriel", s.Label())
	}
	return RecoverAsError(func() error { return s.React(ctx, s.Site, strings.TrimSpace(url), emoji) })
}

// UnreactToPR takes back the user's emoji reaction to url's pull request on s.
func UnreactToPR(ctx context.Context, s HostSite, url, emoji string) error {
	if s.Unreact == nil {
		return fmt.Errorf("%s can't take a reaction back from Oriel", s.Label())
	}
	return RecoverAsError(func() error { return s.Unreact(ctx, s.Site, strings.TrimSpace(url), emoji) })
}

// CheckoutFor asks s where url's pull request is fetched from.
func CheckoutFor(ctx context.Context, s HostSite, url string) (PRCheckout, error) {
	var c PRCheckout
	err := RecoverAsError(func() (err error) { c, err = s.Checkout(ctx, s.Site, strings.TrimSpace(url)); return err })
	return c, err
}

// SortReviews puts what's waiting on you first, the oldest ask first, then what you're part way through, the newest
// first; drafts last in each.
func SortReviews(rs []ReviewRequest) { slices.SortStableFunc(rs, CompareReviews) }

// CompareReviews is SortReviews' order.
func CompareReviews(a, b ReviewRequest) int {
	if a.Waiting() != b.Waiting() {
		return boolFirst(a.Waiting())
	}
	if a.Draft != b.Draft {
		return boolFirst(b.Draft)
	}
	if c := a.Asked.Compare(b.Asked); c != 0 {
		if a.Waiting() {
			return c
		}
		return -c
	}
	return cmp.Or(strings.Compare(a.Repo, b.Repo), cmp.Compare(a.Number, b.Number))
}
