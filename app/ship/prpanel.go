package ship

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/internal/words"
	"github.com/liamg/oriel/registry/services"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// The dock's Pull request panel: a header with the PR's state, then its Checks, Reviews and Branch, each in a box
// that says how fresh it is.

// prPanelState is where a project's PR stands, in a word: open, draft, merged, closed, drafting or not raised.
func (x *Ship) prPanelState(se core.SessionState, s shipRead) string {
	switch {
	case s.PR != nil:
		return prStateWord(s.PR)
	case !s.PRDraft.Empty() || x.prForm(se.ID, s).edited:
		return "drafting"
	}
	return "not raised"
}

func (x *Ship) panelHeader(c *ui.Ctx, se core.SessionState, s shipRead) {
	th := c.Theme()
	w := s.words()
	title := cmp.Or(s.PRDraft.Title, "Not raised")
	if s.PR != nil {
		title = s.PR.Title
	}
	c.Row("title", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
		c.Text("t", title, ui.TextStyle{Font: typeset.FontSpec{Family: typeset.UI, Size: 13, Weight: typeset.SemiBold}, Color: th.C(theme.Fg)})
	})
	sub := words.Counted(s.Commits, "commit")
	if s.PR != nil {
		sub = fmt.Sprintf("%s%d · %s", w.Sigil, s.PR.Number, sub)
	}
	c.Row("sub", ui.Style{W: ui.Flex(1), Gap: 6, Cross: ui.Center}, func(c *ui.Ctx) {
		word := x.prPanelState(se, s)
		widget.Chip(c, "state", word, prui.PRStateTone(c, word), "git/ship#pr")
		c.Row("s", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) { c.Text("s", sub, widget.MonoFont(10.5, th.C(theme.FgFaint))) })
		if widget.IconButton(c, "refresh", "↻", widget.IconButtonOpts{Label: "Read again: fetch origin, ask " + cmp.Or(labelOf(s), "the code host"),
			Help: "git/ship#pr", Disabled: x.report(se.ID).loading}) {
			x.readSoon(se.ID, s.Project, true) // this project's PR: the others' stand
		}
	})
	c.Row("branch", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
		c.Text("b", kit.HeadIntoBase(s.Branch, s.Base), widget.MonoFont(10.5, th.C(theme.FgFaint)))
	})
}

// checksFoot is the Checks footer: when the code host was asked, at which commit; or why it couldn't be.
func checksFoot(c *ui.Ctx, s shipRead) {
	if s.HostError != "" {
		th := c.Theme()
		text := "couldn't reach " + cmp.Or(labelOf(s), "the code host")
		if !s.PRRead.IsZero() {
			text += " · " + prui.AgoFine(c.Now(), s.PRRead)
		}
		c.Text("f", text, widget.MonoFont(10, th.C(theme.Error)))
		return
	}
	at := ""
	if s.PR != nil && s.PR.Head != "" {
		at = "at " + shortSHA(s.PR.Head)
	}
	prui.Freshness(c, "checked", s.PRRead, 3*prTTL, at)
}

// labelOf is the project's code host's name, "" for none.
func labelOf(s shipRead) string {
	if s.CodeHost == nil {
		return ""
	}
	return s.CodeHost.Label()
}

func shortSHA(h string) string { return h[:min(7, len(h))] }

func (x *Ship) checksBox(c *ui.Ctx, s shipRead) {
	th := c.Theme()
	prui.PRBox(c, "checks", "CHECKS", func(c *ui.Ctx) {
		sum := prui.ChecksBody(c, s.Checks)
		if s.FailLine != "" {
			prui.WrapUnder(c, "fail", sum, s.FailLine, widget.MonoFont(10, th.C(theme.Error)))
		}
		if s.HostError != "" {
			prui.WrapUnder(c, "herr", sum, s.HostError, widget.MonoFont(10, th.C(theme.Error)))
		}
		if t, ok := ciTrouble(s); ok && s.PR.Open() {
			c.Column("ci", ui.Style{Gap: 6, Pad: ui.Insets{T: 4}}, func(c *ui.Ctx) {
				kit.AskTwins(c, x.h, "ship.ci."+s.Project, t, kit.AskTwinsOpts{Help: "git/ship#checks", Explain: "Explain with agent", Fix: "Fix CI with agent"})
			})
		}
		kit.ExplainKept(c, x.h, "ship.ci."+s.Project, "git/ship#checks")
	}, func(c *ui.Ctx) { checksFoot(c, s) })
}

