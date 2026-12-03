// Package prui is what the Ship and Reviews features share of pull requests: a PR's box, its checks and reviewers,
// its status line, the ship pages' views and captions, and the PR hooks' events.
package prui

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	"github.com/liamg/oriel/app/kit"

	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// A pull request's status boxes, shared by the Ship panel and the review pages: Checks and Reviews, each a box with
// lines and a footer saying how fresh it is.

var (
	TPRCard    = theme.Declare("ship.card.border", "line.strong")
	TPRCardBg  = theme.Declare("ship.card.bg", "bg.base")
	TPRTodo    = theme.Declare("ship.step.todo", "amber")
	TPRLink    = theme.Declare("ship.link", "violet")
	TPRRunning = theme.Declare("ship.ci.running", "status.ci")
)

// PRBox is a titled box: its rows, and a footer saying how fresh they are (nil for none).
func PRBox(c *ui.Ctx, key, title string, body func(c *ui.Ctx), foot func(c *ui.Ctx)) {
	th := c.Theme()
	c.Column(key, ui.Style{W: ui.Flex(1), Radius: 6, Stroke: th.C(TPRCard), Border: 1, Fill: th.C(TPRCardBg), Clip: true}, func(c *ui.Ctx) {
		c.Column("body", ui.Style{W: ui.Flex(1), Pad: ui.PadXY(10, 8), Gap: 2}, func(c *ui.Ctx) {
			SectionCap(c, title)
			body(c)
		})
		if foot != nil {
			widget.Rule(c, "rule")
			c.Row("foot", ui.Style{W: ui.Flex(1), Pad: ui.PadXY(10, 5), Clip: true}, foot)
		}
	})
}

// PRLine is a row of a box: a glyph in the state's colour (ok, warn, fail, doing, todo), a label, and a word on the
// right.
func PRLine(c *ui.Ctx, key, state, label, note string) {
	th := c.Theme()
	glyph, tone := PRGlyph(c, state)
	c.Row(key, ui.Style{W: ui.Flex(1), H: ui.Px(22), Gap: 8, Cross: ui.Center, Role: ui.RoleText, Label: label + " " + note}, func(c *ui.Ctx) {
		c.Box("g", ui.Style{W: ui.Px(14)}, func(c *ui.Ctx) { c.Text("g", glyph, widget.UIFont(12.5, tone)) })
		c.Row("l", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) { c.Text("l", label, widget.UIFont(12.5, th.C(theme.Fg))) })
		c.Text("n", note, widget.MonoFont(10.5, prNoteTone(c, state)))
	})
}

// PRGlyph is a line's state as a glyph and its colour.
func PRGlyph(c *ui.Ctx, state string) (string, color.NRGBA) {
	th := c.Theme()
	switch state {
	case "warn":
		return "!", th.C(theme.Warn)
	case "fail":
		return "✗", th.C(theme.Error)
	case "doing":
		return "◌", th.C(TPRRunning)
	case "todo":
		return "○", th.C(theme.FgFaint)
	}
	return "✓", th.C(theme.OK)
}

// prNoteTone colours a line's word: the state's colour when it needs doing, muted when it's fine.
func prNoteTone(c *ui.Ctx, state string) color.NRGBA {
	if state == "ok" || state == "todo" {
		return c.Theme().C(theme.FgMuted)
	}
	_, tone := PRGlyph(c, state)
	return tone
}

// Freshness is a box's footer: what was read and how long ago, in Warn once it's older than stale.
func Freshness(c *ui.Ctx, what string, at time.Time, stale time.Duration, extra string) {
	th := c.Theme()
	text, tone := what+" "+AgoFine(c.Now(), at), th.C(theme.FgFaint)
	if at.IsZero() {
		text = "not " + what + " yet"
	} else if stale > 0 && c.Now().Sub(at) > stale {
		tone = th.C(theme.Warn)
	}
	if extra != "" {
		text += " · " + extra
	}
	c.Text("f", text, widget.MonoFont(10, tone))
}

