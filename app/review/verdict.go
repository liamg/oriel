package review

import (
	"slices"
	"strings"

	"github.com/liamg/oriel/app/kit/icons"
	"github.com/liamg/oriel/app/kit/markdown"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// The agent's verdict is its reply on the review's request, its first line the verdict it names, as the review pack
// asks: **Approve**, **Request changes** or **Comment**. It has its own page on the review tab and its own line in
// the navigator, marked with that verdict, or spinning while the agent reviews.

// agentSaid is the agent's last word on review se's request, and whether it has said one.
func agentSaid(se core.SessionState) (core.Thread, core.Comment, bool) {
	t, ok := reviewRequest(se)
	if !ok {
		return core.Thread{}, core.Comment{}, false
	}
	for _, cm := range slices.Backward(t.Comments) {
		if cm.Author == core.AuthorAgent && !cm.Progress && cm.Body != "" {
			return t, cm, true
		}
	}
	return t, core.Comment{}, false
}

// verdictNamed is the verdict body's first line names: approve, changes or comment; "" for none.
func verdictNamed(body string) string {
	switch strings.ToLower(strings.TrimRight(core.Summary(body), ".:!")) {
	case "approve", "approved":
		return registry.VerdictApprove
	case "request changes", "changes requested":
		return registry.VerdictChanges
	case "comment":
		return registry.VerdictComment
	}
	return ""
}

// verdictGist is what the verdict says past the line naming it: its first line of words.
func verdictGist(body string) string {
	lines := strings.SplitN(strings.TrimSpace(core.PlainMarkdown(body)), "\n", 2)
	if verdictNamed(body) != "" && len(lines) == 2 {
		return core.Summary(lines[1])
	}
	return core.Summary(body)
}

// verdictRest is the verdict's body past the line naming it, which its mark says instead.
func verdictRest(body string) string {
	if verdictNamed(body) == "" {
		return body
	}
	lines := strings.Split(strings.TrimSpace(body), "\n")
	return strings.TrimSpace(strings.Join(lines[1:], "\n"))
}

// verdictMark is a verdict's icon and tone, as the code host marks a review of it.
func verdictMark(th *theme.Resolved, verdict string) (string, render.Color) {
	switch verdict {
	case registry.VerdictApprove:
		return "approved", th.C(theme.OK)
	case registry.VerdictChanges:
		return "changes", th.C(theme.Error)
	}
	return "comment", th.C(theme.FgMuted)
}

// atIt says review se's agent is still on its review (reviewing): what the verdict shows until it's in.
func atIt(se core.SessionState) bool {
	t, ok := reviewRequest(se)
	return ok && reviewing(se, t)
}

// verdictSection is the agent's verdict in the navigator, a line: its mark and word with the gist, or a spinner while
// the agent reviews; a click opens its page.
func (x *PRReview) verdictSection(c *ui.Ctx, vc uireg.ViewCtx) {
	if vc.Session == nil {
		return
	}
	se, th := *vc.Session, c.Theme()
	_, said, ok := agentSaid(se)
	if widget.Clickable(c, "verdict", ui.Style{Dir: ui.Row, W: ui.Flex(1), Pad: ui.Insets{L: 14, R: 12, T: 2, B: 10}, Gap: 8, Cross: ui.Center,
		Label: "Open the agent's verdict", Help: readingHelp}, func(c *ui.Ctx) {
		switch {
		case ok:
			v := verdictNamed(said.Body)
			icon, tone := verdictMark(th, v)
			icons.Icon(c, x.h, "mark", icon, 14, tone)
			c.Column("text", ui.Style{W: ui.Flex(1), Gap: 3}, func(c *ui.Ctx) {
				if v != "" {
					c.Text("v", verdictLabel(v), widget.UIFont(12.5, tone))
				}
				c.Row("gist", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
					c.Text("t", verdictGist(said.Body), widget.UIFont(12, th.C(theme.FgMuted)))
				})
			})
		case atIt(se):
			widget.Busy(c, "reviewing", widget.LoadState{Phase: widget.Pending, Since: se.Created}, widget.BusyOpts{Label: "The agent is reviewing",
				Size: 11, Help: readingHelp})
		default:
			c.Text("none", "No verdict from an agent.", widget.UIFont(12, th.C(theme.FgFaint)))
		}
	}).Clicked {
		x.run("review.verdict.open", nil)
	}
}

// agentVerdict is the Verdict page's body: the agent's reply in full, under its mark, with Reply… to answer it there;
// while the agent reviews, a spinner.
func (x *PRReview) agentVerdict(c *ui.Ctx, se core.SessionState, width float32) {
	th := c.Theme()
	t, said, ok := agentSaid(se)
	if !ok {
		if atIt(se) {
			widget.Busy(c, "reviewing", widget.LoadState{Phase: widget.Pending, Since: se.Created}, widget.BusyOpts{
				Label: "The agent is reviewing the pull request", Size: 12, Help: prReviewHelp})
			return
		}
		c.Text("none", "No agent has given a verdict on this pull request.", widget.UIFont(12.5, th.C(theme.FgFaint)))
		return
	}
	reviewCard(c, "verdict", "THE AGENT'S VERDICT", ui.Flex(1), func(c *ui.Ctx) {
		if v := verdictNamed(said.Body); v != "" {
			icon, tone := verdictMark(th, v)
			c.Row("mark", ui.Style{Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
				icons.Icon(c, x.h, "i", icon, 15, tone)
				c.Text("v", verdictLabel(v), widget.UIFont(13, tone))
			})
		}
		markdown.Text(c, x.h, "body", verdictRest(said.Body), width-24, widget.UIFont(13, th.C(theme.Fg)), markdown.ForThread(se, t))
		c.Row("foot", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center, Main: ui.End}, func(c *ui.Ctx) {
			if widget.Button(c, "reply", "Reply…", widget.ButtonOpts{Ghost: true, Help: prReviewHelp}) {
				x.run("request.open", registry.Args{"thread": string(t.ID)})
			}
		})
	})
}
