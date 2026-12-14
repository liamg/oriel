package navigator

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

var (
	tRepoOpen    = theme.DeclareOn("navigator.repo.open.bg", "alpha(amber, 7%)", "bg.surface")
	tRepoName    = theme.Declare("navigator.repo.fg", "fg")
	tRepoFolded  = theme.Declare("navigator.repo.folded.fg", "fg.muted")
	tRepoAhead   = theme.Declare("navigator.repo.ahead", "green")
	tRepoChanged = theme.Declare("navigator.repo.changed", "amber")
	tRepoKey     = theme.Declare("navigator.key", "fg.faint")
	tRepoKeyEdge = theme.Declare("navigator.key.border", "line.strong")
)

// repos is the Repos section: a node for each of the session's repos, its branch and state on its second line, and
// under the open one, its files (the Explorer): as tall as they are while another repo follows, so its node sits right
// under them.
func (x *Navigator) repos(c *ui.Ctx, vc uireg.ViewCtx) {
	w := kit.ProjectsIn(x.h.Here().Project, vc.Session)
	for i, p := range w.Projects {
		open := p.Name == w.Open || !w.Many()
		var h ui.Size
		if open && !w.Folded() {
			h = ui.Flex(1)
			if i < len(w.Projects)-1 {
				h = h.UpToContent()
			}
		}
		c.Column(p.Name, ui.Style{W: ui.Flex(1), H: h}, func(c *ui.Ctx) {
			x.repoNode(c, w, p, i, open)
			if !open || w.Folded() {
				return
			}
			if v, ok := x.h.ViewByID(kit.ExplorerView); ok {
				vc := vc
				vc.Project, vc.Bare = w.Scope(), true
				x.drawView(c, "files", kit.ExplorerView, v, vc, 0)
			}
		})
	}
	if len(w.Projects) == 0 {
		if v, ok := x.h.ViewByID(kit.ExplorerView); ok {
			vc.Bare = true
			x.drawView(c, "files", kit.ExplorerView, v, vc, 0)
		}
	}
}

// repoNode is a repo's two lines: ▾ or ▸, its colour, name and ⌃n, its next step and its menu; then its state. A click opens it, or folds
// the open one's files.
func (x *Navigator) repoNode(c *ui.Ctx, w kit.WindowProjects, p core.Project, i int, open bool) {
	th := c.Theme()
	fill := render.Color{}
	if open && w.Many() {
		fill = th.C(tRepoOpen)
	}
	c.Row("node", ui.Style{W: ui.Flex(1), Fill: fill, Cross: ui.Center}, func(c *ui.Ctx) {
		if widget.Clickable(c, "repo", ui.Style{Dir: ui.Column, W: ui.Flex(1), Pad: ui.Insets{L: 10, R: 4, T: 5, B: 5}, Gap: 2, Label: p.Name,
			Tooltip: whereIs(p), Selected: open, Help: navHelp + "#repos"}, func(c *ui.Ctx) {
			c.Row("l1", ui.Style{W: ui.Flex(1), Gap: 6, Cross: ui.Center}, func(c *ui.Ctx) {
				twisty, name := "▸", th.C(tRepoFolded)
				if open {
					name = th.C(tRepoName)
					if !w.Folded() {
						twisty = "▾"
					}
				}
				c.Box("tw", ui.Style{W: ui.Px(9)}, func(c *ui.Ctx) { c.Text("t", twisty, widget.Mono(11, typeset.Normal, th.C(tNavHead))) })
				c.Box("sq", ui.Style{W: ui.Px(8), H: ui.Px(8), Radius: 2, Fill: w.Colour(th, p.Name)}, nil)
				c.Row("n", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) { c.Text("n", p.Name, widget.Mono(11, typeset.SemiBold, name)) })
				if i < 9 && w.Many() {
					c.Box("key", ui.Style{Pad: ui.PadXY(4, 1), Radius: 3, Stroke: th.C(tRepoKeyEdge), Border: 1}, func(c *ui.Ctx) {
						c.Text("k", fmt.Sprintf("⌃%d", i+1), widget.Mono(9, typeset.Normal, th.C(tRepoKey)))
					})
				}
			})
			line := x.stateLine(p)
			c.Row("l2", ui.Style{W: ui.Flex(1), Pad: ui.Insets{L: 15}, Gap: 4, Cross: ui.Center, Clip: true}, func(c *ui.Ctx) {
				for i, part := range line {
					if i > 0 && !part.dot && !strings.HasPrefix(part.text, "↑") && !strings.HasPrefix(part.text, "↓") {
						c.Text(fmt.Sprint("sep", i), "·", widget.Mono(10, typeset.Normal, th.C(tNavHead)))
					}
					if part.dot {
						c.Box(fmt.Sprint("dot", i), ui.Style{W: ui.Px(6), H: ui.Px(6), Radius: 3, Fill: part.tone}, nil)
					}
					c.Text(i, part.text, widget.Mono(10, typeset.Normal, part.tone))
				}
			})
		}).Clicked {
			x.clickRepo(w, p, open)
		}
		next, ok := uireg.RepoNext(x.h, p.Name, p.Dir)
		if ok && !p.ReadOnly && widget.Button(c, "next", next.Label, widget.ButtonOpts{Ghost: true, Busy: next.Busy != "", BusyLabel: next.Busy,
			Disabled: !x.h.Available(next.Command, next.Args), Help: navHelp + "#repos"}) {
			kit.RunOrNotify(x.h, "navigator", next.Command, next.Args)
		}
		x.repoMenu(c, p, next, ok && !p.ReadOnly)
	})
}

