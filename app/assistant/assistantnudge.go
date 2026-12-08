package assistant

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/liamg/oriel/conversation"
	"github.com/liamg/oriel/registry"
)

// The review nudge: with reviews waiting on the user and none of theirs gone in for assistant.reviews.nudge minutes,
// Ori names the one to do first, who asked and how many wait. Written in code, from the Reviews page's list: no turn.

const momentReviewWait momentKind = "reviews waiting"

type reviewNudge struct {
	waiting map[string]bool // the requests waiting at the last read, by URL
	done    time.Time       // when one last left the list (reviewed, or gone), or the first read
	said    time.Time
}

// nudgeReviews takes a read of the Reviews page's list, and nudges when it's due.
func (x *Assistant) nudgeReviews(reqs []registry.ReviewRequest, read bool) {
	if !read {
		return
	}
	n, now := &x.nudge, x.h.Clock().Now()
	var wait []registry.ReviewRequest
	still := map[string]bool{}
	for _, r := range reqs {
		if r.Waiting() && !r.Draft {
			wait, still[r.URL] = append(wait, r), true
		}
	}
	for url := range n.waiting {
		if !still[url] {
			n.done = now
		}
	}
	if n.waiting == nil {
		n.done = now
	}
	n.waiting = still
	every := time.Duration(x.optInt("assistant.reviews.nudge")) * time.Minute
	if every <= 0 || !x.remarking() || len(wait) == 0 || now.Sub(n.done) < every || now.Sub(n.said) < every {
		return
	}
	n.said = now
	slices.SortStableFunc(wait, reviewFirst)
	x.sayNudge(nudgeText(wait, now), wait[0])
}

// reviewFirst orders requests by which to do first: asked of you directly, then asked again, then the longest waiting.
func reviewFirst(a, b registry.ReviewRequest) int {
	rank := func(r registry.ReviewRequest) int {
		k := 0
		if r.Via != "" {
			k += 2
		}
		if r.State != registry.ReviewReRequested {
			k++
		}
		return k
	}
	return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(asked(a).UnixNano(), asked(b).UnixNano()))
}

func asked(r registry.ReviewRequest) time.Time { return cmp.Or(r.Asked, r.Opened) }

func nudgeText(wait []registry.ReviewRequest, now time.Time) string {
	r := wait[0]
	who := cmp.Or(r.Author, "Someone")
	if r.Via != "" {
		who += " (via " + r.Via + ")"
	}
	text := fmt.Sprintf("**%s** wants your review of **%s**: %s", who, r.Key(), clipLine(r.Title, 100))
	if a := asked(r); !a.IsZero() {
		text += ", waiting " + waitWords(now.Sub(a))
	}
	text += "."
	if len(wait) > 1 {
		text += fmt.Sprintf(" %d reviews wait on you in all.", len(wait))
	}
	return text
}

// waitWords is how long something's waited, roughly: "40 minutes", "3 hours", "4 days".
func waitWords(d time.Duration) string {
	switch {
	case d < 2*time.Hour:
		return fmt.Sprintf("%d minutes", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d hours", int(d.Hours()))
	}
	return fmt.Sprintf("%d days", int(d.Hours()/24))
}

// sayNudge files the nudge under r's topic and queues its bubble, with a button to review it.
func (x *Assistant) sayNudge(text string, r registry.ReviewRequest) {
	now := x.h.Clock().Now()
	id := x.topicFor([]moment{{Kind: momentReviewWait, Name: r.Key(), URL: r.URL, Text: text, At: now}})
	if tp := x.topic(id); tp != nil {
		tp.Lines = append(tp.Lines, topicLine{At: now, Text: text})
	}
	x.saveTopics()
	x.queueBubble(bubble{text: text, at: now, topic: id, prio: prioNews,
		items: []conversation.Item{toolItem(fmt.Sprintf("Review #%d", r.Number), r.Title, "review_pr", map[string]any{"pr": r.URL})}})
}
