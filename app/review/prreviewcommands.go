package review

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
)

// commands triage, reword, sum up and post a review session's comments.
func (x *PRReview) commands() []registry.Command {
	return slices.Concat(x.fetchCommands(), x.triageCommands(), x.reworkCommands(), x.moveCommands(), x.postCommands(), x.stepCommands(), x.briefCommands(), x.assessmentCommands())
}

// inReview is whether the session is reviewing a pull request.
func (x *PRReview) inReview(a registry.Args) bool {
	se, err := x.session(a)
	return err == nil && reviewPR(se) != ""
}

// onItem runs fn on the review's {item}, the selected one by default.
func (x *PRReview) onItem(fn func(ctx registry.Ctx, se core.SessionState, it reviewItem, a registry.Args) error) func(registry.Ctx, registry.Args) error {
	return func(ctx registry.Ctx, a registry.Args) error {
		se, err := x.session(a)
		if err != nil {
			return err
		}
		id := cmp.Or(a.String("item"), x.form(se.ID).sel)
		for _, it := range x.items(se) {
			if it.id == id {
				return fn(ctx, se, it, a)
			}
		}
		return fmt.Errorf("no comment %q in the review", id)
	}
}

// fetchCommands fetch what the author has pushed and ask for a review of it.
func (x *PRReview) fetchCommands() []registry.Command {
	return []registry.Command{
		{ID: "review.pr.fetch", Grant: string(plugin.CapGit), Title: "Fetch what the author has pushed to session {id}'s pull request (the one in front by default)", Available: x.inReview,
			Args: []registry.Arg{registry.StringArg("id")}, Run: x.fetch},
		{ID: "review.pr.recheck", Grant: string(plugin.CapAgentPrompt), Title: "Ask session {id}'s agent to review the commits the last fetch brought, and where its earlier comments stand",
			Available: x.inReview, Args: []registry.Arg{registry.StringArg("id")}, Run: x.recheck},
	}
}

// triageCommands keep, drop, rate and edit the review's comments.
func (x *PRReview) triageCommands() []registry.Command {
	return []registry.Command{
		{ID: "review.pr.pick", Grant: registry.Open, Title: "Keep the review's {item} (the selected one by default) for the review you submit, or drop it: {state} keep, drop, or '' undecided",
			Available: x.inReview, Args: []registry.Arg{registry.StringArg("id"), registry.StringArg("item"), registry.StringArg("state")}, Run: x.onItem(func(ctx registry.Ctx, se core.SessionState, it reviewItem, a registry.Args) error {
				s := a.String("state")
				if !slices.Contains([]string{core.PickKeep, core.PickDrop, ""}, s) {
					return fmt.Errorf("a comment is kept or dropped, not %q", s)
				}
				x.setPick(se.ID, it.id, func(p *core.ReviewPick) { p.State = s })
				x.advance(se, it.id)
				return x.settle(ctx, se, it, s)
			})},
		{ID: "review.pr.include", Grant: registry.Open, Title: "Put the review's {item} in the review you submit, or leave it out with {on} false", Available: x.inReview,
			Args: []registry.Arg{registry.StringArg("id"), registry.StringArg("item"), registry.AnyArg("on")}, Run: x.onItem(func(ctx registry.Ctx, se core.SessionState, it reviewItem, a registry.Args) error {
				s := core.PickKeep
				if v, ok := a["on"].(bool); ok && !v {
					s = core.PickDrop
				}
				x.setPick(se.ID, it.id, func(p *core.ReviewPick) { p.State = s })
				return x.settle(ctx, se, it, s)
			})},
		{ID: "review.pr.severity.set", Grant: registry.Open, Title: "Rate the review's {item}: {severity} critical, high, medium, low or nit; '' for the reviewer's", Available: x.inReview,
			Args: []registry.Arg{registry.StringArg("id"), registry.StringArg("item"), registry.StringArg("severity")}, Run: x.onItem(func(_ registry.Ctx, se core.SessionState, it reviewItem, a registry.Args) error {
				s := a.String("severity")
				if s != "" && !slices.Contains(core.Severities, s) {
					return fmt.Errorf("no severity %q", s)
				}
				if s == it.sev {
					s = ""
				}
				x.setPick(se.ID, it.id, func(p *core.ReviewPick) { p.Severity = s })
				return nil
			})},
		{ID: "review.pr.edit", Grant: registry.Open, Title: "Edit what the author gets of the review's {item}: {body}, or '' for the reviewer's words; without a body, open it to edit",
			Available: x.inReview, Args: []registry.Arg{registry.AnyArg("body"), registry.StringArg("id"), registry.StringArg("item")}, Run: x.onItem(func(_ registry.Ctx, se core.SessionState, it reviewItem, a registry.Args) error {
				if _, ok := a["body"]; !ok {
					f := x.form(se.ID)
					f.sel, f.editing, f.edit = it.id, it.id, it.words()
					return nil
				}
				body := strings.TrimSpace(a.String("body"))
				if body == strings.TrimSpace(it.body) {
					body = ""
				}
				x.setPick(se.ID, it.id, func(p *core.ReviewPick) {
					if body != p.Body {
						p.Body, p.From = body, ""
					}
				})
				x.form(se.ID).editing = ""
				return nil
			})},
	}
}

