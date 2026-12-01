//oriel:kind review

package review

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/internal/words"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/services"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// ReviewColumnView is a review session's column at the diff's right: every comment the review can post, worst first,
// each a click from its line, kept or dropped there; and a second opinion to ask for.
const ReviewColumnView = kit.DiffRight + "40-review"

const reviewColumnHelp = "agent/reviews#column"

// reviewColumn is the column, shown for the diff of a review session's PR.
type reviewColumn struct{ x *PRReview }

func (v reviewColumn) Build(vc uireg.ViewCtx) ui.Node {
	return &ui.Func{Key: "review-column", Fn: func(c *ui.Ctx) { v.x.column(c, vc.Instance, vc.Width) }}
}

func (v reviewColumn) Shown(root string) bool {
	se, _, ok := kit.SessionAt(v.x.h.State(), root)
	return ok && se.Kind == core.KindReview
}

// column is the column: how many comments and how many triaged, their severities, the comments, and the second opinion.
func (x *PRReview) column(c *ui.Ctx, root string, width float32) {
	th := c.Theme()
	se, _, _ := kit.SessionAt(x.h.State(), root)
	items := x.items(se)
	c.Column("review-column", ui.Style{W: ui.Flex(1), H: ui.Flex(1), Role: ui.RoleRegion, Label: "Review comments", Help: reviewColumnHelp}, func(c *ui.Ctx) {
		c.Row("head", ui.Style{W: ui.Flex(1), H: ui.Px(32), Pad: ui.PadXY(12, 0), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
			c.Text("k", "REVIEW", widget.KickerFont(th.C(theme.FgFaint)))
			c.Row("n", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
				if len(items) > 0 {
					c.Text("t", fmt.Sprintf("%s · %d triaged", words.Counted(len(items), "comment"), triaged(items)), widget.MonoFont(10, th.C(theme.FgGhost)))
				}
			})
		})
		widget.Rule(c, "rule")
		severityCounts(c, items)
		c.Column("cards", ui.Style{W: ui.Flex(1), H: ui.Flex(1), ScrollY: true, Pad: ui.Insets{B: 10}}, func(c *ui.Ctx) {
			if len(items) == 0 {
				c.Row("note", ui.Style{W: ui.Flex(1), Pad: ui.PadXY(12, 10)}, func(c *ui.Ctx) {
					widget.Rich(c, "t", []widget.Span{{Text: x.emptyNote(se)}}, width-24, widget.UIFont(11.5, th.C(theme.FgFaint)), widget.RichOpts{})
				})
			}
			sel := x.form(se.ID).sel
			for _, it := range items {
				x.columnCard(c, se, it, it.id == sel, width-42)
			}
		})
		widget.Rule(c, "foot.rule")
		x.secondOpinion(c, se, width)
	})
}

func triaged(items []reviewItem) int {
	n := 0
	for _, it := range items {
		if it.pick.State != "" {
			n++
		}
	}
	return n
}

// severityCounts are the comments' severities, worst first: "2 HIGH  4 MED".
func severityCounts(c *ui.Ctx, items []reviewItem) {
	if len(items) == 0 {
		return
	}
	th := c.Theme()
	count := map[string]int{}
	for _, it := range items {
		count[it.severity()]++
	}
	c.Row("counts", ui.Style{W: ui.Flex(1), Pad: ui.Insets{L: 10, R: 12, T: 8}, Gap: 6, Cross: ui.Center}, func(c *ui.Ctx) {
		for _, s := range core.Severities {
			if n := count[s]; n > 0 {
				widget.Chip(c, s, fmt.Sprintf("%d %s", n, strings.ToUpper(prui.SeverityShort(s))), prui.SeverityTone(th, s), reviewColumnHelp)
			}
		}
	})
}

// emptyNote says why there are no comments yet: the agent hasn't started, is reading, or found nothing.
func (x *PRReview) emptyNote(se core.SessionState) string {
	t, ok := reviewRequest(se)
	switch {
	case ok && reviewing(se, t):
		return "The agent is reviewing the PR: its comments land here as it makes them, with yours (gc in the diff)."
	case ok:
		return "No comments: the agent found nothing to say on the PR's lines. Yours land here too (gc in the diff)."
	}
	return "The agent's comments land here as it reviews, with yours (gc in the diff)."
}

