//oriel:kind review

package agentrun

import "github.com/liamg/oriel/core"

// reviewed is where comment c's outgoing part stands in the review the user is writing, on thread t: "sent" once
// the review posted it, "in_review" while it's what the review would post; "" for neither.
func reviewed(se core.SessionState, t core.Thread, c core.Comment) string {
	rd, ok := core.DataOf[core.ReviewData](se)
	if !ok || t.Anchor == nil || t.Outgoing {
		return ""
	}
	var pk core.ReviewPick
	if rd.Draft != nil {
		pk = rd.Draft.Picks[string(t.ID)]
	}
	switch {
	case !pk.Uses(t, c):
		return ""
	case pk.Sent != "":
		return "sent"
	case pk.State != core.PickDrop && t.Hosted == nil:
		return "in_review"
	}
	return ""
}
