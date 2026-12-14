// Package navigator is a session's left column: its tools in its head (search, tests, debug), and an outline of its
// sections under them (requests, repos and their files, a plan's docs), which plugins add to.
package navigator

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/draw"
	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/app/kit/statefile"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

const (
	navHelp = "shell/navigator"
	// FormOption is how a window's navigator starts: wide, narrow (its icon strip), or auto, wide at navWideAt and up.
	FormOption = "navigator.form"
	// KeyMode is the focused navigator's keys.
	KeyMode = "navigator"
)

// Navigator is the session's left column. Views opened docked on the left show in it: as its sections, its tools, or,
// for a view it has neither for, a tool of the view's own.
type Navigator struct {
	kit.Disposer
	DirState func(string) string
	h        plugin.Host
	state    *statefile.StateFile
	form     string               // the window's own: wide or narrow; "" follows the option
	tool     string               // the tool taking the column; "" for the outline
	project  string               // the project the tool was opened for
	adhoc    adhocView            // the view docked on the left that's a tool of its own
	folded   map[string]bool      // sections folded, by name
	peek     bool                 // folded, the navigator shows over the content while the pointer rests on its strip
	asked    map[string]int       // the times each section or tool was opened, so it takes focus each time
	width    float32              // the window, last frame
	split    widget.SplitState    // its width as dragged
	shares   widget.OutlineShares // the sections' shares of its height, as dragged
	resizing bool                 // a rule between its sections is held, this frame
	drawn    []drawnView          // the views it drew last frame, and where
	kept     []byte               // its state as last written or read for the directory
	dirs     *draw.DirTree        // the Workspace section's folders
}

// drawnView is a view the navigator drew, and where, for a right-click's menu.
type drawnView struct {
	rect                  render.Rect
	id, instance, project string
}

// adhocView is a view opened docked on the left that no tool or section shows: it takes the column as a tool.
type adhocView struct{ id, instance, project, title string }

// adhoc is the tool name of the column showing an adhocView.
const adhoc = "view"

// navState is what the navigator keeps for a directory: its form, the tool taking it, and the sections folded.
type navState struct {
	Form     string             `json:"form,omitempty"`
	Tool     string             `json:"tool,omitempty"`
	Project  string             `json:"project,omitempty"`
	View     *savedTab          `json:"view,omitempty"` // the view that's a tool of its own
	Folded   []string           `json:"folded,omitempty"`
	Unfolded []string           `json:"unfolded,omitempty"` // those that start folded, unfolded
	Width    float32            `json:"width,omitempty"`    // as dragged; 0 for the default
	Shares   map[string]float32 `json:"shares,omitempty"`   // the sections' shares of the height, as dragged
}

type savedTab struct {
	ID      string `json:"id"`
	Project string `json:"project,omitempty"`
	Title   string `json:"title,omitempty"`
}

func (x *Navigator) Manifest() plugin.Manifest { return plugin.Manifest{ID: "navigator"} }

func (x *Navigator) Activate(_ context.Context, h plugin.Host) error {
	x.h, x.folded, x.asked, x.shares = h, map[string]bool{}, map[string]int{}, widget.OutlineShares{}
	x.dirs = draw.NewDirTree(h)
	x.Add(registry.DisposeFunc(x.dirs.Close))
	// Its form, tool and folds are the directory's: the state file hands them over as the window moves.
	x.state = statefile.NewStateFile(h, statefile.StateFileOpts{Name: "navigator", Path: func() string { return x.DirState("navigator") }, Load: x.load,
		Leave: x.snapshot})
	x.Add(registry.DisposeFunc(x.state.Close))
	x.Add(h.Option(registry.OptionSpec{Name: FormOption, Type: registry.Enum, Values: []string{"auto", "wide", "narrow"}, Default: "auto",
		Scopes: registry.ScopeUser, Help: "How a window's navigator starts: wide, narrow (its icon strip), or auto, wide in a window 1400px wide or more. «/» switch a window's, which it remembers."}))
	for _, c := range x.commands() {
		x.Add(h.Command(c))
	}
	for _, k := range x.keymaps() {
		x.Add(h.Keymap(k))
	}
	for _, c := range x.contributions() {
		x.Add(h.Contribute(c))
	}
	x.Add(h.View(kit.NavigatorView, uireg.ViewFunc(func(vc uireg.ViewCtx) ui.Node {
		return &ui.Func{Key: "navigator", Fn: func(c *ui.Ctx) { x.build(c, vc) }}
	})))
	return nil
}

