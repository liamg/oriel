//oriel:kind review

package review

import (
	"slices"
	"strings"

	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// outgoingPart is what a review says of the outgoing parts on its threads: they're for the PR's author, a review
// item's carry its badge, and each says whether it's the item's words.
func (x *PRReview) outgoingPart() uireg.OutgoingPart {
	return uireg.OutgoingPart{Name: "review", To: x.outgoingTo, Head: x.outgoingHead, Foot: x.outgoingFoot}
}

// outgoingTo is the reviewed PR's author, once its host has said.
func (x *PRReview) outgoingTo(session, _ string) string {
	ref, ok := x.h.Session(core.SessionID(session))
	if !ok {
		return ""
	}
	se := ref.Snapshot()
	src, ok := x.site(se)
	if reviewPR(se) == "" || !ok {
		return ""
	}
	d := x.detail(src, reviewPR(se))
	x.mu.Lock()
	defer x.mu.Unlock()
	if d.d.Request.Author == "" {
		return ""
	}
	return "@" + d.d.Request.Author
}

// outgoingItem is the review's item on thread with the comment, and whether the comment carries words for it.
func (x *PRReview) outgoingItem(session, thread, comment string) (core.SessionState, core.Thread, int, core.ReviewPick, bool) {
	ref, ok := x.h.Session(core.SessionID(session))
	if !ok {
		return core.SessionState{}, core.Thread{}, -1, core.ReviewPick{}, false
	}
	se := ref.Snapshot()
	t, ok := se.Thread(core.ThreadID(thread))
	if !ok || reviewPR(se) == "" || t.Outgoing || len(t.Comments) == 0 || t.Comments[0].Author != core.AuthorAgent || t.Anchor == nil {
		return se, t, -1, core.ReviewPick{}, false
	}
	pk, picked := x.draft(se).Picks[thread]
	if t.Hosted != nil && (!picked || pk.Sent == "") { // a code host's own thread: the mirror's to forward
		return se, t, -1, core.ReviewPick{}, false
	}
	i := slices.IndexFunc(t.Comments, func(c core.Comment) bool { return c.ID == comment && c.Outgoing != "" })
	return se, t, i, pk, i >= 0
}

// outgoingHead is the badge a review item's words go with, as the author will see it when badges are on.
func (x *PRReview) outgoingHead(c *ui.Ctx, session, thread, comment string, _ float32) {
	se, _, _, _, ok := x.outgoingItem(session, thread, comment)
	if on, _ := registry.Option[bool](x.h.Options(), optSeverityBadges, registry.At{}); !ok || !on {
		return
	}
	for _, it := range x.items(se) {
		if string(it.thread) == thread && it.severity() != "" {
			widget.Chip(c, "review.sev", it.label(), prui.SeverityTone(c.Theme(), it.severity()), "agent/reviews#outgoing")
		}
	}
}

// outgoingState is where a review item's outgoing part, comment i of its thread, stands.
func outgoingState(t core.Thread, i int, pk core.ReviewPick) string {
	cur := pk.Current(t)
	switch {
	case pk.Sent != "" && cur == i:
		return "✓ sent in your review"
	case pk.Sent != "":
		return "not sent"
	case pk.Reworking(t, i):
		return "a rewording: not in your review until you use it"
	case pk.State == core.PickDrop:
		return "dropped: not sent"
	case cur == i:
		return "✓ in your review"
	case cur < 0 && pk.Body != "":
		return "replaced by your words"
	}
	return "replaced"
}

// outgoingFoot is a review item's outgoing part's state: Edit in review for the words it has, and Use it or Keep
// original for a rewording.
func (x *PRReview) outgoingFoot(c *ui.Ctx, session, thread, comment string, _ float32) {
	th := c.Theme()
	_, t, i, pk, ok := x.outgoingItem(session, thread, comment)
	if !ok {
		return
	}
	state := outgoingState(t, i, pk)
	tone := th.C(theme.FgFaint)
	if strings.HasPrefix(state, "✓") {
		tone = th.C(theme.OK)
	}
	a := registry.Args{"id": session, "item": thread}
	c.Row("review.acts", ui.Style{Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
		c.Text("state", state, widget.MonoFont(10, tone))
		switch {
		case pk.Sent != "":
		case pk.Reworking(t, i):
			if widget.Button(c, "use", "Use it", widget.ButtonOpts{Primary: true, Tone: th.C(prui.TReviewAccent), Help: "agent/reviews#outgoing"}) {
				x.run("review.pr.rework.accept", a)
			}
			if widget.Button(c, "keep", "Keep original", widget.ButtonOpts{Ghost: true, Help: "agent/reviews#outgoing"}) {
				x.run("review.pr.rework.discard", a)
			}
		case pk.Current(t) == i:
			if widget.Button(c, "edit", "Edit in review ↗", widget.ButtonOpts{Ghost: true, Help: "agent/reviews#outgoing"}) {
				x.run("review.pr.edit", a)
				x.run("review.send.open", registry.Args{"id": session})
			}
		}
	})
}
