package ship

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/internal/words"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// gitPanel is the Git tool: a project's branch and what to do with it, what's uncommitted with the commit box, and
// what's left to push. A session of several projects has a section for each, open while it has something to do or is
// the one asked for; the others fold to their heading.
func (x *Ship) gitPanel(c *ui.Ctx, project string) {
	se, p, ok := x.here(project)
	if ok && len(se.Projects) > 1 {
		x.gitRepos(c, se, p)
		return
	}
	c.Column("git", ui.Style{W: ui.Flex(1), H: ui.Flex(1), Pad: ui.PadXY(12, 10), Gap: 6, ScrollY: true}, func(c *ui.Ctx) {
		if !ok {
			prui.EmptyNote(c, "Git is a session's project's: open a directory or a session.")
			return
		}
		x.gitRepo(c, se, p)
	})
}

// gitRepos is the Git tool's sections, a project each, its heading saying its branch and what's to push and pull.
func (x *Ship) gitRepos(c *ui.Ctx, se core.SessionState, asked string) {
	x.askGit(se.ID, asked)
	reads, _ := x.sessionShips(se)
	sections := make([]widget.OutlineSection, len(reads))
	for i, s := range reads {
		open := x.gitOpen(se.ID, s, asked)
		sections[i] = widget.OutlineSection{Key: s.Project, Title: s.Project, Count: len(s.Files), Open: open,
			Control: func(c *ui.Ctx) { gitHeading(c, s, open) },
			Body: func(c *ui.Ctx) {
				c.Column("repo", ui.Style{W: ui.Flex(1), Pad: ui.Insets{L: 12, R: 12, T: 2, B: 12}, Gap: 6}, func(c *ui.Ctx) { x.gitRepo(c, se, s.Project) })
			}}
	}
	c.Column("git", ui.Style{W: ui.Flex(1), H: ui.Flex(1), ScrollY: true}, func(c *ui.Ctx) {
		if r := widget.Outline(c, "repos", sections, widget.OutlineOpts{Label: "Repos", Help: "git/ship#git"}); r.Toggled >= 0 {
			if x.gitShut == nil {
				x.gitShut = map[string]bool{}
			}
			x.gitShut[formKey(se.ID, reads[r.Toggled].Project)] = sections[r.Toggled].Open
		}
	})
}

// askGit notes the project the Git tool was asked for: one asked for anew opens, however it was left.
func (x *Ship) askGit(id core.SessionID, project string) {
	if x.gitAsked[id] == project {
		return
	}
	if x.gitAsked == nil {
		x.gitAsked = map[core.SessionID]string{}
	}
	x.gitAsked[id] = project
	delete(x.gitShut, formKey(id, project))
}

// gitOpen says a project's section of the Git tool is open: as it was left by hand, else while it has something to
// do or a step running or failed, or is the one asked for.
func (x *Ship) gitOpen(id core.SessionID, s shipRead, asked string) bool {
	key := formKey(id, s.Project)
	if shut, ok := x.gitShut[key]; ok {
		return !shut
	}
	return s.Project == asked || gitToDo(s) || x.doing(id, s.Project) != "" || x.failed(id, s.Project) != "" || x.renaming[key] != nil
}

// gitToDo says a project has something to do in Git: changes to commit, commits to push, a base to catch up with, or
// a branch to get back on.
func gitToDo(s shipRead) bool {
	return !s.ReadOnly && (len(s.Files) > 0 || len(s.Unpushed) > 0 || s.Behind > 0 || len(s.Conflicts) > 0 || s.Off != nil || s.GitError != "")
}

// gitHeading is what a project's heading in the Git tool says: its branch while it's folded, then how many commits
// are to push (↑) and to pull from its base (↓).
func gitHeading(c *ui.Ctx, s shipRead, open bool) {
	var parts []string
	switch {
	case s.ReadOnly:
		parts = []string{"read-only"}
	case s.GitRead.IsZero() && s.GitError == "":
		parts = []string{"…"}
	case !open:
		parts = []string{cmp.Or(s.Branch, "detached")}
	}
	if n := len(s.Unpushed); n > 0 {
		parts = append(parts, fmt.Sprintf("↑%d", n))
	}
	if s.Behind > 0 {
		parts = append(parts, fmt.Sprintf("↓%d", s.Behind))
	}
	c.Text("state", strings.Join(parts, " "), widget.MonoFont(10.5, c.Theme().C(theme.FgFaint)))
}

