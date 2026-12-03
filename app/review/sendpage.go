//oriel:kind review

package review

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/markdown"
	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/internal/words"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

const sendHelp = "agent/reviews#send"

var tSendCardOn = theme.DeclareOn("review.send.verdict.bg", "alpha(accent, 8%)", "bg.base")

// verdictLabel is verdict v as Send's card names it: "Request changes".
func verdictLabel(v string) string {
	for _, it := range verdicts {
		if it.verdict == v {
			return it.label
		}
	}
	return v
}

// verdicts are the three a review goes with, as Send's cards offer them.
var verdicts = []struct{ verdict, label, says string }{
	{registry.VerdictChanges, "Request changes", "what's kept must change before it merges"},
	{registry.VerdictComment, "Comment", "what's kept is for the author to weigh"},
	{registry.VerdictApprove, "Approve", "it's ready to merge as it is"},
}

// sendPage is Send: the verdict, the summary, the comments that go, what to check before posting, and beside them the
// review as its author will see it. Once posted, what was sent and where each thread stands.
func (x *PRReview) sendPage(c *ui.Ctx, se core.SessionState, src registry.HostSite, f *reviewForm, full registry.ReviewDetail) {
	th := c.Theme()
	if since, ok := x.posting[se.ID]; ok {
		postingView(c, se, f, since)
		return
	}
	items := x.items(se)
	if f.body == f.auto || f.auto == "" && (f.body == "" || isAutoSummary(f.body)) {
		f.body = autoSummary(items)
		f.auto = f.body
	}
	suggested := suggestedVerdict(items)
	if f.verdict == "" || f.verdictFrom != suggested { // what's kept calls for it, until you pick another
		f.verdict, f.verdictFrom = suggested, suggested
	}
	c.Row("send", ui.Style{W: ui.Flex(1), H: ui.Flex(1)}, func(c *ui.Ctx) {
		width := float32(560)
		if r, ok := c.Rect(c.Next("form")); ok {
			width = max(r.Dx()-64, 240)
		}
		c.Column("form", ui.Style{W: ui.Flex(1), H: ui.Flex(1), ScrollY: true, Pad: ui.Insets{L: 32, R: 32, T: 24, B: 24}, Gap: 16, Role: ui.RoleRegion,
			Label: "Your review", Help: sendHelp}, func(c *ui.Ctx) {
			x.sent(c, se, width)
			x.sendHead(c, se, items)
			x.verdictCards(c, f, suggested)
			x.summaryBox(c, se, f)
			x.keptList(c, se, f, items, width)
			x.checksRow(c, se, items, full)
		})
		widget.VRule(c, "divider")
		c.Column("author", ui.Style{W: ui.Px(420), H: ui.Flex(1), Fill: th.C(theme.BgSurface), ScrollY: true, Pad: ui.Insets{L: 20, R: 20, T: 20, B: 20}, Gap: 12,
			Role: ui.RoleRegion, Label: "As the author will see it", Help: sendHelp}, func(c *ui.Ctx) {
			c.Text("k", "AS THE AUTHOR WILL SEE IT", widget.KickerFont(th.C(theme.FgFaint)))
			c.Text("v", strings.ToUpper(sentWord(f.verdict))+" · as you, on "+src.Label(), widget.MonoFont(10.5, th.C(theme.FgMuted)))
			x.authorView(c, se, f, 380)
		})
	})
}

// sendHead is the review in a line: the files read, and the comments kept and dropped.
func (x *PRReview) sendHead(c *ui.Ctx, se core.SessionState, items []reviewItem) {
	th := c.Theme()
	read, all := readCount(x.readingOrder(se))
	kept, dropped := 0, 0
	for _, it := range items {
		switch {
		case it.pick.State == core.PickDrop:
			dropped++
		case it.kept():
			kept++
		}
	}
	c.Row("head", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
		c.Row("k", ui.Style{W: ui.Flex(1)}, func(c *ui.Ctx) { c.Text("t", "YOUR REVIEW", widget.KickerFont(th.C(theme.Accent))) })
		c.Text("n", fmt.Sprintf("%d of %s read · %d kept · %d dropped", read, words.Counted(all, "file"), kept, dropped), widget.MonoFont(10.5, th.C(theme.FgFaint)))
	})
}

