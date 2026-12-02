package ship

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/internal/words"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

const prsHelp = "git/ship#prs"

// prsView is the Pull requests tool: the session's pull requests by project, the open ones first, then the projects
// with commits to raise one from; the merged and closed ones fold under Done. The Ship page opens from its heading.
type prsView struct{ x *Ship }

func (v prsView) Build(vc uireg.ViewCtx) ui.Node {
	return &ui.Func{Key: "pull-requests", Fn: func(c *ui.Ctx) { v.x.prsTool(c, vc.Bare) }}
}

// Heading is the link to the Ship page, on the heading of the navigator's tool.
func (v prsView) Heading(c *ui.Ctx, _ uireg.ViewCtx) { v.x.shipLink(c) }

func (x *Ship) shipLink(c *ui.Ctx) {
	if widget.Link(c, "ship", "Ship page ⇉", prsHelp) {
		x.run("ship.open", nil)
	}
}

func (x *Ship) prsTool(c *ui.Ctx, bare bool) {
	se, _, ok := x.here("")
	c.Column("prs", ui.Style{W: ui.Flex(1), H: ui.Flex(1), Pad: ui.PadXY(12, 10), Gap: 12, ScrollY: true}, func(c *ui.Ctx) {
		if !ok {
			prui.EmptyNote(c, "Pull requests are a session's: open a session with a repo that has a remote.")
			return
		}
		if !bare {
			c.Row("head", ui.Style{W: ui.Flex(1), Main: ui.End}, x.shipLink)
		}
		reads, _ := x.sessionShips(se)
		var open, raise []shipRead
		for _, s := range reads {
			if s.PR.Open() {
				open = append(open, s)
			} else if _, ok := x.raiseStep(se, s); ok {
				raise = append(raise, s)
			}
		}
		for _, s := range open {
			x.openPR(c, se, s)
		}
		for _, s := range raise {
			x.toRaise(c, se, s)
		}
		switch {
		case !slices.ContainsFunc(reads, func(s shipRead) bool { return !s.GitRead.IsZero() }):
			widget.Busy(c, "reading", widget.LoadState{Phase: widget.Pending}, widget.BusyOpts{Label: "Reading the session's repos", Help: prsHelp})
		case len(open)+len(raise) == 0:
			prui.EmptyNote(c, "No open pull requests. A repo with commits of its own gets Raise PR… here.")
		}
		x.doneList(c, se, x.donePRs(se, reads))
	})
}

// openPR is an open pull request: its project, its number and title (a click opens it), where it stands, its checks,
// and what's left to push to it.
func (x *Ship) openPR(c *ui.Ctx, se core.SessionState, s shipRead) {
	th := c.Theme()
	c.Column(s.Project, ui.Style{W: ui.Flex(1), Gap: 4, Role: ui.RoleGroup, Label: s.Project, Help: prsHelp}, func(c *ui.Ctx) {
		prui.SectionCap(c, strings.ToUpper(s.Project))
		c.Row("title", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
			if widget.Link(c, "pr", fmt.Sprintf("%s%d %s", s.words().Sigil, s.PR.Number, s.PR.Title), prsHelp) {
				x.run("ship.pr.open", registry.Args{"project": s.Project})
			}
		})
		c.Row("state", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center, Clip: true}, func(c *ui.Ctx) {
			st := x.prStatus(se, s)
			widget.Chip(c, "status", st.Word, th.C(st.Tone), prsHelp)
			if len(s.Checks) > 0 {
				state, text := prui.ChecksSummary(s.Checks)
				glyph, tone := prui.PRGlyph(c, state)
				c.Text("ci", glyph+" "+text, widget.MonoFont(10.5, tone))
			}
		})
		if n := len(s.Unpushed); n > 0 {
			c.Row("push", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
				c.Text("n", words.Counted(n, "commit")+" to push", widget.MonoFont(10.5, th.C(theme.FgMuted)))
				why := cantPushWhy(s)
				if widget.Button(c, "push", pushLabel(s), x.stepOpts(se.ID, s.Project, "Pushing", widget.ButtonOpts{Help: "git/ship#push",
					Disabled: why != "", Why: why})) {
					x.run("ship.push", registry.Args{"project": s.Project})
				}
			})
		}
	})
}