// gitCount is the Git tool's figure: how many of the session's projects have changes to commit.
func (x *Ship) gitCount(id core.SessionID) (int, string) {
	n := 0
	for _, s := range x.report(id).ships {
		if !s.ReadOnly && len(s.Files) > 0 {
			n++
		}
	}
	return n, ""
}

// gitRepo is a project in the Git tool, once it's been read.
func (x *Ship) gitRepo(c *ui.Ctx, se core.SessionState, p string) {
	widget.Async(c, "load", x.loadState(c, se.ID, p), widget.AsyncOpts{Label: "Reading " + p, Retry: func() { x.refresh(se.ID, true) },
		Help: "git/ship#git"}, func(c *ui.Ctx) {
		c.Column("body", ui.Style{W: ui.Flex(1), Gap: 6}, func(c *ui.Ctx) { x.gitPanelBody(c, se, p) })
	})
}

// gitPanelBody is a project in the Git tool once it's been read.
func (x *Ship) gitPanelBody(c *ui.Ctx, se core.SessionState, p string) {
	th := c.Theme()
	s, _ := x.ship(se.ID, p)
	if s.GitError != "" {
		prui.EmptyNote(c, s.GitError)
		return
	}
	x.gitBranch(c, se, s)
	if s.ReadOnly {
		prui.EmptyNote(c, p+" is read-only here: nothing to commit.")
		return
	}
	c.Box("sp", ui.Style{H: ui.Px(4)}, nil)
	if len(s.Files) == 0 {
		prui.SectionCap(c, "CHANGES")
		c.Text("clean", "Nothing uncommitted.", widget.UIFont(12, th.C(theme.FgFaint)))
	} else {
		prui.SectionCap(c, fmt.Sprintf("CHANGES · %d", len(s.Files)))
		f := x.commitForm(se.ID, s.Project)
		x.fileRows(c, se, s, f, true)
		x.commitBox(c, se, s, f)
	}
	if len(s.Unpushed) > 0 {
		c.Box("sp2", ui.Style{H: ui.Px(4)}, nil)
		prui.SectionCap(c, fmt.Sprintf("TO PUSH · %d", len(s.Unpushed)))
		for i, cm := range s.Unpushed {
			c.Row(i, ui.Style{W: ui.Flex(1), Gap: 10, Clip: true}, func(c *ui.Ctx) {
				c.Text("h", cm.Hash, widget.MonoFont(11, th.C(tShipHash)))
				c.Text("s", cm.Subject, widget.MonoFont(11, th.C(theme.FgMuted)))
			})
		}
	}
}