// AgoFine is AgoText to the second under a minute: "28s ago".
func AgoFine(now, t time.Time) string {
	if d := now.Sub(t); d >= time.Second && d < time.Minute {
		return fmt.Sprintf("%ds ago", int(d.Seconds()))
	}
	return widget.AgoLong(now, t)
}

// ChecksSummary is a PR's checks in a line: all passed, how many fail, how many run, or none.
func ChecksSummary(checks []registry.Check) (state, text string) {
	failed, pending, passed := 0, 0, 0
	for _, ch := range checks {
		switch {
		case ch.State == registry.CheckFailed:
			failed++
		case ch.Pending():
			pending++
		default:
			passed++
		}
	}
	switch {
	case len(checks) == 0:
		return "todo", "No checks reported"
	case failed > 0:
		return "fail", fmt.Sprintf("%d of %d failing", failed, len(checks))
	case pending > 0:
		return "doing", fmt.Sprintf("%d running, %d passed", pending, passed)
	}
	return "ok", fmt.Sprintf("All checks passed (%d)", len(checks))
}

// ChecksBody is the Checks box's rows: the summary, then each failing or running check. It returns the summary
// row, for text wrapped under it.
func ChecksBody(c *ui.Ctx, checks []registry.Check) ui.ID {
	state, text := ChecksSummary(checks)
	glyph, tone := PRGlyph(c, state)
	sum := c.Row("sum", ui.Style{W: ui.Flex(1), H: ui.Px(24), Gap: 8, Cross: ui.Center, Clip: true}, func(c *ui.Ctx) {
		c.Box("g", ui.Style{W: ui.Px(14)}, func(c *ui.Ctx) { c.Text("g", glyph, widget.UIFont(13, tone)) })
		c.Text("t", text, ui.TextStyle{Font: typeset.FontSpec{Family: typeset.UI, Size: 12.5, Weight: typeset.SemiBold}, Color: tone})
	})
	now := c.Now()
	for i, ch := range checks {
		if ch.State == registry.CheckFailed || ch.Pending() {
			CheckRow(c, i, ch, now)
		}
	}
	return sum
}

// CheckRow is one check: its state, name and how long it took or has run.
func CheckRow(c *ui.Ctx, key any, ch registry.Check, now time.Time) {
	th := c.Theme()
	c.Row(key, ui.Style{W: ui.Flex(1), H: ui.Px(22), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
		took := ""
		if d := ch.Took(now); d > 0 {
			took = kit.Duration(d)
		}
		glyph, tone, note := "✓", th.C(theme.OK), took
		switch ch.State {
		case registry.CheckFailed:
			glyph, tone = "✗", th.C(theme.Error)
		case registry.CheckSkipped:
			glyph, tone = "–", th.C(theme.FgFaint)
		case registry.CheckRunning, registry.CheckQueued:
			glyph, tone = "◌", th.C(TPRRunning)
			note = "queued"
			if ch.State == registry.CheckRunning {
				note = strings.TrimSpace("running " + took)
			}
		}
		c.Box("g", ui.Style{W: ui.Px(14)}, func(c *ui.Ctx) { c.Text("g", glyph, widget.UIFont(12, tone)) })
		c.Row("n", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) { c.Text("n", ch.Name, widget.UIFont(12, th.C(theme.FgMuted))) })
		c.Text("d", note, widget.MonoFont(10.5, th.C(theme.FgFaint)))
	})
}

// WrapUnder is text wrapped to the width row had last frame, indented under its glyph; cut to a line until it's laid
// out.
func WrapUnder(c *ui.Ctx, key any, row ui.ID, text string, ts ui.TextStyle) {
	c.Row(key, ui.Style{W: ui.Flex(1), Pad: ui.Insets{L: 22}, Clip: true}, func(c *ui.Ctx) {
		if r, ok := c.Rect(row); ok && r.Dx() > 60 {
			widget.Wrap(c, "w", text, r.Dx()-22, ts)
			return
		}
		c.Text("t", text, ts)
	})
}