// verdictCards are the three verdicts, the one what's kept calls for marked; a click picks one.
func (x *PRReview) verdictCards(c *ui.Ctx, f *reviewForm, suggested string) {
	th := c.Theme()
	c.Row("verdicts", ui.Style{W: ui.Flex(1), Gap: 10, Role: ui.RoleList, Label: "Your verdict"}, func(c *ui.Ctx) {
		for _, v := range verdicts {
			on := f.verdict == v.verdict
			edge, fill := th.C(theme.Line), render.Color{}
			if on {
				edge, fill = th.C(theme.Accent), th.C(tSendCardOn)
			}
			if widget.Clickable(c, v.verdict, ui.Style{Dir: ui.Column, W: ui.Flex(1), Pad: ui.PadXY(12, 10), Gap: 4, Radius: 6, Stroke: edge, Border: 1, Fill: fill,
				Role: ui.RoleListItem, Label: v.label, Selected: on, Help: sendHelp}, func(c *ui.Ctx) {
				c.Row("t", ui.Style{W: ui.Flex(1), Gap: 6, Cross: ui.Center}, func(c *ui.Ctx) {
					c.Text("l", v.label, widget.UIFont(13, th.C(theme.Fg)))
					if v.verdict == suggested {
						c.Text("s", "what's kept calls for it", widget.MonoFont(9.5, th.C(theme.Accent)))
					}
				})
				c.Text("d", v.says, widget.UIFont(11.5, th.C(theme.FgFaint)))
			}).Clicked {
				f.verdict = v.verdict
			}
		}
	})
}

// summaryBox is the summary: the agent's draft, or what you wrote; S has the agent draft it again.
func (x *PRReview) summaryBox(c *ui.Ctx, se core.SessionState, f *reviewForm) {
	th := c.Theme()
	c.Row("summaryhead", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
		c.Row("t", ui.Style{W: ui.Flex(1)}, func(c *ui.Ctx) { c.Text("t", "SUMMARY", widget.KickerFont(th.C(theme.FgFaint))) })
		asked := x.draft(se).SummaryAsk != "" || f.summing
		if widget.Button(c, "draft", "Draft summary", widget.ButtonOpts{Ghost: true, Key: "S", Busy: asked, BusyLabel: "The agent is drafting it", Help: sendHelp}) {
			x.run("review.pr.summary.ask", registry.Args{"id": string(se.ID)})
		}
	})
	widget.Prose(c, "summary", &f.body, widget.ProseOpts{Label: "Summary", Placeholder: "A summary for " + cmp.Or(se.Name, "the author") + "…",
		Lines: 6, MinLines: 3, Help: sendHelp})
}