// clickRepo opens a repo's node, or folds the open one's files.
func (x *Navigator) clickRepo(w kit.WindowProjects, p core.Project, open bool) {
	if !w.Many() {
		return
	}
	if open {
		kit.RunOrNotify(x.h, "navigator", "project.fold", nil)
		return
	}
	kit.RunOrNotify(x.h, "navigator", "project.open", registry.Args{"project": p.Name})
}

// whereIs is where a repo is on this machine: its directory, and the checkout it's a worktree of.
func whereIs(p core.Project) string {
	s := kit.TildePath(p.Dir)
	if p.Repo != "" && p.Repo != p.Dir {
		s += " · worktree of " + kit.TildePath(p.Repo)
	}
	return s
}

// repoMenu is a repo's ⋯: its next step, its own tools, its Git and pull request, search in it, a terminal there; then
// where it is: its path copied or shown in the file manager, and the session's Workspace.
func (x *Navigator) repoMenu(c *ui.Ctx, p core.Project, next uireg.RepoStep, hasNext bool) {
	type item struct {
		label, command string
		args           registry.Args
	}
	reveal := "Reveal in file manager"
	if runtime.GOOS == "darwin" {
		reveal = "Reveal in Finder"
	}
	var items []item
	if hasNext && next.Busy == "" {
		items = append(items, item{next.Label, next.Command, next.Args})
	}
	items = append(items, []item{
		{"Uncommitted", "explorer.scope.set", registry.Args{"scope": "uncommitted", "project": p.Name}},
		{"Git", "navigator.tool.open", registry.Args{"name": "git", "project": p.Name}},
		{"Pull request", "navigator.tool.open", registry.Args{"name": "pull-request", "project": p.Name}},
		{"Search in " + p.Name, "navigator.tool.open", registry.Args{"name": "search", "project": p.Name}},
		{"Terminal here", "term.open", registry.Args{"dir": p.Dir}},
		{},
		{"Copy path", "explorer.path.copy", registry.Args{"path": p.Dir}},
		{reveal, "system.reveal", registry.Args{"path": p.Dir}},
		{"Workspace", "workspace.open", nil},
	}...)
	var shown []item
	var menu []widget.MenuItem
	for _, it := range items {
		if it.command == "navigator.tool.open" && !x.hasTool(it.args.String("name")) {
			continue
		}
		shown = append(shown, it)
		if it.command == "" {
			menu = append(menu, widget.MenuItem{Separator: true})
			continue
		}
		menu = append(menu, widget.MenuItem{Label: it.label, Disabled: !x.h.Available(it.command, it.args), Help: navHelp + "#repos"})
	}
	if i := widget.MenuButton(c, "menu", menu, widget.MenuButtonOpts{Label: p.Name + "'s tools", Glyph: "⋯", Size: 22, Help: navHelp + "#repos"}); i >= 0 {
		kit.RunOrNotify(x.h, "navigator", shown[i].command, shown[i].args)
	}
}

// hasTool says the session in front has the tool called name.
func (x *Navigator) hasTool(name string) bool {
	for _, t := range uireg.NavTools(x.h, x.front()) {
		if t.Name == name {
			return true
		}
	}
	return false
}

// statePart is one piece of a repo's state line, in its colour.
type statePart struct {
	text string
	tone render.Color
	dot  bool
}

// stateLine is a repo node's second line: branch and ahead/behind, its changes ("read-only" for a repo the session
// only reads), then what plugins add (a PR, CI).
func (x *Navigator) stateLine(p core.Project) []statePart {
	th := x.h.CurrentTheme()
	if th == nil {
		return nil
	}
	faint := th.C(theme.FgFaint)
	var out []statePart
	st := kit.Git(x.h).Tree(p.Dir).State()
	branch := p.Branch
	if st != nil && st.Branch != "" {
		branch = st.Branch
	}
	if branch != "" {
		out = append(out, statePart{text: branch, tone: faint})
	}
	if st != nil {
		if st.Ahead > 0 {
			out = append(out, statePart{text: fmt.Sprintf("↑%d", st.Ahead), tone: th.C(tRepoAhead)})
		}
		if st.Behind > 0 {
			out = append(out, statePart{text: fmt.Sprintf("↓%d", st.Behind), tone: th.C(tRepoAhead)})
		}
		if p.ReadOnly {
			out = append(out, statePart{text: "read-only", tone: faint})
		} else if n := kit.UncommittedCount(st); n > 0 {
			out = append(out, statePart{text: fmt.Sprintf("%d changed", n), tone: th.C(tRepoChanged)})
		}
	}
	parts := uireg.RepoLineParts(x.h, p.Name, p.Dir)
	for _, s := range parts {
		out = append(out, statePart{text: s.Text, tone: kit.TokenColour(th, s.Style, faint), dot: s.Dot})
	}
	if st != nil && !p.ReadOnly && kit.UncommittedCount(st) == 0 && len(parts) == 0 {
		out = append(out, statePart{text: "clean", tone: faint})
	}
	return out
}

// workspace is the Workspace section, a session's in place of Repos while it has none: its own directory's files.
func (x *Navigator) workspace(c *ui.Ctx, _ uireg.ViewCtx) {
	root := x.front().Dir
	items, loading := x.dirs.Items(root, "")
	if len(items) == 0 {
		if !loading {
			widget.PaneNote(c, "empty", "Nothing here yet.")
		}
		return
	}
	res := widget.Tree(c, "tree", items, widget.TreeOpts{Height: ui.Flex(1), Label: "Workspace", Help: navHelp + "#workspace"})
	if res.Toggled != "" {
		x.dirs.ReadOpened(res.Toggled, "")
	}
	if p := x.dirs.Path(res.Activated, ""); p != "" {
		kit.RunOrNotify(x.h, "navigator", "editor.open", registry.Args{"path": p})
	}
}