// toRaise is a project with commits of its own and no open pull request, and its Raise PR….
func (x *Ship) toRaise(c *ui.Ctx, se core.SessionState, s shipRead) {
	th := c.Theme()
	step, _ := x.raiseStep(se, s)
	c.Column(s.Project, ui.Style{W: ui.Flex(1), Gap: 4, Role: ui.RoleGroup, Label: s.Project, Help: prsHelp}, func(c *ui.Ctx) {
		prui.SectionCap(c, strings.ToUpper(s.Project))
		c.Row("raise", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center, Clip: true}, func(c *ui.Ctx) {
			note := words.Counted(s.Commits, "commit") + ", no " + s.words().Short + " yet"
			if s.PR != nil {
				note = fmt.Sprintf("%s%d merged · %s since", s.words().Sigil, s.PR.Number, words.Counted(len(s.Unpushed), "commit"))
			}
			c.Text("n", note, widget.MonoFont(10.5, th.C(theme.FgMuted)))
			c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
			if widget.Button(c, "raise", step.Label, x.stepOpts(se.ID, s.Project, nextPRStep, widget.ButtonOpts{Help: "git/ship#raise"})) {
				x.run(step.Command, step.Args)
			}
		})
	})
}

// donePR is a merged or closed pull request of the session's, its own or one it moved on from.
type donePR struct {
	project, title, url string
	number              int
	state               core.PRState
	past                bool
}

// donePRs are the session's merged and closed pull requests: the ones still on their branch, then those it moved on
// from, the latest first.
func (x *Ship) donePRs(se core.SessionState, reads []shipRead) []donePR {
	var out []donePR
	for _, s := range reads {
		if s.PR != nil && !s.PR.Open() {
			out = append(out, donePR{project: s.Project, title: s.PR.Title, url: s.PR.URL, number: s.PR.Number, state: s.PR.Ended()})
		}
	}
	for _, p := range slices.Backward(se.Past) {
		if p.URL != "" && !slices.ContainsFunc(out, func(d donePR) bool { return d.url == p.URL }) {
			out = append(out, donePR{project: p.Project, title: cmp.Or(p.Title, p.Branch), url: p.URL, number: p.Number, state: cmp.Or(p.State, core.PRMerged), past: true})
		}
	}
	return out
}

// doneList is Done, folded until opened: each merged or closed pull request, a click opening it on its code host.
func (x *Ship) doneList(c *ui.Ctx, se core.SessionState, done []donePR) {
	if len(done) == 0 {
		return
	}
	th := c.Theme()
	open := x.prsDone[se.ID]
	twisty := "›"
	if open {
		twisty = "⌄"
	}
	if widget.Clickable(c, "done", ui.Style{Dir: ui.Row, W: ui.Flex(1), H: ui.Px(24), Gap: 6, Cross: ui.Center, Role: ui.RoleTreeItem, Label: "Done",
		Expanded: &open, Help: prsHelp}, func(c *ui.Ctx) {
		c.Text("tw", twisty, widget.UIFont(13, th.C(theme.FgFaint)))
		prui.SectionCap(c, fmt.Sprintf("DONE · %d", len(done)))
	}).Clicked {
		if x.prsDone == nil {
			x.prsDone = map[core.SessionID]bool{}
		}
		x.prsDone[se.ID] = !open
	}
	if !open {
		return
	}
	for i, d := range done {
		c.Row(i, ui.Style{W: ui.Flex(1), Gap: 6, Cross: ui.Center, Clip: true}, func(c *ui.Ctx) {
			widget.Chip(c, "state", string(d.state), prui.PRStateTone(c, string(d.state)), prsHelp)
			if widget.Link(c, "pr", fmt.Sprintf("%s #%d %s", d.project, d.number, d.title), prsHelp) {
				args := registry.Args{"project": d.project}
				if d.past {
					args["number"] = d.number
				}
				x.run("ship.browse", args)
			}
		})
	}
}

