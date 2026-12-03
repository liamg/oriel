package github

import (
	"cmp"
	"context"
	"time"
)

// The types of a pull request's timeline events, as GitHub's GraphQL names them; EventOpened is Oriel's, for the PR
// itself.
const (
	EventOpened      = "Opened"
	EventCommit      = "PullRequestCommit"
	EventReview      = "PullRequestReview"
	EventComment     = "IssueComment"
	EventReady       = "ReadyForReviewEvent"
	EventDraft       = "ConvertToDraftEvent"
	EventRenamed     = "RenamedTitleEvent"
	EventClosed      = "ClosedEvent"
	EventReopened    = "ReopenedEvent"
	EventMerged      = "MergedEvent"
	EventForcePushed = "HeadRefForcePushedEvent"
)

// Event is something that happened on a pull request, as its timeline tells it.
type Event struct {
	Type   string    `json:"type"`
	Actor  string    `json:"actor,omitempty"` // a commit's: its author's login, else their name
	At     time.Time `json:"at,omitzero"`
	URL    string    `json:"url,omitempty"`
	State  string    `json:"state,omitempty"`  // a review's: ReviewApproved…
	SHA    string    `json:"sha,omitempty"`    // a commit's; a force push's new head
	Text   string    `json:"text,omitempty"`   // a commit's headline, a retitle's new title, a merge's base
	CI     string    `json:"ci,omitempty"`     // a commit's checks rolled up: SUCCESS, FAILURE, ERROR, PENDING…; "" for none
	CIAt   time.Time `json:"ciAt,omitzero"`    // when the last of them finished
	Failed int       `json:"failed,omitempty"` // how many of them failed
}

// timelineQuery reads a PR and its last hundred timeline events of the types Oriel shows, each commit with its checks
// rolled up: one call for the whole history.
const timelineQuery = `query PRTimeline($owner: String!, $name: String!, $number: Int!) { repository(owner: $owner, name: $name) { pullRequest(number: $number) {
url createdAt author { login } baseRefName
timelineItems(last: 100, itemTypes: [PULL_REQUEST_COMMIT, PULL_REQUEST_REVIEW, ISSUE_COMMENT, READY_FOR_REVIEW_EVENT, CONVERT_TO_DRAFT_EVENT, RENAMED_TITLE_EVENT, CLOSED_EVENT, REOPENED_EVENT, MERGED_EVENT, HEAD_REF_FORCE_PUSHED_EVENT]) { nodes {
__typename
... on PullRequestCommit { url commit { oid messageHeadline committedDate author { name user { login } } statusCheckRollup { state contexts(first: 100) { nodes { __typename ... on CheckRun { conclusion completedAt } ... on StatusContext { state createdAt } } } } } }
... on PullRequestReview { author { login } state submittedAt url }
... on IssueComment { author { login } createdAt url }
... on ReadyForReviewEvent { actor { login } createdAt }
... on ConvertToDraftEvent { actor { login } createdAt }
... on RenamedTitleEvent { actor { login } createdAt currentTitle }
... on ClosedEvent { actor { login } createdAt }
... on ReopenedEvent { actor { login } createdAt }
... on MergedEvent { actor { login } createdAt mergeRefName commit { oid } }
... on HeadRefForcePushedEvent { actor { login } createdAt afterCommit { oid } }
} } } } }`

type timelineNode struct {
	Type   string    `json:"__typename"`
	URL    string    `json:"url"`
	Actor  *login    `json:"actor"`
	Author *login    `json:"author"`
	At     time.Time `json:"createdAt"`
	Sub    time.Time `json:"submittedAt"`
	State  string    `json:"state"`
	Title  string    `json:"currentTitle"`
	Base   string    `json:"mergeRefName"`
	After  *struct {
		OID string `json:"oid"`
	} `json:"afterCommit"`
	Commit *struct {
		OID      string    `json:"oid"`
		Headline string    `json:"messageHeadline"`
		Date     time.Time `json:"committedDate"`
		Author   struct {
			Name string `json:"name"`
			User *login `json:"user"`
		} `json:"author"`
		Rollup *struct {
			State    string `json:"state"`
			Contexts struct {
				Nodes []struct {
					Type       string    `json:"__typename"`
					Conclusion string    `json:"conclusion"`
					Completed  time.Time `json:"completedAt"`
					State      string    `json:"state"`
					Created    time.Time `json:"createdAt"`
				} `json:"nodes"`
			} `json:"contexts"`
		} `json:"statusCheckRollup"`
	} `json:"commit"`
}

// PRTimeline is a pull request's history, oldest first: its opening, then its timeline's commits (each with its
// checks), reviews, comments, draft and ready, retitles, force pushes, closes, reopens and merge.
func (a API) PRTimeline(ctx context.Context, repo Repo, number int) ([]Event, error) {
	var out struct {
		Data struct {
			Repository struct {
				PR *struct {
					URL     string    `json:"url"`
					Created time.Time `json:"createdAt"`
					Author  *login    `json:"author"`
					Items   struct {
						Nodes []timelineNode `json:"nodes"`
					} `json:"timelineItems"`
				} `json:"pullRequest"`
			} `json:"repository"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	in := map[string]any{"query": timelineQuery, "variables": map[string]any{"owner": repo.Owner, "name": repo.Name, "number": number}}
	if err := a.T.Do(ctx, "POST", "graphql", in, &out); err != nil {
		return nil, err
	}
	if len(out.Errors) > 0 {
		return nil, &Error{Status: 422, Message: out.Errors[0].Message}
	}
	pr := out.Data.Repository.PR
	if pr == nil {
		return nil, &Error{Status: 404, Message: "no such pull request"}
	}
	events := []Event{{Type: EventOpened, Actor: loginOf(pr.Author), At: pr.Created, URL: pr.URL}}
	for _, n := range pr.Items.Nodes {
		events = append(events, n.event())
	}
	return events, nil
}

func loginOf(l *login) string {
	if l == nil {
		return ""
	}
	return l.Login
}

// event is a timeline node as an Event.
func (n timelineNode) event() Event {
	e := Event{Type: n.Type, Actor: cmp.Or(loginOf(n.Actor), loginOf(n.Author)), At: n.At, URL: n.URL, State: n.State}
	switch n.Type {
	case EventReview:
		e.At = n.Sub
	case EventRenamed:
		e.Text = n.Title
	case EventMerged:
		e.Text = n.Base
	case EventForcePushed:
		if n.After != nil {
			e.SHA = n.After.OID
		}
	case EventCommit:
		if c := n.Commit; c != nil {
			e.SHA, e.Text, e.At, e.Actor = c.OID, c.Headline, c.Date, cmp.Or(loginOf(c.Author.User), c.Author.Name)
			if r := c.Rollup; r != nil {
				e.CI = r.State
				for _, x := range r.Contexts.Nodes {
					done := x.Completed
					failed := x.Conclusion != "" && x.Conclusion != "SUCCESS" && x.Conclusion != "NEUTRAL" && x.Conclusion != "SKIPPED"
					if x.Type == "StatusContext" {
						done, failed = x.Created, x.State == "FAILURE" || x.State == "ERROR"
					}
					if failed {
						e.Failed++
					}
					if done.After(e.CIAt) {
						e.CIAt = done
					}
				}
			}
		}
	}
	return e
}
