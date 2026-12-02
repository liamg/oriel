//oriel:kind review

package review

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/ui/layout"
)

// The steps of a review: the Brief, what the PR is; Read, its diff; Submit review, the review that goes. Its tab shows
// the Brief, the agent's verdict on its own page, or Submit review.
const (
	stepBrief   = "brief"
	stepVerdict = "verdict"
	stepRead    = "read"
	stepSend    = "send"
)

// tabStep is the page session id's review tab shows.
func (x *PRReview) tabStep(id core.SessionID) string {
	switch s := x.tabSteps[id]; s {
	case stepSend, stepVerdict:
		return s
	}
	return stepBrief
}

// stepCommands go to a review's steps: its Brief, reading from the first file not read, and Submit review.
func (x *PRReview) stepCommands() []registry.Command {
	show := func(step string) func(registry.Ctx, registry.Args) error {
		return func(ctx registry.Ctx, a registry.Args) error {
			se, err := x.session(a)
			if err != nil {
				return err
			}
			x.tabSteps[se.ID] = step
			return x.h.Run(ctx, "ship.pr.open", nil)
		}
	}
	return []registry.Command{
		{ID: "review.brief.open", Grant: registry.Open, Title: "Show session {id}'s review on its Brief: the pull request, its description and its ticket",
			Available: x.inReview, Args: []registry.Arg{registry.StringArg("id")}, Run: show(stepBrief)},
		{ID: "review.verdict.open", Grant: registry.Open, Title: "Show session {id}'s review on the agent's verdict: approve, request changes or comment, and why",
			Available: x.inReview, Args: []registry.Arg{registry.StringArg("id")}, Run: show(stepVerdict)},
		{ID: "review.send.open", Grant: registry.Open, Title: "Show session {id}'s review on Submit review: the verdict, the summary, the comments that go, and the review as its author will see it",
			Available: x.inReview, Args: []registry.Arg{registry.StringArg("id")}, Run: show(stepSend)},
		{ID: "review.reading.start", Grant: registry.Open, Title: "Read session {id}'s pull request: its diff, on the first file in reading order not read yet",
			Available: x.inReview, Args: []registry.Arg{registry.StringArg("id")}, Run: func(ctx registry.Ctx, a registry.Args) error {
				se, err := x.session(a)
				if err != nil {
					return err
				}
				p, _ := prProject(se)
				file, _ := firstUnread(x.readingOrder(se))
				return x.h.Run(ctx, "diff.open", registry.Args{"root": p.Dir, "file": file})
			}},
	}
}

// steps are a review's in its strip: Brief, Read with the files read of all, and Submit review; the current one where the review
// is.
func (x *PRReview) steps(se core.SessionState) []registry.Step {
	const help = "agent/reviews#session"
	brief := registry.Step{Label: "Brief", Command: "review.brief.open", State: registry.StepCurrent, Help: help}
	read := registry.Step{Label: "Read", Command: "review.reading.start", State: registry.StepAhead, Help: help}
	send := registry.Step{Label: "Submit review", Command: "review.send.open", State: registry.StepAhead, Help: help}
	done, all := readCount(x.readingOrder(se))
	if all > 0 {
		read.Count = fmt.Sprintf("%d/%d", done, all)
	}
	_, sent := postedHere(se)
	switch {
	case sent:
		brief.State, read.State, send.State = registry.StepDone, registry.StepDone, registry.StepDone
	case x.tabStep(se.ID) == stepSend || all > 0 && done >= all:
		brief.State, read.State, send.State = registry.StepDone, registry.StepDone, registry.StepCurrent
	case done > 0:
		brief.State, read.State = registry.StepDone, registry.StepCurrent
	}
	return []registry.Step{brief, read, send}
}

// inFront is the step of review se on screen: its tab's, or Read in its diff; the focused view decides when both show.
func (x *PRReview) inFront(se core.SessionState) string {
	if se.ID != x.h.State().Focus {
		return x.tabStep(se.ID)
	}
	l := x.h.Layout()
	if l == nil {
		return x.tabStep(se.ID)
	}
	tab := func(v layout.ViewRef) bool { return v.ID == prui.PRView }
	diff := func(v layout.ViewRef) bool { return v.ID == kit.DiffView }
	visible := l.Visible()
	switch {
	case l.Focus != nil && tab(*l.Focus):
		return x.tabStep(se.ID)
	case l.Focus != nil && diff(*l.Focus):
		return stepRead
	case slices.ContainsFunc(visible, tab):
		return x.tabStep(se.ID)
	case slices.ContainsFunc(visible, diff):
		return stepRead
	}
	return x.tabStep(se.ID)
}

// next is the review's next step from the one on screen, ⌘⏎'s: the Brief reads on, the diff goes on to Submit review,
// and that posts.
func (x *PRReview) next(se core.SessionState) registry.SessionAction {
	switch x.inFront(se) {
	case stepSend:
		return x.postAction(se)
	case stepRead:
		return registry.SessionAction{Label: "Submit review…", Command: "review.send.open", Args: registry.Args{"id": string(se.ID)}, Primary: true, Help: sendHelp}
	}
	return x.briefNext(se)
}

// briefNext is the Brief's way on: into the diff at the first file not read, or on to Submit review once every file is.
// Once a review has gone at the PR's commit, it's back into the diff to read again.
func (x *PRReview) briefNext(se core.SessionState) registry.SessionAction {
	read, all := readCount(x.readingOrder(se))
	a := registry.SessionAction{Label: "Start reading", Command: "review.reading.start", Args: registry.Args{"id": string(se.ID)}, Primary: true, Help: readingHelp}
	_, posted := postedHere(se)
	switch {
	case posted:
		a.Label = "Read again"
	case all > 0 && read >= all:
		a.Label, a.Command, a.Help = "Submit review…", "review.send.open", sendHelp
	case read > 0:
		a.Label = "Read on"
	}
	return a
}

// postedHere is the review last submitted, while the PR is still at the commit it went at: this round is done.
func postedHere(se core.SessionState) (core.SentReview, bool) {
	d := reviewDraft(se)
	if d == nil || len(d.Sent) == 0 {
		return core.SentReview{}, false
	}
	last := d.Sent[len(d.Sent)-1]
	p, _ := prProject(se)
	return last, last.Commit == "" || p.Commit == "" || last.Commit == p.Commit
}

// postAction posts the review with the verdict picked, at the commit the review read; Off says why it can't.
func (x *PRReview) postAction(se core.SessionState) registry.SessionAction {
	f := x.form(se.ID)
	verdict := cmp.Or(f.verdict, suggestedVerdict(x.items(se)))
	a := registry.SessionAction{Label: "Post: " + verdictLabel(verdict), Command: "review.pr.submit", Args: registry.Args{"id": string(se.ID), "verdict": verdict},
		Primary: true, Help: sendHelp}
	items, _ := x.toPost(se)
	body := strings.TrimSpace(f.body)
	src, ok := x.site(se)
	if _, posting := x.posting[se.ID]; posting {
		a.Label, a.Off = "Submitting…", "it's being submitted"
		return a
	}
	switch {
	case !ok || src.Submit == nil:
		a.Off = "post it on its code host"
	case x.ended(reviewPR(se)):
		a.Off = "it's no longer open"
	case verdict != registry.VerdictApprove && body == "" && len(items) == 0:
		a.Off = "write a summary or keep a comment"
	case verdict != registry.VerdictApprove && strings.EqualFold(strings.TrimRight(body, ".!"), "LGTM"):
		a.Label = "Post anyway"
	}
	return a
}