// prsCount is the Pull requests tool's figure: the session's open pull requests, red while one's checks fail or a
// reviewer has asked for changes.
func (x *Ship) prsCount(id core.SessionID) (int, string) {
	n, tone := 0, ""
	for _, s := range x.report(id).ships {
		if !s.PR.Open() {
			continue
		}
		n++
		if ciOf(s.Checks) == registry.CheckFailed || x.prStatus(core.SessionState{ID: id}, s).Word == "Changes requested" {
			tone = theme.Error.Name()
		}
	}
	return n, tone
}

// raiseStep is a project's Raise PR…, while it has commits of its own and no open pull request: its PR tab's form,
// or, after its last PR merged with new commits on the branch, a fresh branch from its updated base first, the new
// commits taken along.
func (x *Ship) raiseStep(se core.SessionState, s shipRead) (uireg.RepoStep, bool) {
	label := "Raise " + s.words().Short + "…"
	switch {
	case s.ReadOnly || s.GitError != "" || s.Off != nil || s.CodeHost == nil:
	case s.PR == nil && s.Commits > 0:
		return uireg.RepoStep{Label: label, Command: "ship.pr.open", Args: registry.Args{"project": s.Project}}, true
	case mergedWithWork(s) && registry.Can(x.h, se.Kind, core.NextPR):
		return uireg.RepoStep{Label: label, Command: "ship.next_pr.start", Args: registry.Args{"project": s.Project, "raise": true}}, true
	}
	return uireg.RepoStep{}, false
}

// mergedWithWork says a project's pull request has merged and the branch has gone on since: commits past the PR's,
// not pushed.
func mergedWithWork(s shipRead) bool {
	return s.PR != nil && s.PR.Merged && s.PR.Head != "" && s.Head != "" && s.Head != s.PR.Head && len(s.Unpushed) > 0
}

// maxPRChips is how many open pull requests a session's chips name; past it, the rest fold into one.
const maxPRChips = 3

// prChips are a session's open pull requests as chips, wherever the session is described: the project's name when it
// has more than one, the number, and its checks (◌ running, ✓ passed, ✗ failing); a click opens the PR's tab. Merged
// and closed ones drop off; past three, the rest fold into one chip that opens the Pull requests tool.
func (x *Ship) prChips(se core.SessionState) []registry.Chip {
	if !registry.Can(x.h, se.Kind, core.Ships) {
		return nil
	}
	reads, _ := x.sessionShips(se)
	var open []shipRead
	for _, s := range reads {
		if s.PR.Open() {
			open = append(open, s)
		}
	}
	var out []registry.Chip
	for i, s := range open {
		if i == maxPRChips && len(open) > maxPRChips+1 {
			return append(out, registry.Chip{Text: fmt.Sprintf("+%d more", len(open)-i), Help: prsHelp, Command: "navigator.tool.open",
				Args: registry.Args{"name": "pull-requests"}})
		}
		text := fmt.Sprintf("%s%d", s.words().Sigil, s.PR.Number)
		if len(se.Projects) > 1 {
			text = s.Project + " " + text
		}
		switch ciOf(s.Checks) {
		case registry.CheckFailed:
			text += " ✗ CI"
		case registry.CheckRunning:
			text += " ◌ CI"
		case registry.CheckOK:
			text += " ✓"
		}
		out = append(out, registry.Chip{Text: text, Help: prsHelp, Link: s.PR.URL, Command: "ship.pr.open", Args: registry.Args{"project": s.Project}})
	}
	return out
}