// reworkCommands ask the agent to reword a comment or draft the summary.
func (x *PRReview) reworkCommands() []registry.Command {
	return []registry.Command{
		{ID: "review.pr.rework", Grant: string(plugin.CapAgentPrompt), Title: "Ask the agent to reword the review's {item} for the author: {how} shorter, friendlier, suggestion or detail, or {ask} in your words",
			Available: x.inReview, Args: []registry.Arg{registry.StringArg("ask"), registry.StringArg("how"), registry.StringArg("id"), registry.StringArg("item")}, Run: x.onItem(x.rework)},
		{ID: "review.pr.rework.accept", Grant: registry.Open, Title: "Use the agent's rewording of the review's {item}", Available: x.inReview,
			Args: []registry.Arg{registry.StringArg("id"), registry.StringArg("item")}, Run: x.onItem(func(ctx registry.Ctx, se core.SessionState, it reviewItem, _ registry.Args) error {
				c, ok := reworded(se, it.pick)
				if !ok {
					return errors.New("the agent hasn't reworded it yet")
				}
				text, _ := rewording(c)
				from := ""
				if c.Outgoing != "" {
					from = c.ID
				}
				x.setPick(se.ID, it.id, func(p *core.ReviewPick) { p.Body, p.From, p.Rework, p.ReworkAt = text, from, "", 0 })
				return x.endRework(ctx, se, it)
			})},
		{ID: "review.pr.outgoing.apply", Grant: registry.Open, Title: "Put the outgoing part of {comment}, a reply on the review's {item}, in the review in place of its words, and keep it",
			Available: x.inReview, Args: []registry.Arg{registry.StringArg("comment"), registry.StringArg("id"), registry.StringArg("item")},
			Run: x.onItem(func(ctx registry.Ctx, se core.SessionState, it reviewItem, a registry.Args) error {
				t, _ := se.Thread(it.thread)
				i := slices.IndexFunc(t.Comments, func(c core.Comment) bool { return c.ID == a.String("comment") })
				if i < 0 || t.Comments[i].Outgoing == "" {
					return fmt.Errorf("no reply %q with words for the author on the review's %s", a.String("comment"), it.id)
				}
				c := t.Comments[i]
				x.setPick(se.ID, it.id, func(p *core.ReviewPick) {
					p.State, p.From, p.Body = core.PickKeep, c.ID, c.Outgoing
					if i == 0 {
						p.From, p.Body = "", "" // the item's own words
					}
				})
				return x.settle(ctx, se, it, core.PickKeep)
			})},
		{ID: "review.pr.rework.discard", Grant: registry.Open, Title: "Keep your words for the review's {item}, not the agent's rewording", Available: x.inReview,
			Args: []registry.Arg{registry.StringArg("id"), registry.StringArg("item")}, Run: x.onItem(func(ctx registry.Ctx, se core.SessionState, it reviewItem, _ registry.Args) error {
				x.setPick(se.ID, it.id, func(p *core.ReviewPick) { p.Rework, p.ReworkAt = "", 0 })
				return x.endRework(ctx, se, it)
			})},
		{ID: "review.pr.summary.ask", Grant: string(plugin.CapAgentPrompt), Title: "Ask session {id}'s agent to draft the review's summary from the comments kept; it fills the summary box",
			Available: x.inReview, Args: []registry.Arg{registry.StringArg("id")}, Run: x.askSummary},
	}
}

// moveCommands select a comment and show it in the diff.
func (x *PRReview) moveCommands() []registry.Command {
	return []registry.Command{
		{ID: "review.pr.next", Grant: registry.Open, Title: "Select the review's next comment, or the one before with {back}", Available: x.inReview,
			Args: []registry.Arg{registry.BoolArg("back"), registry.StringArg("id")}, Run: func(_ registry.Ctx, a registry.Args) error {
				se, err := x.session(a)
				if err != nil {
					return err
				}
				x.step(se, a.Bool("back"))
				return nil
			}},
		{ID: "review.pr.item.reveal", Grant: registry.Open, Title: "Show the review's {item} (the selected one by default) at its line in the diff", Available: x.inReview,
			Args: []registry.Arg{registry.StringArg("id"), registry.StringArg("item")}, Run: x.onItem(func(ctx registry.Ctx, se core.SessionState, it reviewItem, _ registry.Args) error {
				x.form(se.ID).sel = it.id
				return x.h.Run(ctx, "diff.open", registry.Args{"root": reviewDir(se, it.at.Project), "file": it.at.File, "line": it.at.Line, "side": it.at.Side})
			})},
	}
}

// postCommands preview and submit the review.
func (x *PRReview) postCommands() []registry.Command {
	return []registry.Command{
		{ID: "review.pr.preview", Grant: registry.Open, Title: "Show the review on Submit review as it would be posted with {verdict}: approve, changes or comment; what's kept calls for if none",
			Available: x.inReview, Args: []registry.Arg{registry.StringArg("id"), registry.StringArg("verdict")}, Run: func(ctx registry.Ctx, a registry.Args) error {
				se, err := x.session(a)
				if err != nil {
					return err
				}
				v := a.String("verdict")
				if v != "" && prVerdictWord(v) == "" {
					return fmt.Errorf("a review is approve, changes or comment, not %q", v)
				}
				if v != "" {
					f := x.form(se.ID)
					f.verdict, f.verdictFrom = v, suggestedVerdict(x.items(se))
				}
				x.tabSteps[se.ID] = stepSend
				return x.h.Run(ctx, "ship.pr.open", nil)
			}},
		{ID: "review.pr.submit", Grant: string(plugin.CapGit), Title: "Submit your review of session {id}'s pull request: {verdict} approve, changes or comment, with {body} or the summary, and the comments kept",
			Available: x.inReview, Args: []registry.Arg{registry.StringArg("body"), registry.StringArg("id"), registry.StringArg("verdict")}, Run: x.submit},
	}
}