// ReviewersOpts are what a list of a PR's reviewers offers beside them, in the Reviews box or on a reviewers line.
type ReviewersOpts struct {
	// Rerequest, when set, puts a button beside each reviewer who can be asked again (Rerequestable); it's called
	// with their login.
	Rerequest func(login string)
	Asked     []string // those asked to review now, who aren't offered it
	Asking    []string // being asked again now: their row says so in place of the button until they're asked
	Disabled  bool     // a step is under way: the buttons wait
	Note      string   // a reviewers line's word at its end: "CODEOWNERS"
}

// Rerequestable says a reviewer can be asked to review again, as GitHub offers it: they've reviewed (approved, an
// approval gone stale, changes or commented), whether or not the PR has changed since, and aren't asked now.
func Rerequestable(r registry.PRReviewer, asked []string) bool {
	return Reviewed(r.State) && !slices.ContainsFunc(asked, func(a string) bool { return strings.EqualFold(a, r.Login) })
}

// reviewerWord is where a reviewer stands as their row says it: being asked (drawn busy), or their word, and changed
// since when the PR has moved on since their review and they aren't asked again.
func (o ReviewersOpts) reviewerWord(th *theme.Resolved, r registry.PRReviewer) (string, theme.Color) {
	if o.asking(r) {
		return "asking", th.C(theme.Accent)
	}
	word, tone := ReviewerWord(th, r.State)
	if r.Behind && Rerequestable(r, o.Asked) {
		word, tone = word+" · changed since", th.C(TReviewStale)
	}
	return word, tone
}

func (o ReviewersOpts) asking(r registry.PRReviewer) bool {
	return slices.ContainsFunc(o.Asking, func(a string) bool { return strings.EqualFold(a, r.Login) })
}

// stand is the end of a reviewer's row: their word, and Re-request review where they can be asked again; busy asking
// in place of both while they're being asked.
func (o ReviewersOpts) stand(c *ui.Ctx, r registry.PRReviewer, word string, tone theme.Color) {
	if o.asking(r) {
		widget.Busy(c, "asking", widget.LoadState{Phase: widget.Pending}, widget.BusyOpts{Label: "asking", Clock: -1, Help: "git/ship#pr"})
		return
	}
	c.Text("s", word, widget.MonoFont(10.5, tone))
	if o.Rerequest != nil && Rerequestable(r, o.Asked) {
		if widget.IconButton(c, "again", "↻", widget.IconButtonOpts{Label: "Re-request review from " + r.Login, Help: "git/ship#pr", Size: 18,
			Disabled: o.Disabled}) {
			o.Rerequest(r.Login)
		}
	}
}

// ReviewersLine is a PR's REVIEWERS line: each reviewer with where they stand, and Re-request review beside each
// who can be asked again.
func ReviewersLine(c *ui.Ctx, reviewers []registry.PRReviewer, o ReviewersOpts) {
	th := c.Theme()
	reviewers = MergeReviewers(reviewers)
	c.Row("reviewers", ui.Style{W: ui.Flex(1), Gap: 12, Cross: ui.Center, Clip: true}, func(c *ui.Ctx) {
		SectionCap(c, "REVIEWERS")
		if len(reviewers) == 0 {
			c.Text("none", "none yet", widget.UIFont(12, th.C(theme.FgFaint)))
			return
		}
		for _, r := range reviewers {
			word, tone := o.reviewerWord(th, r)
			c.Row(r.Login, ui.Style{Gap: 6, Cross: ui.Center, Role: ui.RoleText, Label: r.Login + " " + word}, func(c *ui.Ctx) {
				ReviewerAvatar(c, r.Login)
				c.Text("n", ReviewerName(r.Login), widget.UIFont(12, th.C(theme.FgMuted)))
				o.stand(c, r, word, tone)
			})
		}
		if o.Note != "" {
			c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
			c.Text("note", o.Note, widget.MonoFont(10, th.C(theme.FgFaint)))
		}
	})
}

// Reviewed says a reviewer's state is a review they gave, which they can be asked to give again.
func Reviewed(s registry.ReviewState) bool {
	switch s {
	case registry.ReviewApproved, registry.ReviewStale, registry.ReviewChanges, registry.ReviewCommented:
		return true
	}
	return false
}

