package prui

import (
	"strings"

	"github.com/liamg/oriel/app/kit/markdown"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// TOutgoingBg is the fill of a comment's outgoing part: the words for the other side of a pull request.
var TOutgoingBg = theme.Declare("review.outgoing.bg", "alpha(violet, 4%)")

// CommentParts are a comment as it's drawn: the note to the user, and the words for the other side of the pull
// request. A draft with no outgoing part is all words for them.
func CommentParts(cm core.Comment) (note, outgoing string) {
	if cm.Outgoing == "" && cm.Draft {
		return "", cm.Body
	}
	return cm.Body, cm.Outgoing
}

// CommentOpts say how CommentBody draws a comment.
type CommentOpts struct {
	Font     ui.TextStyle
	ReadOnly bool // no feet: the line popover's
}

// CommentBody draws a comment's body: its note to the user as markdown, then its outgoing part in a card of its own.
func CommentBody(c *ui.Ctx, r registry.Registry, se core.SessionState, t core.Thread, cm core.Comment, width float32, o CommentOpts) {
	note, out := CommentParts(cm)
	if note != "" || out == "" {
		markdown.Text(c, r, "body", note, width, o.Font, markdown.ForThread(se, t))
	}
	if out != "" {
		Outgoing(c, r, se, t, cm, out, width, o)
	}
}

// Outgoing draws a comment's outgoing part: who it's for, the words, and what each OutgoingPart draws of it.
func Outgoing(c *ui.Ctx, r registry.Registry, se core.SessionState, t core.Thread, cm core.Comment, words string, width float32, o CommentOpts) {
	th := c.Theme()
	session, thread := string(se.ID), string(t.ID)
	inner := width - 2 - 20
	c.Row("outgoing", ui.Style{W: ui.Px(width), Fill: th.C(TOutgoingBg), Radius: 4, Role: ui.RoleGroup, Label: "What's posted", Help: "agent/reviews#outgoing"}, func(c *ui.Ctx) {
		c.Box("edge", ui.Style{W: ui.Px(2), H: ui.Flex(1), Fill: th.C(TReviewAccent)}, nil)
		c.Column("in", ui.Style{W: ui.Px(width - 2), Pad: ui.PadXY(10, 8), Gap: 6}, func(c *ui.Ctx) {
			c.Text("for", strings.ToUpper(OutgoingFor(r, se, t)), widget.MonoFont(9.5, th.C(TReviewAccent)))
			uireg.DrawOutgoingHeads(r, c, session, thread, cm.ID, inner)
			markdown.Text(c, r, "words", words, inner, o.Font, markdown.ForThread(se, t))
			if !o.ReadOnly {
				uireg.DrawOutgoingFeet(r, c, session, thread, cm.ID, inner)
			}
		})
	})
}

// OutgoingFor is who a thread's outgoing parts go to, as their kicker says it: "for @alice", else the author in a
// pull request's review and the reviewer on your own.
func OutgoingFor(r registry.Registry, se core.SessionState, t core.Thread) string {
	review := registry.Can(r, se.Kind, core.CommentsInDiff)
	switch to := uireg.OutgoingTo(r, string(se.ID), string(t.ID)); {
	case to != "":
		return "for " + to
	case !review && t.Hosted != nil && t.Hosted.Reviewer != "":
		return "for @" + t.Hosted.Reviewer
	case review:
		return "for the author"
	}
	return "for the reviewer"
}