// reviewersOf is everyone asked to review a PR or who has reviewed it, each with where they stand (approved, changes,
// commented, re-requested or waiting) and whether it has changed since they looked: those asked first, in the order
// asked, then the rest by name.
func (x *Ship) reviewersOf(id core.SessionID, s shipRead) []registry.PRReviewer {
	verdicts := services.ReviewVerdicts(x.h, id, s.PR.URL)
	var out []registry.PRReviewer
	for _, who := range s.PR.Reviewers {
		r := registry.PRReviewer{Login: who}
		if v, ok := verdicts[who]; ok {
			r = v
			if r.State == registry.ReviewChanges || r.State == registry.ReviewCommented {
				r.State = registry.ReviewReRequested // asked again since
			}
		}
		out = append(out, r)
	}
	for _, who := range slices.Sorted(maps.Keys(verdicts)) {
		if !slices.Contains(s.PR.Reviewers, who) {
			out = append(out, verdicts[who])
		}
	}
	return out
}

// staleReviewers are those whose latest review of a project's open PR is of an older commit, who aren't asked again
// yet: the PR has changed since they looked, so they can be asked for a fresh review.
func (x *Ship) staleReviewers(id core.SessionID, s shipRead) []string {
	if s.PR == nil || !s.PR.Open() || s.CodeHost == nil || s.CodeHost.Rerequest == nil {
		return nil
	}
	var out []string
	for _, r := range x.reviewersOf(id, s) {
		if r.Behind && prui.Reviewed(r.State) && !slices.Contains(s.PR.Reviewers, r.Login) {
			out = append(out, r.Login)
		}
	}
	return out
}

// stripActions offer, in the session's strip, to ask for a fresh review of each open PR that has changed since its
// reviewers looked: the session's next step while it waits on them.
func (x *Ship) stripActions(se core.SessionState) []registry.SessionAction {
	if !registry.Can(x.h, se.Kind, core.Ships) {
		return nil
	}
	ships, _ := x.sessionShips(se)
	var out []registry.SessionAction
	for _, s := range ships {
		stale := x.staleReviewers(se.ID, s)
		if len(stale) == 0 {
			continue
		}
		label := "Re-request review"
		if len(se.Projects) > 1 {
			label += " · " + s.Project
		}
		act := registry.SessionAction{Label: label, Command: "ship.review.ask", Args: registry.Args{"project": s.Project, "all": true}, Primary: true,
			Note: strings.Join(stale, ", ") + " · changed since", NoteTone: prui.TReviewStale.Name(), Help: "git/ship#pr"}
		if d := x.doing(se.ID, s.Project); d != "" {
			act.Off = "Wait for " + strings.ToLower(d) + " to finish: one step at a time"
		}
		out = append(out, act)
	}
	return out
}

func (x *Ship) reviewsBox(c *ui.Ctx, id core.SessionID, s shipRead) {
	prui.ReviewersBox(c, x.reviewersOf(id, s), x.reviewersOpts(id, s))
}

// reviewersOpts are what every list of a raised PR's reviewers offers beside them: Re-request review where the code
// host can ask again and the PR is open, and who's being asked now.
func (x *Ship) reviewersOpts(id core.SessionID, s shipRead) prui.ReviewersOpts {
	o := prui.ReviewersOpts{Asked: s.PR.Reviewers}
	if s.CodeHost != nil && s.CodeHost.Rerequest != nil && s.PR.Open() {
		o.Rerequest = func(login string) { x.run("ship.review.ask", registry.Args{"project": s.Project, "login": login}) }
		o.Disabled = x.doing(id, s.Project) != ""
		o.Asking = x.asking(id, s.Project)
	}
	return o
}