// ReviewersBox is the Reviews box: each reviewer with where they stand, approved, re-review, changes, commented or waiting.
func ReviewersBox(c *ui.Ctx, reviewers []registry.PRReviewer, o ReviewersOpts) {
	th := c.Theme()
	reviewers = MergeReviewers(reviewers)
	PRBox(c, "reviews", "REVIEWS", func(c *ui.Ctx) {
		if len(reviewers) == 0 {
			c.Row("none", ui.Style{W: ui.Flex(1), H: ui.Px(22), Cross: ui.Center}, func(c *ui.Ctx) {
				c.Text("t", "No reviewers yet", widget.UIFont(12, th.C(theme.FgMuted)))
			})
			return
		}
		for _, r := range reviewers {
			word, tone := o.reviewerWord(th, r)
			c.Row(r.Login, ui.Style{W: ui.Flex(1), H: ui.Px(22), Gap: 8, Cross: ui.Center, Role: ui.RoleText, Label: r.Login + " " + word}, func(c *ui.Ctx) {
				ReviewerAvatar(c, r.Login)
				c.Row("n", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) { c.Text("n", ReviewerName(r.Login), widget.UIFont(12, th.C(theme.Fg))) })
				o.stand(c, r, word, tone)
			})
		}
	}, nil)
}

// ReviewerWord is where a reviewer stands, in a word and its colour: approved, re-review, changes, commented,
// re-requested, or waiting.
func ReviewerWord(th *theme.Resolved, s registry.ReviewState) (string, theme.Color) {
	switch s {
	case registry.ReviewApproved:
		return "approved", th.C(theme.OK)
	case registry.ReviewStale:
		return "re-review", th.C(TReviewStale)
	case registry.ReviewChanges:
		return "changes", th.C(theme.Error)
	case registry.ReviewCommented:
		return "commented", th.C(theme.FgMuted)
	case registry.ReviewReRequested:
		return "re-requested", th.C(theme.Accent)
	}
	return "waiting", th.C(theme.FgMuted)
}

// MergeReviewers lists each reviewer once, where they first come: one who's asked and has also reviewed (asked again
// since) is re-requested, not waiting and reviewed both.
func MergeReviewers(rs []registry.PRReviewer) []registry.PRReviewer {
	var out []registry.PRReviewer
	at := map[string]int{}
	for _, r := range rs {
		i, seen := at[r.Login]
		switch {
		case !seen:
			at[r.Login] = len(out)
			out = append(out, r)
		case out[i].State == registry.ReviewRequested || r.State == registry.ReviewRequested:
			out[i].State = registry.ReviewReRequested
		default:
			out[i].State = r.State // the later review
		}
	}
	return out
}

// ReviewerName is a reviewer as shown: a team without its org.
func ReviewerName(r string) string {
	if _, t, ok := strings.Cut(r, "/"); ok {
		return t
	}
	return r
}

// ReviewerAvatar is a reviewer's initials on a tint: a team's in one colour, a person's in another.
func ReviewerAvatar(c *ui.Ctx, who string) {
	th := c.Theme()
	tone := th.C(TPRLink)
	if !strings.Contains(who, "/") {
		tone = th.C(TPRTodo)
	}
	c.Box("av", ui.Style{W: ui.Px(17), H: ui.Px(17), Radius: 4, Fill: tone, Main: ui.Center, Cross: ui.Center}, func(c *ui.Ctx) {
		c.Text("i", kit.ProjectInitials(ReviewerName(who)), widget.Mono(8, typeset.Bold, th.C(theme.AccentInk)))
	})
}

// PRStateTone is the colour of a PR's state chip: open, draft, merged, closed, drafting or not raised.
func PRStateTone(c *ui.Ctx, word string) color.NRGBA {
	th := c.Theme()
	switch word {
	case "merged":
		return th.C(theme.StatusPermission)
	case "closed":
		return th.C(theme.FgFaint)
	case "draft", "not raised":
		return th.C(theme.FgMuted)
	case "drafting":
		return th.C(TPRTodo)
	}
	return th.C(theme.OK)
}