// keptList is the comments the review can post, those kept first, each with what can be done to it (j k, y x, e, r);
// what you dropped is folded under them.
func (x *PRReview) keptList(c *ui.Ctx, se core.SessionState, f *reviewForm, items []reviewItem, width float32) {
	th := c.Theme()
	var shown, dropped []reviewItem
	kept := 0
	for _, it := range items {
		switch {
		case it.pick.State == core.PickDrop:
			dropped = append(dropped, it)
		case it.kept():
			shown = append(shown, it)
			kept++
		}
	}
	for _, it := range items {
		if it.pick.State != core.PickDrop && !it.kept() {
			shown = append(shown, it)
		}
	}
	if len(items) > 0 && !slices.ContainsFunc(items, func(it reviewItem) bool { return it.id == f.sel }) {
		f.sel = items[max(slices.IndexFunc(items, func(it reviewItem) bool { return it.pick.State == "" }), 0)].id
	}
	c.Text("kept", fmt.Sprintf("KEPT · %d of %s", kept, words.Counted(len(items), "comment")), widget.KickerFont(th.C(theme.FgFaint)))
	if len(items) == 0 {
		c.Text("none", "No comments yet: the agent's and any second opinion's land here as they're made, and yours (gc in the diff).",
			widget.UIFont(12, th.C(theme.FgFaint)))
	}
	for _, it := range shown {
		x.itemRow(c, se, f, it, width)
	}
	if len(dropped) == 0 {
		return
	}
	label := fmt.Sprintf("▸ DROPPED · %d", len(dropped))
	if f.showDropped {
		label = fmt.Sprintf("▾ DROPPED · %d", len(dropped))
	}
	if widget.Clickable(c, "dropped", ui.Style{Pad: ui.PadXY(0, 4), Label: "Dropped comments", Selected: f.showDropped, Help: sendHelp}, func(c *ui.Ctx) {
		c.Text("t", label, widget.KickerFont(th.C(theme.FgFaint)))
	}).Clicked {
		f.showDropped = !f.showDropped
	}
	if f.showDropped {
		for _, it := range dropped {
			x.itemRow(c, se, f, it, width)
		}
	}
}

// checksRow is what to know before posting: the files read, the findings triaged, whether the PR moved on since the
// review read it, and its checks. None of them blocks it.
func (x *PRReview) checksRow(c *ui.Ctx, se core.SessionState, items []reviewItem, full registry.ReviewDetail) {
	th := c.Theme()
	read, all := readCount(x.readingOrder(se))
	pill := func(c *ui.Ctx, key, text string, ok bool) {
		mark, tone := "✓", th.C(theme.OK)
		if !ok {
			mark, tone = "!", th.C(theme.Warn)
		}
		widget.Pill(c, key, text, widget.PillOpts{Mark: mark, Tone: tone, Help: sendHelp})
	}
	c.Column("checks", ui.Style{W: ui.Flex(1), Gap: 8}, func(c *ui.Ctx) {
		c.Text("k", "BEFORE IT POSTS", widget.KickerFont(th.C(theme.FgFaint)))
		c.Row("row", ui.Style{W: ui.Flex(1), Gap: 6, Wrap: true}, func(c *ui.Ctx) {
			pill(c, "read", fmt.Sprintf("%d of %s read", read, words.Counted(all, "file")), all > 0 && read >= all)
			if len(items) == 0 {
				pill(c, "triaged", "no findings yet", true)
			} else {
				pill(c, "triaged", fmt.Sprintf("%d of %s triaged", triaged(items), words.Counted(len(items), "finding")), triaged(items) >= len(items))
			}
			if p, _ := prProject(se); p.Commit != "" {
				if full.Commit != "" && !strings.HasPrefix(full.Commit, p.Commit) && !strings.HasPrefix(p.Commit, full.Commit) {
					pill(c, "head", "the PR moved on since "+kit.ShortSHA(p.Commit), false)
				} else {
					pill(c, "head", kit.ShortSHA(p.Commit)+" is still the PR's head", true)
				}
			}
			if len(full.Checks) > 0 {
				state, text := prui.ChecksSummary(full.Checks)
				pill(c, "ci", text, state == "ok")
			}
		})
	})
}