// load takes what was kept for the directory: nil for nothing.
func (x *Navigator) load(b []byte) {
	var st navState
	if b != nil && json.Unmarshal(b, &st) != nil {
		return
	}
	x.form, x.tool, x.project, x.adhoc, x.folded, x.peek, x.kept = st.Form, st.Tool, st.Project, adhocView{}, map[string]bool{}, false, b
	x.split, x.shares = widget.SplitState{Size: st.Width}, widget.OutlineShares{}
	maps.Copy(x.shares, st.Shares)
	if v := st.View; v != nil && st.Tool == adhoc {
		x.adhoc = adhocView{id: v.ID, project: v.Project, title: v.Title}
	}
	for _, name := range st.Folded {
		x.folded[name] = true
	}
	for _, name := range st.Unfolded {
		x.folded[name] = false
	}
}

// snapshot is the navigator's state to keep. A view with an instance doesn't outlive the window, so it isn't kept.
func (x *Navigator) snapshot() []byte {
	st := navState{Form: x.form, Tool: x.tool, Project: x.project, Width: x.split.Size, Shares: x.shares}
	if x.tool == adhoc {
		if x.adhoc.instance != "" {
			st.Tool = ""
		} else {
			st.View = &savedTab{ID: x.adhoc.id, Project: x.adhoc.project, Title: x.adhoc.title}
		}
	}
	for name, folded := range x.folded {
		if folded {
			st.Folded = append(st.Folded, name)
		} else {
			st.Unfolded = append(st.Unfolded, name)
		}
	}
	slices.Sort(st.Folded)
	slices.Sort(st.Unfolded)
	b, _ := json.Marshal(st)
	return b
}

// keep writes the navigator's state for the directory when it's changed.
func (x *Navigator) keep() {
	// A write each frame of a drag can come back from the file as someone else's and reload it mid-drag.
	if x.split.Dragging() || x.resizing {
		return
	}
	if b := x.snapshot(); !bytes.Equal(b, x.kept) && !(x.kept == nil && string(b) == "{}") {
		x.kept = b
		x.state.Write(b)
	}
}

// contributions are its own: the Repos section (Workspace in a session with no repos), Search, and the left edge.
func (x *Navigator) contributions() []registry.Contribution {
	return []registry.Contribution{
		uireg.NavSection{Name: "repos", Title: "Repos", Icon: "files", Order: 20, View: kit.ExplorerView, Grow: true, Build: x.repos},
		uireg.NavSection{Name: "workspace", Title: "Workspace", Icon: "files", Order: 20, Grow: true, Replaces: "repos", Build: x.workspace,
			When: func(se core.SessionState) bool { return se.ID != "" && se.Dir != "" && len(se.Projects) == 0 }},
		uireg.NavTool{Name: "search", Title: "Search", Icon: "search", Order: 10, View: kit.SearchView},
		uireg.EdgeHost{Name: "navigator", Edge: "left", Open: x.open, Close: x.close, Shown: x.shown, At: x.viewAt},
	}
}

