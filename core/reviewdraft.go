package core

import (
	"fmt"
	"maps"
	"slices"
	"time"
)

func init() {
	RegisterEvent[ReviewDrafted]("ReviewDrafted")
}

// What the user has made of a comment a review found, for the review they'll submit.
const (
	PickKeep = "keep" // it goes in the review
	PickDrop = "drop" // it doesn't
)

// ReviewDraft is the review the user is writing of a review session's pull request: what they've made of each comment
// the review found, the summary, and the reviews they've sent.
type ReviewDraft struct {
	Picks   map[string]ReviewPick `json:"picks,omitempty"` // by the comment's thread or finding id
	Summary string                `json:"summary,omitempty"`
	// SummaryAsk is the request asking the agent to draft the summary; its answer fills Summary.
	SummaryAsk ThreadID     `json:"summaryAsk,omitempty"`
	Sent       []SentReview `json:"sent,omitempty"`
}

// ReviewPick is what the user has made of one comment.
type ReviewPick struct {
	State string `json:"state,omitempty"` // PickKeep, PickDrop; "" for not decided yet
	Body  string `json:"body,omitempty"`  // the words the author gets, when not the comment's own
	From  string `json:"from,omitempty"`  // the comment whose outgoing part Body came from
	// Upto is the last comment on the item's thread the pick has settled: an agent's outgoing part after it is the
	// item's words, over the pick's own.
	Upto     string `json:"upto,omitempty"`
	Severity string `json:"severity,omitempty"` // the user's rating, over the reviewer's
	// Rework is the thread the agent was asked to reword it in, and ReworkAt how many comments it had then: the
	// agent's next is the new wording.
	Rework   ThreadID `json:"rework,omitempty"`
	ReworkAt int      `json:"reworkAt,omitempty"`
	Sent     string   `json:"sent,omitempty"` // the text posted, once it's gone
	// Agreed is the agent's comment on an earlier thread (its take on whether the author has addressed it) the user
	// agreed with: the take stays a suggestion until they do.
	Agreed string `json:"agreed,omitempty"`
}

// SentReview is a review the user submitted.
type SentReview struct {
	Verdict  string    `json:"verdict"`
	Commit   string    `json:"commit,omitempty"`
	Comments int       `json:"comments,omitempty"`
	At       time.Time `json:"at"`
}

// Clone is a copy that shares nothing mutable with d.
func (d ReviewDraft) Clone() ReviewDraft {
	d.Picks = maps.Clone(d.Picks)
	if d.Picks == nil {
		d.Picks = map[string]ReviewPick{}
	}
	d.Sent = slices.Clone(d.Sent)
	return d
}

// ReviewDrafted sets a session's review draft whole.
type ReviewDrafted struct {
	Session SessionID   `json:"session"`
	Draft   ReviewDraft `json:"draft"`
}

func (e ReviewDrafted) Scope() SessionID { return e.Session }

func (e ReviewDrafted) Apply(s *State) error {
	se, err := s.mustSession(e.Session)
	if err != nil {
		return err
	}
	rd, ok := DataOf[ReviewData](*se)
	if !ok {
		return fmt.Errorf("%s isn't a review", e.Session)
	}
	d := e.Draft.Clone()
	rd.Draft = &d
	se.SetData(rd)
	return nil
}

// Current is where the item's words are on its thread t: the comment whose outgoing part is the newest after Upto,
// leaving out the answer to a rework request still waiting on the user; else the one Body came from. -1 when they're
// none of its comments' (the user's own words, or a finding with no outgoing part).
func (p ReviewPick) Current(t Thread) int {
	mark := -1
	if p.Upto != "" {
		mark = slices.IndexFunc(t.Comments, func(c Comment) bool { return c.ID == p.Upto })
	}
	for i := len(t.Comments) - 1; i > mark; i-- {
		if c := t.Comments[i]; c.Author == AuthorAgent && c.Outgoing != "" && !p.Reworking(t, i) {
			return i
		}
	}
	if p.From == "" {
		return -1
	}
	i := slices.IndexFunc(t.Comments, func(c Comment) bool { return c.ID == p.From })
	if i < 0 || t.Comments[i].Outgoing != p.Body {
		return -1
	}
	return i
}

// Reworking reports whether comment i of the item's thread t answers the pick's rework request, which waits on the
// user to use it or keep what they had.
func (p ReviewPick) Reworking(t Thread, i int) bool {
	return p.Rework != "" && p.Rework == t.ID && i >= p.ReworkAt
}

// Uses reports whether the pick's words are comment c's outgoing part, on the item's thread t.
func (p ReviewPick) Uses(t Thread, c Comment) bool {
	i := p.Current(t)
	return i >= 0 && t.Comments[i].ID == c.ID
}
