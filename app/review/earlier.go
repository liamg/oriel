package review

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

const earlierHelp = "agent/reviews#earlier"

// foldResolvedAt is how many resolved earlier threads show unfolded; past it they fold under one line.
const foldResolvedAt = 3

// earlierThread is one of your comments from an earlier round of the review, and where it stands on its code host now:
// posted from this review or left there before it began.
type earlierThread struct {
	sentItem
	reply  core.Comment // the author's latest reply, if any
	take   core.Comment // the agent's latest word on it since it was posted, if any
	agreed bool         // you agreed with take
}

func (e earlierThread) resolved() bool {
	return e.linked && (e.thread.Status == core.ThreadResolved || e.thread.Hosted.Resolved)
}

// place is where the thread is: its line in the PR's head now, as its host says, else the line it was left on.
func (e earlierThread) place() string {
	a := e.thread.Anchor
	line := a.Line
	if e.linked && e.thread.Hosted.Line > 0 {
		line = e.thread.Hosted.Line
	}
	return fmt.Sprintf("%s:%d", a.File, line)
}

// earlierThreads are your comments from earlier rounds, open ones first: the review's own once posted, and those you
// left on the PR's lines on its code host before; resolved ones are kept, never hidden.
func earlierThreads(se core.SessionState, d core.ReviewDraft) []earlierThread {
	var out []earlierThread
	for _, t := range se.Threads {
		g := t.Hosted
		if g == nil || g.Key == "" || t.Anchor == nil || len(t.Comments) == 0 || t.Status == core.ThreadDismissed {
			continue
		}
		first, pk := t.Comments[0], d.Picks[string(t.ID)]
		if pk.Sent == "" && !first.Mine && first.Author != core.AuthorAgent && first.Author != core.AuthorYou {
			continue // another reviewer's: the Conversation's
		}
		e := earlierThread{sentItem: sentItem{thread: t, posted: cmp.Or(pk.Sent, first.Body), linked: true}}
		for _, c := range t.Comments[1:] {
			switch {
			case c.Author == core.AuthorHost && !c.Mine && c.Name != g.Reviewer:
				e.reply = c
			case c.Author == core.AuthorAgent && !c.Progress:
				e.take = c
			}
		}
		e.agreed = e.take.ID != "" && pk.Agreed == e.take.ID
		out = append(out, e)
	}
	hosted := len(out)
	for _, s := range sentItems(se, d) {
		posted := strings.TrimSpace(s.posted)
		back := slices.ContainsFunc(out[:hosted], func(e earlierThread) bool { return strings.Contains(e.thread.Comments[0].Body, posted) })
		if s.linked || back {
			continue // a finding posted comes back as a thread of its own
		}
		out = append(out, earlierThread{sentItem: s})
	}
	slices.SortStableFunc(out, func(a, b earlierThread) int {
		return cmp.Or(compareBool(a.resolved(), b.resolved()), strings.Compare(a.thread.Anchor.File, b.thread.Anchor.File), cmp.Compare(a.thread.Anchor.Line, b.thread.Anchor.Line))
	})
	return out
}

// takeOf is an agent's take on an earlier thread: its verdict, as its first line says (looks addressed, still stands),
// and why.
func takeOf(body string) (verdict, why string) {
	body = strings.TrimSpace(body)
	for _, v := range []string{"Looks addressed", "Still stands"} {
		head := "**" + v + ":**"
		if len(body) >= len(head) && strings.EqualFold(body[:len(head)], head) {
			return strings.ToLower(v), core.Summary(body[len(head):])
		}
	}
	return "", core.Summary(body)
}