// commands are its own, and the projects': open one, move it, fold it.
func (x *Navigator) commands() []registry.Command {
	h := x.h
	return []registry.Command{
		{ID: "navigator.form.set", Grant: registry.Open, Title: "Make this window's navigator {form}: wide, or narrow (its icon strip); with neither, switch",
			Args: []registry.Arg{registry.StringArg("form")}, Run: func(_ registry.Ctx, a registry.Args) error {
				f := a.String("form")
				if f == "" {
					f = map[bool]string{true: "narrow", false: "wide"}[x.wide()]
				}
				if f != "wide" && f != "narrow" {
					return fmt.Errorf("a navigator is wide or narrow, not %q", f)
				}
				x.form, x.peek = f, false
				x.keep()
				return nil
			}},
		{ID: "navigator.section.toggle", Grant: registry.Open, Title: "Fold a section of the navigator, {name}, or unfold it", Args: []registry.Arg{registry.StringArg("name")},
			Run: func(_ registry.Ctx, a registry.Args) error {
				name := a.String("name")
				s, ok := x.section(name)
				if !ok {
					return fmt.Errorf("no navigator section %q", name)
				}
				x.folded[name] = !x.isFolded(s)
				return nil
			}},
		{ID: "navigator.tool.open", Grant: registry.Open, Title: "Show a tool of the navigator, {name}, in its column (for a {project}): search, git, tests, debug…; one with a command runs it, as workspace opens its tab",
			Args: []registry.Arg{registry.StringArg("name"), registry.StringArg("project")}, Run: func(ctx registry.Ctx, a registry.Args) error {
				t, ok := uireg.NavToolNamed(h, a.String("name"))
				if !ok {
					return fmt.Errorf("no navigator tool %q", a.String("name"))
				}
				if t.Command != "" {
					return h.Run(ctx, t.Command, t.Args)
				}
				// Through view.open, so a lazy plugin's view loads first.
				return h.Run(ctx, "view.open", registry.Args{"id": t.View, "place": "dock", "edge": "left", "title": t.Title, "project": a.String("project")})
			}},
		{ID: "navigator.tool.close", Grant: registry.Open, Title: "Put the navigator's tool away, back to its outline", Available: func(registry.Args) bool { return x.tool != "" },
			Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error { x.tool, x.adhoc = "", adhocView{}; return nil }},
		{ID: "project.open", Grant: registry.Open, Title: "Open a project of the session in the navigator: {project}, or the {index}th",
			Available: func(a registry.Args) bool { _, ok := x.target(a); return ok },
			Args:      []registry.Arg{registry.AnyArg("index"), registry.StringArg("project")},
			Run: func(_ registry.Ctx, a registry.Args) error {
				p, ok := x.target(a)
				if !ok {
					return fmt.Errorf("no project %v", a.String("project"))
				}
				return x.openProject(p)
			}},
		{ID: "project.move", Grant: registry.Open, Title: "Move a project of the session in front, {project}, to the {index}th place",
			Available: func(a registry.Args) bool {
				_, ok := x.target(registry.Args{"project": a.String("project")})
				return ok
			},
			Args: []registry.Arg{registry.IntArg("index"), registry.StringArg("project")}, Run: func(_ registry.Ctx, a registry.Args) error {
				w := kit.ProjectsHere(h)
				p, ok := w.Project(a.String("project"))
				if !ok || w.Session == nil {
					return fmt.Errorf("no project %q", a.String("project"))
				}
				if i := a.Int("index"); i < 1 || i > len(w.Projects) {
					return fmt.Errorf("no place %d among %d projects", i, len(w.Projects))
				}
				return h.Apply(core.ProjectMoved{ID: w.Session.ID, Project: p.Name, Index: a.Int("index") - 1})
			}},
		{ID: "project.fold", Grant: registry.Open, Title: "Fold the open project's files away in the navigator, or unfold them: {folded}; with neither, switch",
			Available: func(registry.Args) bool { w := kit.ProjectsHere(h); return w.Session != nil && w.Many() },
			Args:      []registry.Arg{registry.AnyArg("folded")},
			Run: func(_ registry.Ctx, a registry.Args) error {
				w := kit.ProjectsHere(h)
				if w.Session == nil {
					return errors.New("no session in front")
				}
				folded := !w.Session.ProjectUI.Folded
				if v, ok := a["folded"].(bool); ok {
					folded = v
				}
				return h.Apply(core.ProjectFolded{ID: w.Session.ID, Folded: folded})
			}},
	}
}

// keymaps are the navigator's keys: a section's opens it, a tool's shows it or puts it away; the projects' ⌃n, and its
// form.
func (x *Navigator) keymaps() []registry.Keymap {
	left := func(id, title string) registry.Args {
		return registry.Args{"id": id, "place": "dock", "edge": "left", "title": title}
	}
	out := []registry.Keymap{
		{Mode: "global", Keys: "<D-F>", Command: "view.toggle", Args: left(kit.SearchView, "Search"), Desc: "Search"},
		{Mode: "global", Keys: "<D-R>", Command: "view.open", Args: left(kit.RequestsView, "Requests"), Desc: "Requests"},
		{Mode: "global", Keys: "<D-G>", Command: "view.toggle", Args: left(prui.GitView, "Git"), Desc: "Git"},
		{Mode: "global", Keys: "<D-b>", Command: "navigator.form.set", Desc: "Fold or widen the navigator"},
		{Mode: KeyMode, Keys: "/", Command: "omnibox.open", Desc: "Go to a request, file or symbol"},
	}
	for n := 1; n <= 9; n++ {
		out = append(out, registry.Keymap{Mode: "global", Keys: fmt.Sprintf("<C-%d>", n), Command: "project.open", Args: registry.Args{"index": n},
			Desc: fmt.Sprintf("Project %d", n)})
	}
	return out
}

// target is the project a project.open names: by name, or by its place (1-based).
func (x *Navigator) target(a registry.Args) (core.Project, bool) {
	w := kit.ProjectsHere(x.h)
	if name := a.String("project"); name != "" {
		return w.Project(name)
	}
	if i := a.Int("index"); i >= 1 && i <= len(w.Projects) {
		return w.Projects[i-1], true
	}
	return core.Project{}, false
}