// columnCard is one comment: its kind and severity, who found it and where it stands, its title and place, a click
// showing it at its line; then keep or drop it.
func (x *PRReview) columnCard(c *ui.Ctx, se core.SessionState, it reviewItem, sel bool, width float32) {
	th := c.Theme()
	place := fmt.Sprintf("%s:%d", it.at.File, it.at.Line)
	stroke := th.C(theme.Line)
	if sel {
		stroke = th.C(theme.Accent)
	}
	c.Box(it.id, ui.Style{W: ui.Flex(1), Pad: ui.Insets{L: 10, R: 10, T: 8}}, func(c *ui.Ctx) {
		c.Row("card", ui.Style{W: ui.Flex(1), Fill: th.C(theme.BgRaised), Stroke: stroke, Border: 1, Radius: 7, Clip: true, Role: ui.RoleGroup,
			Selected: sel, Label: it.label() + ": " + it.title, Help: reviewColumnHelp}, func(c *ui.Ctx) {
			c.Box("edge", ui.Style{W: ui.Px(2), H: ui.Flex(1), Fill: prui.SeverityTone(th, it.severity()), Float: &ui.Float{Fill: true}}, nil)
			c.Column("in", ui.Style{W: ui.Flex(1), Pad: ui.Insets{L: 12, R: 10, T: 9, B: 9}, Gap: 6}, func(c *ui.Ctx) {
				if widget.Clickable(c, "go", ui.Style{W: ui.Flex(1), Dir: ui.Column, Gap: 4, Role: ui.RoleButton, Label: "Show " + place,
					Tooltip: "Show it in the diff", Help: reviewColumnHelp}, func(c *ui.Ctx) {
					x.cardFace(c, it, place, width)
				}).Clicked {
					x.run("review.pr.item.reveal", registry.Args{"id": string(se.ID), "item": it.id})
				}
				c.Row("acts", ui.Style{Gap: 6, Cross: ui.Center}, func(c *ui.Ctx) {
					x.pickButtons(c, string(se.ID), it)
				})
			})
		})
	})
}

// cardFace is what a comment's card says: its chips, its title, and where it is.
func (x *PRReview) cardFace(c *ui.Ctx, it reviewItem, place string, width float32) {
	th := c.Theme()
	c.Row("kicker", ui.Style{W: ui.Flex(1), Gap: 6, Cross: ui.Center}, func(c *ui.Ctx) {
		widget.Chip(c, "sev", strings.ToUpper(prui.FindingShort(it.cat, cmp.Or(it.severity(), "note"))), prui.SeverityTone(th, it.severity()), reviewColumnHelp)
		c.Row("tags", ui.Style{W: ui.Flex(1), Gap: 6, Clip: true}, func(c *ui.Ctx) {
			for _, tag := range itemTags(it) {
				c.Text(tag, tag, widget.MonoFont(10, th.C(theme.FgFaint)))
			}
		})
	})
	title := th.C(theme.Fg)
	if it.pick.State == core.PickDrop {
		title = th.C(theme.FgFaint)
	}
	widget.Rich(c, "title", []widget.Span{{Text: it.title}}, width, widget.UIFont(12.5, title), widget.RichOpts{})
	c.Text("where", place, widget.MonoFont(10.5, th.C(theme.Accent)))
}

// pickButtons keep or drop a comment, whichever it isn't yet.
func (x *PRReview) pickButtons(c *ui.Ctx, session string, it reviewItem) {
	pick := func(state string) {
		x.run("review.pr.pick", registry.Args{"id": session, "item": it.id, "state": state})
	}
	if it.pick.State != core.PickKeep && widget.Button(c, "keep", "Keep", widget.ButtonOpts{Ghost: true, Help: prReviewKeysHelp}) {
		pick(core.PickKeep)
	}
	if it.pick.State != core.PickDrop && widget.Button(c, "drop", "Drop", widget.ButtonOpts{Ghost: true, Help: prReviewKeysHelp}) {
		pick(core.PickDrop)
	}
}

// secondOpinion is the column's foot: where the second opinion stands, and asking for one.
func (x *PRReview) secondOpinion(c *ui.Ctx, se core.SessionState, width float32) {
	th := c.Theme()
	last, ran := se.LastAIReview()
	note := "Another agent reads the PR and changes nothing; what it finds joins these comments."
	switch {
	case ran && last.Running:
		note = services.ProviderTitle(x.h, last.Provider) + " is reading the PR…"
	case ran && last.Error != "":
		note = "The second opinion failed: " + last.Error
	case ran:
		note = "From " + reviewerOf(last) + "; its findings are tagged second opinion."
	}
	args := registry.Args{"id": string(se.ID)}
	c.Column("foot", ui.Style{W: ui.Flex(1), Pad: ui.PadXY(12, 10), Gap: 8, Help: reviewColumnHelp}, func(c *ui.Ctx) {
		c.Text("k", "SECOND OPINION", widget.KickerFont(th.C(theme.FgFaint)))
		widget.Rich(c, "note", []widget.Span{{Text: note}}, width-24, widget.UIFont(11.5, th.C(theme.FgMuted)), widget.RichOpts{})
		label := "Get a second opinion"
		if ran {
			label = "Ask again"
		}
		if widget.Button(c, "run", label, widget.ButtonOpts{Help: reviewColumnHelp, Busy: ran && last.Running, BusyLabel: "Reading",
			Disabled: !x.h.Available("review.ai.run", args)}) {
			x.run("review.ai.run", args)
		}
	})
}

// reviewerOf is a second opinion's provider and model: "codex · gpt-5".
func reviewerOf(r core.AIReview) string {
	if r.Model == "" {
		return r.Provider
	}
	return r.Provider + " · " + r.Model
}