// earlier is your threads from earlier rounds: each with where it stands, the author's latest reply and the agent's
// take, which stays a suggestion until you agree; resolved ones after the rest, folded when there are many.
func (x *PRReview) earlier(c *ui.Ctx, se core.SessionState, width float32) {
	items := earlierThreads(se, x.draft(se))
	if len(items) == 0 {
		return
	}
	n := 0
	for _, e := range items {
		if e.resolved() {
			n++
		}
	}
	title := fmt.Sprintf("EARLIER THREADS  %d", len(items))
	if n > 0 {
		title += fmt.Sprintf(" · %d resolved", n)
	}
	f := x.form(se.ID)
	c.Column("earlier", ui.Style{W: ui.Flex(1), Role: ui.RoleGroup, Label: "Earlier threads", Help: earlierHelp}, func(c *ui.Ctx) {
		reviewCard(c, "card", title, ui.Flex(1), func(c *ui.Ctx) {
			for _, e := range items {
				if e.resolved() && n > foldResolvedAt && !f.showResolved {
					continue
				}
				x.earlierRow(c, se, e, width)
			}
			if n <= foldResolvedAt {
				return
			}
			label := fmt.Sprintf("Show %d resolved", n)
			if f.showResolved {
				label = "Hide resolved"
			}
			if widget.Link(c, "fold", label, earlierHelp) {
				f.showResolved = !f.showResolved
			}
		})
	})
}

// earlierRow is one earlier thread: where it stands and where, what you said, the author's latest reply, and the
// agent's take with Agree and Reply.
func (x *PRReview) earlierRow(c *ui.Ctx, se core.SessionState, e earlierThread, width float32) {
	th := c.Theme()
	t := e.thread
	c.Column(t.ID, ui.Style{W: ui.Flex(1), Gap: 4}, func(c *ui.Ctx) {
		c.Row("head", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
			state := sentState(e.sentItem)
			widget.Chip(c, "st", state, sentTone(th, state), earlierHelp)
			if state == "resolved" && t.Hosted.Outdated {
				widget.Chip(c, "moved", "code changed", sentTone(th, "code changed"), earlierHelp)
			}
			if widget.Link(c, "at", e.place(), earlierHelp) {
				x.openEarlier(se, e)
			}
			c.Row("t", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
				c.Text("t", cmp.Or(t.Title, firstWords(e.posted)), widget.UIFont(12.5, th.C(theme.Fg)))
			})
			if widget.Button(c, "code", "Jump to code", widget.ButtonOpts{Ghost: true, Help: earlierHelp}) {
				x.run("diff.open", registry.Args{"root": reviewDir(se, t.Anchor.Project), "file": t.Anchor.File, "line": t.Anchor.Line, "side": t.Anchor.Side})
			}
		})
		indent := ui.Insets{L: 12}
		if e.reply.ID != "" {
			c.Row("reply", ui.Style{W: ui.Flex(1), Pad: indent, Clip: true}, func(c *ui.Ctx) {
				c.Text("t", cmp.Or(e.reply.Name, "the author")+": "+core.Summary(e.reply.Body), widget.UIFont(12, th.C(theme.FgMuted)))
			})
		}
		if e.take.ID != "" {
			x.earlierTake(c, se, e, indent)
		}
	})
}

// earlierTake is the agent's take on an earlier thread, a suggestion: Agree keeps your agreement in the review, and
// Reply opens the thread, where you can answer or reopen it.
func (x *PRReview) earlierTake(c *ui.Ctx, se core.SessionState, e earlierThread, indent ui.Insets) {
	th := c.Theme()
	verdict, why := takeOf(e.take.Body)
	tone := th.C(theme.FgMuted)
	switch verdict {
	case "looks addressed":
		tone = th.C(theme.OK)
	case "still stands":
		tone = th.C(theme.Warn)
	}
	a := registry.Args{"id": string(se.ID), "thread": string(e.thread.ID)}
	c.Row("take", ui.Style{W: ui.Flex(1), Pad: indent, Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
		widget.Chip(c, "who", strings.TrimSuffix("agent: "+verdict, ": "), tone, earlierHelp)
		c.Row("t", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) { c.Text("t", why, widget.UIFont(12, th.C(theme.Fg))) })
		if e.agreed {
			c.Text("agreed", "You agreed", widget.MonoFont(10.5, th.C(theme.FgFaint)))
			if widget.Button(c, "undo", "Undo", widget.ButtonOpts{Ghost: true, Help: earlierHelp}) {
				x.run("review.pr.assessment.reset", a)
			}
		} else if widget.Button(c, "agree", "Agree", widget.ButtonOpts{Help: earlierHelp}) {
			x.run("review.pr.assessment.accept", a)
		}
		switch {
		case e.take.Outgoing != "" && !e.take.Sent.IsZero():
			c.Text("sent", "reply sent", widget.MonoFont(10.5, th.C(theme.FgFaint)))
		case e.take.Draft && !e.thread.Superseded(e.take.ID):
			if widget.Button(c, "forward", "↗ Forward reply", widget.ButtonOpts{Tone: th.C(prui.TReviewAccent), Help: earlierHelp}) {
				x.run("review.draft.forward", registry.Args{"id": string(se.ID), "thread": string(e.thread.ID), "comment": e.take.ID})
			}
		}
		if e.agreed {
			return
		}
		if widget.Button(c, "reply", "Reply…", widget.ButtonOpts{Ghost: true, Help: earlierHelp}) {
			x.openEarlier(se, e)
		}
	})
}