// gitBranch is the branch, where it stands against its base, and the steps on it: rename, rebase, push.
func (x *Ship) gitBranch(c *ui.Ctx, se core.SessionState, s shipRead) {
	th := c.Theme()
	key := formKey(se.ID, s.Project)
	if rf := x.renaming[key]; rf != nil {
		c.Column("rename", ui.Style{W: ui.Flex(1), Gap: 6}, func(c *ui.Ctx) {
			r := widget.Input(c, "name", &rf.name, widget.InputOpts{Label: "Branch name", Placeholder: "A new name for " + s.Branch, Help: "git/ship#branch"})
			c.Row("buttons", ui.Style{Gap: 8}, func(c *ui.Ctx) {
				named := strings.TrimSpace(rf.name) != ""
				if widget.Button(c, "rename", "Rename", x.stepOpts(se.ID, s.Project, "Renaming", widget.ButtonOpts{Primary: true, Help: "git/ship#branch",
					Disabled: !named})) || r.Submitted && named && x.doing(se.ID, s.Project) == "" {
					x.run("ship.rename", registry.Args{"project": s.Project, "name": rf.name})
				}
				if widget.Button(c, "cancel", "Cancel", widget.ButtonOpts{Help: "git/ship#branch"}) {
					delete(x.renaming, key)
				}
			})
		})
	} else {
		c.Row("branch", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
			c.Text("b", cmp.Or(s.Branch, "no branch (detached)"), ui.TextStyle{Font: typeset.FontSpec{Family: typeset.UI, Size: 13, Weight: typeset.SemiBold},
				Color: th.C(theme.Fg)})
		})
	}
	parts := []string{words.Counted(s.Commits, "commit") + " ahead of " + cmp.Or(s.Base, "its base")}
	if s.Branch != "" && s.Branch == s.trunk() {
		parts = []string{"the default branch"}
	}
	if s.Behind > 0 {
		parts = append(parts, fmt.Sprintf("%d behind", s.Behind))
	}
	if s.Replaced > 0 {
		parts = append(parts, fmt.Sprintf("%d rewritten", s.Replaced))
	}
	if len(s.Conflicts) > 0 {
		parts = append(parts, "conflicts in "+strings.Join(s.Conflicts, ", "))
	}
	c.Row("sub", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
		c.Text("s", strings.Join(parts, " · "), widget.MonoFont(10.5, th.C(theme.FgFaint)))
	})
	if s.ReadOnly {
		return
	}
	x.offBranch(c, se, s, 240)
	c.Row("sync", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
		if widget.Button(c, "rebase", "Rebase on "+cmp.Or(s.Base, "base"), x.stepOpts(se.ID, s.Project, "Rebasing", widget.ButtonOpts{Help: "git/ship#sync",
			Disabled: !s.HasOrigin, Why: noOriginWhy(s), Primary: s.Behind > 0})) {
			x.run("ship.sync", registry.Args{"project": s.Project})
		}
		c.Row("gap", ui.Style{W: ui.Flex(1)}, nil)
		if widget.IconButton(c, "refresh", "↻", widget.IconButtonOpts{Label: "Read again, fetching origin", Help: "git/ship#git"}) {
			x.run("ship.refresh", nil)
		}
	})
	raise, raisable := x.raiseStep(se, s)
	c.Row("steps", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
		why := cantPushWhy(s)
		if widget.Button(c, "push", pushLabel(s), x.stepOpts(se.ID, s.Project, "Pushing", widget.ButtonOpts{Help: "git/ship#push",
			Disabled: why != "", Why: why, Primary: len(s.Unpushed) > 0 && s.Behind == 0 && !raisable})) {
			x.run("ship.push", registry.Args{"project": s.Project})
		}
		if x.renaming[key] == nil && widget.Button(c, "rename", "Rename…", x.stepOpts(se.ID, s.Project, "Renaming", widget.ButtonOpts{Help: "git/ship#branch",
			Disabled: s.Branch == "" || s.Off != nil, Why: cmp.Or(offWhy(s), detached)})) {
			x.run("ship.rename", registry.Args{"project": s.Project})
		}
		c.Row("gap", ui.Style{W: ui.Flex(1)}, nil)
		x.gitMore(c, se, s)
	})
	if raisable {
		c.Row("raise", ui.Style{W: ui.Flex(1)}, func(c *ui.Ctx) {
			if widget.Button(c, "raise", raise.Label, x.stepOpts(se.ID, s.Project, nextPRStep, widget.ButtonOpts{Primary: len(s.Files) == 0,
				Help: "git/ship#raise"})) {
				x.run(raise.Command, raise.Args)
			}
		})
	}
	if x.doing(se.ID, s.Project) == mergeStep {
		widget.Busy(c, "merging", widget.LoadState{Phase: widget.Pending}, widget.BusyOpts{Label: "Merging into " + s.Default, Help: "git/ship#merge-default"})
	}
	if f := x.failed(se.ID, s.Project); f != "" && x.doing(se.ID, s.Project) == "" {
		widget.Wrap(c, "failed", f, 280, widget.MonoFont(10.5, th.C(theme.Error)))
	}
}

// trunk is the branch that isn't for committing on: the repo's default, else the one PRs merge into.
func (s shipRead) trunk() string { return cmp.Or(s.Default, s.Base) }

// gitMore is the branch's less used steps, in a menu: merging into the default branch without a PR.
func (x *Ship) gitMore(c *ui.Ctx, se core.SessionState, s shipRead) {
	into := cmp.Or(s.Default, "the default branch")
	off := s.Default == "" || s.Branch == "" || s.Branch == s.Default || x.doing(se.ID, s.Project) != ""
	items := []widget.MenuItem{{Label: "Merge into " + into + "…", Detail: "no PR", Disabled: off, Help: "git/ship#merge-default"}}
	if widget.MenuButton(c, "more", items, widget.MenuButtonOpts{Label: "More git actions", Glyph: "⋯", Help: "git/ship#merge-default"}) == 0 {
		x.run("ship.default_branch.merge", registry.Args{"project": s.Project})
	}
}