// sendFoot posts the review with the verdict picked, at the commit the review read, as ⌘⏎ does on Submit review. Its keys are
// the selected comment's.
func (x *PRReview) sendFoot(c *ui.Ctx, se core.SessionState, src registry.HostSite, ended bool) {
	th := c.Theme()
	act := x.postAction(se)
	items, _ := x.toPost(se)
	c.Row("keys", ui.Style{W: ui.Flex(1), H: ui.Px(52), Pad: ui.PadXY(18, 0), Gap: 12, Cross: ui.Center, Stroke: th.C(theme.Line), Clip: true,
		Role: ui.RoleToolbar, Label: "Post", Help: sendHelp}, func(c *ui.Ctx) {
		note, tone := "", th.C(theme.FgMuted)
		switch {
		case src.Submit == nil || ended:
			if widget.Button(c, "there", "Open in "+src.Label(), widget.ButtonOpts{Primary: true, Help: sendHelp}) {
				x.run("system.open", registry.Args{"url": reviewPR(se)})
			}
			note, tone = src.Label()+" can't take a review from Oriel: post it there.", th.C(theme.Warn)
			if ended {
				note = "It's no longer open: there's nothing to post to."
			}
		default:
			key := ""
			if x.inFront(se) == stepSend {
				key = kit.BoundKey(x.h, "session.primary.run", nil)
			}
			if widget.Button(c, "post", act.Label, widget.ButtonOpts{Primary: true, Key: key, Disabled: act.Off != "", Help: sendHelp}) {
				x.run(act.Command, act.Args)
			}
			at := "the PR's head"
			if p, _ := prProject(se); p.Commit != "" {
				at = kit.ShortSHA(p.Commit) + ", the commit the review read"
			}
			note = fmt.Sprintf("Posts at %s · %s + summary", at, words.Counted(len(items), "comment"))
			switch {
			case act.Off != "":
				note, tone = "To post it, "+act.Off+": only an approval goes empty.", th.C(theme.Warn)
			case act.Label == "Post anyway":
				note, tone = "Are you sure? The summary says LGTM, but this isn't an approval.", th.C(theme.Warn)
			}
		}
		c.Row("note", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) { c.Text("t", note, widget.UIFont(12, tone)) })
		for i, k := range [][2]string{{"j k", "move"}, {"y", "keep"}, {"x", "drop"}, {"1–5", "severity"}, {"e", "edit"}, {"r", "reword"},
			{"⏎", "show in diff"}, {"S", "summary"}} {
			widget.KeyHint(c, i, k[0], k[1])
		}
	})
}

// authorView is the review as its author will see it: the summary, then each comment on its line.
func (x *PRReview) authorView(c *ui.Ctx, se core.SessionState, f *reviewForm, w float32) {
	th := c.Theme()
	items, comments := x.toPost(se)
	c.Text("scap", "SUMMARY", widget.MonoFont(9.5, th.C(theme.FgFaint)))
	markdown.Text(c, x.h, "summary", cmp.Or(strings.TrimSpace(f.body), "(none)"), w, widget.UIFont(12.5, th.C(theme.Fg)), markdown.Comment())
	for i, it := range items {
		c.Column(i, ui.Style{W: ui.Flex(1), Gap: 4}, func(c *ui.Ctx) {
			c.Text("at", fmt.Sprintf("%s:%d", it.at.File, it.at.Line), widget.MonoFont(10.5, th.C(theme.Accent)))
			markdown.Text(c, x.h, "b", comments[i].Body, w, widget.UIFont(12.5, th.C(theme.Fg)), markdown.Comment())
		})
	}
	c.Text("note", "A comment off the diff's lines goes on its file; one on a file the PR doesn't change, in the summary.", widget.MonoFont(10, th.C(theme.FgFaint)))
}

// postingView is Submit review while the review goes: what's being sent, until the code host answers.
func postingView(c *ui.Ctx, se core.SessionState, f *reviewForm, since time.Time) {
	th := c.Theme()
	c.Column("posting", ui.Style{W: ui.Flex(1), H: ui.Flex(1), Main: ui.Center, Cross: ui.Center, Gap: 10, Role: ui.RoleRegion,
		Label: "Submitting your review", Help: sendHelp}, func(c *ui.Ctx) {
		widget.Busy(c, "spin", widget.LoadState{Phase: widget.Pending, Since: since}, widget.BusyOpts{Label: "Submitting your review", Size: 16,
			Help: sendHelp})
		c.Text("what", verdictLabel(f.verdict)+" · "+kit.Label(se), widget.UIFont(12.5, th.C(theme.FgMuted)))
	})
}