// remoteAhead says the PR's head isn't the commit checked out here, with nothing here to push: someone pushed.
func remoteAhead(s shipRead) bool {
	if s.PR == nil || s.PR.Head == "" || s.Head == "" || len(s.Unpushed) > 0 {
		return false
	}
	n := min(len(s.Head), len(s.PR.Head))
	return s.Head[:n] != s.PR.Head[:n]
}

// branchLine is a line of the Branch box: its state (ok, warn, todo), label and word.
type branchLine struct{ key, state, label, note string }

// branchLines are the Branch box's lines: committed, up to date, pushed, and whether origin has moved on.
func branchLines(s shipRead) []branchLine {
	var out []branchLine
	if len(s.Files) > 0 {
		out = append(out, branchLine{"committed", "warn", "Committed", words.Counted(len(s.Files), "file") + " left"})
	} else {
		out = append(out, branchLine{"committed", "ok", "Committed", "clean"})
	}
	switch {
	case s.Behind > 0:
		out = append(out, branchLine{"uptodate", "warn", "Up to date", fmt.Sprintf("%d behind %s", s.Behind, s.Base)})
	case s.BaseAhead > 0:
		out = append(out, branchLine{"uptodate", "warn", s.Base + " pushed", fmt.Sprintf("%d to push", s.BaseAhead)})
	default:
		out = append(out, branchLine{"uptodate", "ok", "Up to date", "with " + cmp.Or(s.Base, "base")})
	}
	switch {
	case len(s.Unpushed) > 0:
		out = append(out, branchLine{"pushed", "warn", "Pushed", fmt.Sprintf("%d to push", len(s.Unpushed))})
	case s.Pushed:
		out = append(out, branchLine{"pushed", "ok", "Pushed", "yes"})
	default:
		out = append(out, branchLine{"pushed", "todo", "Pushed", "not pushed"})
	}
	switch {
	case remoteAhead(s):
		out = append(out, branchLine{"remote", "warn", "On origin", "new commits"})
	case s.PR != nil && s.PR.Head != "" && s.Head != "":
		out = append(out, branchLine{"remote", "ok", "On origin", "in sync"})
	}
	return out
}

func (x *Ship) branchBox(c *ui.Ctx, s shipRead) {
	prui.PRBox(c, "branch", "BRANCH", func(c *ui.Ctx) {
		for _, l := range branchLines(s) {
			prui.PRLine(c, l.key, l.state, l.label, l.note)
		}
	}, func(c *ui.Ctx) { prui.Freshness(c, "git read", s.GitRead, 0, "") })
}

// checklistBody is the Pull request panel once the project's been read.
func (x *Ship) checklistBody(c *ui.Ctx, se core.SessionState, p string) {
	th := c.Theme()
	s, _ := x.ship(se.ID, p)
	w := s.words()
	x.panelHeader(c, se, s)
	c.Box("sp", ui.Style{H: ui.Px(6)}, nil)
	if s.PR != nil {
		x.checksBox(c, s)
		x.reviewsBox(c, se.ID, s)
	} else if s.HostError != "" && s.CodeHost != nil {
		c.Row("err", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) { checksFoot(c, s) })
	}
	x.branchBox(c, s)
	c.Box("sp2", ui.Style{H: ui.Px(4)}, nil)
	c.Row("buttons", ui.Style{W: ui.Flex(1), Gap: 8}, func(c *ui.Ctx) {
		if s.PR != nil && widget.Button(c, "open", "View "+w.Short, widget.ButtonOpts{Help: "git/ship#pr"}) {
			x.run("ship.pr.open", registry.Args{"project": p})
		}
		if s.PR.Open() {
			x.prActions(c, se, s)
		} else {
			x.nextButton(c, se, s, true)
			if widget.Button(c, "ship", "Ship ⇉", widget.ButtonOpts{Help: "git/ship#page"}) {
				x.run("ship.open", nil)
			}
		}
	})
	note := "opens the Raise " + w.Short + " tab →"
	switch {
	case s.PR.Open():
		note = "View " + w.Short + " opens as a main tab"
	case movesOn(s) && registry.Can(x.h, se.Kind, core.NextPR):
		note = "Start next " + w.Short + " cuts a fresh branch from " + cmp.Or(s.Base, "the base")
	}
	c.Text("note", note, widget.MonoFont(10, th.C(theme.FgGhost)))
}