// openProject makes p the open repo in the Repos section, unfolded and in view.
func (x *Navigator) openProject(p core.Project) error {
	w := kit.ProjectsHere(x.h)
	if w.Session == nil {
		return nil
	}
	x.tool, x.folded["repos"] = "", false
	if err := x.h.Apply(core.ProjectOpened{ID: w.Session.ID, Project: p.Name}); err != nil {
		return err
	}
	if w.Session.ProjectUI.Folded {
		return x.h.Apply(core.ProjectFolded{ID: w.Session.ID, Folded: false})
	}
	return nil
}

// section is the section named name, of the session in front.
func (x *Navigator) section(name string) (uireg.NavSection, bool) {
	for _, s := range uireg.NavSections(x.h, x.front()) {
		if s.Name == name {
			return s, true
		}
	}
	return uireg.NavSection{}, false
}

// isFolded says the section s is folded: as it was left, else as it starts.
func (x *Navigator) isFolded(s uireg.NavSection) bool {
	if f, ok := x.folded[s.Name]; ok {
		return f
	}
	return s.Folded
}

// isSection says one of se's sections shows the view id: it opens there, never as a tool of its own.
func (x *Navigator) isSection(se core.SessionState, id string) bool {
	return slices.ContainsFunc(uireg.NavSections(x.h, se), func(s uireg.NavSection) bool { return s.View == id })
}

// front is the session in front, or none.
func (x *Navigator) front() core.SessionState {
	if s, ok := x.h.Session(x.h.State().Focus); ok {
		return s.Snapshot()
	}
	return core.SessionState{}
}

// open shows a view opened docked on the left: its tool, else its section unfolded, else a tool of its own.
func (x *Navigator) open(id, instance, project, title string) bool {
	se := x.front()
	defer func() { x.peek = false }()
	for _, t := range uireg.NavTools(x.h, se) {
		if t.View == id {
			x.tool, x.project, x.adhoc = t.Name, project, adhocView{}
			x.reveal(toolAsk)
			return true
		}
	}
	for _, s := range uireg.NavSections(x.h, se) {
		if s.View == id {
			x.tool, x.folded[s.Name] = "", false
			x.reveal(s.Name)
			return true
		}
	}
	x.tool, x.adhoc = adhoc, adhocView{id: id, instance: instance, project: project, title: title}
	x.reveal(toolAsk)
	return true
}

// toolAsk is the tool column's key in Navigator.asked.
const toolAsk = "\x00tool"

// reveal widens the navigator for what was just opened in it, folded or not drawn yet, and has the section (or the tool
// column) take focus.
func (x *Navigator) reveal(asked string) {
	if x.width == 0 || !x.wide() {
		x.form = "wide"
	}
	x.asked[asked]++
}

// close puts a view the navigator shows away: its tool back to the outline, or its section folded.
func (x *Navigator) close(id, instance, project string) bool {
	if !x.shown(id, instance, project) {
		return false
	}
	if x.tool != "" {
		x.tool, x.adhoc = "", adhocView{}
		return true
	}
	for _, s := range uireg.NavSections(x.h, x.front()) {
		if s.View == id {
			x.folded[s.Name] = true
		}
	}
	return true
}

// shown says the navigator shows the view id: its tool's, or an unfolded section's while no tool takes the column; folded
// to its icons, it shows none.
func (x *Navigator) shown(id, instance, project string) bool {
	if !x.wide() && !x.peek {
		return false
	}
	if x.tool == adhoc {
		return x.adhoc.id == id && (instance == "" || x.adhoc.instance == instance) && (project == "" || x.adhoc.project == project)
	}
	if x.tool != "" {
		t, ok := uireg.NavToolNamed(x.h, x.tool)
		return ok && t.View == id && (project == "" || x.project == "" || x.project == project)
	}
	for _, s := range uireg.NavSections(x.h, x.front()) {
		if s.View == id && !x.isFolded(s) {
			return true
		}
	}
	return false
}

// wide says the navigator is wide: the window's form, else the option's, auto being wide in a window 1400px wide or
// more.
func (x *Navigator) wide() bool {
	switch f := x.form; f {
	case "wide", "narrow":
		return f == "wide"
	}
	switch f, _ := registry.Option[string](x.h.Options(), FormOption, registry.At{}); f {
	case "wide", "narrow":
		return f == "wide"
	}
	return x.width == 0 || x.width >= navWideAt
}

// viewAt is the view the navigator drew at (px, py) last frame.
func (x *Navigator) viewAt(px, py float32) (id, instance, project string, ok bool) {
	for _, d := range x.drawn {
		if px >= d.rect.Min.X && px < d.rect.Max.X && py >= d.rect.Min.Y && py < d.rect.Max.Y {
			return d.id, d.instance, d.project, true
		}
	}
	return "", "", "", false
}