// openEarlier opens an earlier thread in its tab, or its line in the diff for a comment its host hasn't given back yet.
func (x *PRReview) openEarlier(se core.SessionState, e earlierThread) {
	if e.linked {
		x.run("request.open", registry.Args{"thread": string(e.thread.ID)})
		return
	}
	a := e.thread.Anchor
	x.run("diff.open", registry.Args{"root": reviewDir(se, a.Project), "file": a.File, "line": a.Line, "side": a.Side})
}

// assessmentCommands agree with the agent's take on an earlier thread, or take that back.
func (x *PRReview) assessmentCommands() []registry.Command {
	args := []registry.Arg{registry.StringArg("id"), registry.StringArg("thread")}
	find := func(a registry.Args) (core.SessionState, earlierThread, error) {
		se, err := x.session(a)
		if err != nil {
			return se, earlierThread{}, err
		}
		for _, e := range earlierThreads(se, x.draft(se)) {
			if string(e.thread.ID) == a.String("thread") {
				return se, e, nil
			}
		}
		return se, earlierThread{}, fmt.Errorf("no earlier thread %q in the review", a.String("thread"))
	}
	return []registry.Command{
		{ID: "review.pr.assessment.accept", Grant: registry.Open, Title: "Agree with the agent's take on the review's earlier {thread}: it's kept in the review, and nothing is sent",
			Available: x.inReview, Args: args, Run: func(_ registry.Ctx, a registry.Args) error {
				se, e, err := find(a)
				if err != nil {
					return err
				}
				if e.take.ID == "" {
					return errors.New("the agent hasn't said anything on it yet")
				}
				x.setPick(se.ID, string(e.thread.ID), func(p *core.ReviewPick) { p.Agreed = e.take.ID })
				return nil
			}},
		{ID: "review.pr.assessment.reset", Grant: registry.Open, Title: "Take back your agreement with the agent's take on the review's earlier {thread}",
			Available: x.inReview, Args: args, Run: func(_ registry.Ctx, a registry.Args) error {
				se, e, err := find(a)
				if err != nil {
					return err
				}
				x.setPick(se.ID, string(e.thread.ID), func(p *core.ReviewPick) { p.Agreed = "" })
				return nil
			}},
	}
}

// earlierBrief is the earlier threads as the agent's later round is told of them, with what it's asked to do.
func earlierBrief(items []earlierThread) string {
	if len(items) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\nYour earlier comments, as posted, and where each stands now (resolved ones too):\n")
	for _, e := range items {
		state := sentState(e.sentItem)
		if e.agreed {
			state += ", the user agreed with your last take"
		}
		if e.linked {
			fmt.Fprintf(&b, "- `%s` (%s, thread %s): %s\n", e.place(), state, e.thread.ID, firstWords(e.posted))
		} else {
			fmt.Fprintf(&b, "- `%s` (%s): %s\n", e.place(), state, firstWords(e.posted))
		}
	}
	b.WriteString("\nReply on each of these threads, resolved ones included, with your take as its body's first line: `**Looks addressed:** <how the code " +
		"now settles it, naming the commit>` or `**Still stands:** <why>`. It's a suggestion the user reads and confirms; resolve or dismiss none. " +
		"Where the author should hear back, put that reply in outgoing; else set no_outgoing: true.\n")
	return b.String()
}

// compareBool orders false before true.
func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}
