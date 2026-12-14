package gitui

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/liamg/oriel/app/kit/draw"
	"github.com/liamg/oriel/app/kit/icons"
	"github.com/liamg/oriel/app/kit/work"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/gitx"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/services"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// ExplorerKeyMode is the keymap mode of the focused Explorer, for its fugitive-style keys.
const ExplorerKeyMode = "explorer"

var explorerScopes = []string{"changed", "uncommitted", "all"}

// Explorer is the Explorer view and its keys.
type Explorer struct {
	kit.Disposer
	Git *Git
	h   plugin.Host

	kept        map[core.SessionID]explorerKept // each session's, as read from Host.Kept
	cols        struct{ status, lines, diag bool }
	changedOnly bool
	hidden      bool   // All shows dot files that haven't changed
	selected    string // the selected row's id: a repo path, a directory "dir/", or a section
	reveal      string // a file to select in All once it's drawn, by its absolute path
	bare        bool   // drawn in the navigator: a file it opens goes beside what's in front
	hunks       explorerHunks
	work        *gitTree // the work tree of the project last drawn
	index       *explorerIndex
	rows        struct {
		key   explorerRowsKey
		items []widget.TreeItem
	}
	scratch *draw.DirTree                         // the agent's scratchpad, under All
	ignored *draw.DirTree                         // what's in the ignored folders opened in All
	pads    *plugin.Cache[core.SessionID, string] // each session's scratchpad on this machine; "" for none
	badges  []fileBadge                           // the file badges' counts, as this frame draws them
	ask     *fileAsk                              // the name the file dialog asks for, while it's open
}

// explorerRowsKey is what a scope's rows are built from, so they're built again only when it changes.
type explorerRowsKey struct {
	st                             *gitx.State
	sc                             gitx.Scope
	th                             *theme.Resolved
	root                           string
	changedOnly, hidden, statusCol bool
	bare                           bool      // drawn in the navigator: All's files without the root its repo's node is
	layout                         string    // Changed's
	ignored                        int       // All's: what's been read of its ignored folders
	hunks                          hunksMark // the hunks Uncommitted shows
}

// hunksMark is the hunks' state, as Uncommitted's rows show it.
type hunksMark struct {
	path   string
	loaded bool
	gen    int
}

// explorerIndex is what rows look up in a git state, built once per state.
type explorerIndex struct {
	st          *gitx.State
	uncommitted int
	scopes      [3]*scopeIndex
}

// scopeIndex is a scope's files by row id, and how many changed files each directory ("dir/") holds.
type scopeIndex struct {
	count    int
	add, del int // lines, over its files
	byID     map[string]gitx.FileState
	changed  map[string]int
	areas    map[string]int // files per Uncommitted section id
}

// indexFor is st's index, built on first use.
func (e *Explorer) indexFor(st *gitx.State) *explorerIndex {
	if e.index == nil || e.index.st != st {
		e.index = &explorerIndex{st: st, uncommitted: kit.UncommittedCount(st)}
	}
	return e.index
}

// uncommittedHas says whether Uncommitted lists path, in any of its sections.
func (x *explorerIndex) uncommittedHas(path string) bool {
	s := x.scope(gitx.Uncommitted)
	for _, a := range []gitx.Area{gitx.Staged, gitx.Unstaged, gitx.Untracked} {
		if _, ok := s.byID[a.String()+"\x00"+path]; ok {
			return true
		}
	}
	return false
}

func (x *explorerIndex) scope(sc gitx.Scope) *scopeIndex {
	if s := x.scopes[sc]; s != nil {
		return s
	}
	s := &scopeIndex{count: x.st.Count(sc), byID: map[string]gitx.FileState{}, changed: map[string]int{}, areas: map[string]int{}}
	for _, f := range x.st.Files(sc) {
		id := "\x00" + f.Path
		if sc == gitx.Uncommitted {
			id = f.Area.String() + id
		}
		if _, ok := s.byID[id]; !ok {
			s.byID[id] = f
		}
		s.add, s.del = s.add+f.Add, s.del+f.Del
		s.areas["\x01"+f.Area.String()]++
		if f.Code == 0 {
			continue
		}
		for i := range len(f.Path) {
			if f.Path[i] == '/' {
				s.changed[f.Path[:i+1]]++
			}
		}
	}
	x.scopes[sc] = s
	return s
}

// git is the work tree the Explorer shows: its project's.
func (e *Explorer) git() *gitTree {
	if e.work != nil {
		return e.work
	}
	return &e.Git.gitTree
}

// explorerHunks are the staged and unstaged hunks of the file last selected in Uncommitted.
type explorerHunks struct {
	mu       sync.Mutex
	path     string
	loaded   bool
	loading  bool
	since    time.Time // when the loading began
	staged   []gitx.Hunk
	unstaged []gitx.Hunk
	err      error // why git couldn't read them
	gen      int   // moves when the hunks or their path do
	busy     work.Busy
}

// show makes path the file whose hunks these are: another's are dropped, to be read again.
func (x *explorerHunks) show(path string) {
	if x.path != path {
		x.path, x.loaded, x.staged, x.unstaged, x.err = path, false, nil, nil, nil
		x.gen++
	}
}

func (x *explorerHunks) mark() hunksMark {
	x.mu.Lock()
	defer x.mu.Unlock()
	return hunksMark{x.path, x.loaded, x.gen}
}

func (e *Explorer) Manifest() plugin.Manifest { return plugin.Manifest{ID: "explorer"} }

func (e *Explorer) Activate(_ context.Context, h plugin.Host) error {
	e.Add(h.Contribute(registry.Busy{Name: "explorer", Busy: e.hunks.busy.Busy}))
	e.h = h
	if e.Git != nil {
		e.Git.scope = e.scope
		e.Add(registry.DisposeFunc(func() { e.Git.scope = nil }))
	}
	e.kept = map[core.SessionID]explorerKept{}
	e.cols.status, e.cols.lines, e.cols.diag = true, true, true
	for _, c := range append(e.commands(), e.fileCommands()...) {
		e.Add(h.Command(c))
	}
	for _, m := range e.fileMenu() {
		e.Add(h.Contribute(m))
	}
	e.Add(h.View(kit.OverlayPrefix+"explorer-ask", e.askOverlay()))
	for i, s := range explorerScopes {
		e.Add(h.Keymap(registry.Keymap{Mode: "global", Keys: fmt.Sprintf("<M-%d>", i+1), Command: "explorer.scope.set", Args: registry.Args{"scope": s},
			Desc: "Explorer: " + s}))
	}
	e.Add(h.Keymap(registry.Keymap{Mode: "global", Keys: "<M-c>", Command: "explorer.changed_only.toggle", Desc: "Explorer: changed only"}))
	e.Add(h.Keymap(registry.Keymap{Mode: "global", Keys: "<D-E>", Command: "explorer.file.reveal", Desc: "Repos and files: the open file"}))
	for _, k := range []registry.Keymap{
		{Keys: "s", Command: "explorer.stage", Desc: "Stage or unstage"},
		{Keys: "u", Command: "explorer.unstage", Desc: "Unstage"},
		{Keys: "x", Command: "explorer.discard", Desc: "Discard"},
		{Keys: "=", Command: "explorer.diff.open", Desc: "Diff"},
		{Keys: "o", Command: "explorer.file.open", Desc: "Open in the editor"},
		{Keys: "c", Command: "explorer.commit", Desc: "Commit"},
		{Keys: "C", Command: "explorer.commit", Args: registry.Args{"all": true}, Desc: "Commit all"},
		{Keys: "q", Command: "view.close", Desc: "Close"},
		{Keys: "<Esc>", Command: "view.close", Args: registry.Args{"docked": true}, Desc: "Close"},
	} {
		k.Mode = ExplorerKeyMode
		e.Add(h.Keymap(k))
	}
	e.watchScratch()
	e.watchIgnored()
	e.Add(h.View(kit.ExplorerView, explorerView{e}))
	e.Add(kit.Git(h).WatchWindow(func(string, []string) {
		e.hunks.mu.Lock()
		e.hunks.loaded = false
		e.hunks.mu.Unlock()
	}))
	e.Add(kit.OnDirChanged(h, "the explorer's selection is of its directory", func(kit.DirChanged) {
		e.selected, e.work, e.rows.key = "", nil, explorerRowsKey{}
	}))
	return nil
}

func (e *Explorer) commands() []registry.Command {
	h := e.h
	show := func(ctx registry.Ctx) error {
		if kit.Showing(h, kit.ExplorerView, "") {
			return nil
		}
		return h.Run(ctx, "view.open", kit.ViewArgs(kit.ExplorerView, "Explorer", 0))
	}
	return []registry.Command{
		{ID: "explorer.scope.set", Grant: registry.Open, Title: "Show the Explorer in a {scope}: changed, uncommitted or all; on a {project} of the session",
			Args: []registry.Arg{registry.StringArg("project"), registry.StringArg("scope")}, Run: func(ctx registry.Ctx, a registry.Args) error {
				i := slices.Index(explorerScopes, a.String("scope"))
				if i < 0 {
					return fmt.Errorf("no scope %q: changed, uncommitted or all", a.String("scope"))
				}
				if p := a.String("project"); p != "" {
					if err := h.Run(ctx, "project.open", registry.Args{"project": p}); err != nil {
						return err
					}
				}
				e.keep(func(k *explorerKept) { k.Scope = explorerScopes[i] })
				return show(ctx)
			}},
		{ID: "explorer.file.reveal", Grant: registry.Open, Title: "Show the open file in the Explorer: its repo's tree on All, the file picked", Args: registry.NoArgs,
			Run: func(ctx registry.Ctx, _ registry.Args) error {
				e.keep(func(k *explorerKept) { k.Scope = "all" })
				if eds, ok := services.EditorsOf(h); ok {
					if b, ok := eds.Current(); ok && b.Path != "" {
						e.reveal = b.Path
						if p, ok := kit.ProjectsHere(h).ProjectOf(b.Path); ok {
							if err := h.Run(ctx, "project.open", registry.Args{"project": p.Name}); err != nil {
								return err
							}
						}
					}
				}
				return h.Run(ctx, "view.open", kit.ViewArgs(kit.ExplorerView, "Explorer", 0))
			}},
		{ID: "explorer.changed_only.toggle", Grant: registry.Open, Title: "Show only changed files in All (toggle)", Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error {
			e.changedOnly = !e.changedOnly
			return nil
		}},
		{ID: "explorer.hidden.toggle", Grant: registry.Open, Title: "Show hidden files (dot files) in All (toggle)", Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error {
			e.hidden = !e.hidden
			return nil
		}},
		{ID: "explorer.stage", Grant: string(plugin.CapGit), Title: "Stage the selected file or hunk, or unstage it if it's staged", Args: registry.NoArgs, Run: func(ctx registry.Ctx, _ registry.Args) error {
			if h, staged, ok := e.selectedHunk(); ok {
				path, t := e.hunks.path, e.git()
				e.Git.async(func(ctx context.Context) error {
					repo := t.status.Repo()
					if staged {
						return repo.UnstageHunk(ctx, path, h)
					}
					work, err := os.ReadFile(t.abs(path))
					if err != nil {
						return err
					}
					return repo.StageHunk(ctx, path, work, h)
				}, t)
				return nil
			}
			f, ok := e.selectedFile()
			if !ok {
				return nil
			}
			if f.Area == gitx.Staged {
				return h.Run(ctx, "git.unstage", registry.Args{"path": e.git().abs(f.Path)})
			}
			return h.Run(ctx, "git.stage", registry.Args{"path": e.git().abs(f.Path)})
		}},
		{ID: "explorer.unstage", Grant: string(plugin.CapGit), Title: "Unstage the selected file", Args: registry.NoArgs, Run: func(ctx registry.Ctx, _ registry.Args) error {
			if f, ok := e.selectedFile(); ok {
				return h.Run(ctx, "git.unstage", registry.Args{"path": e.git().abs(f.Path)})
			}
			return nil
		}},
		{ID: "explorer.discard", Grant: string(plugin.CapGit), Title: "Discard the selected file's unstaged changes", Args: registry.NoArgs, Run: func(ctx registry.Ctx, _ registry.Args) error {
			if f, ok := e.selectedFile(); ok && f.Area != gitx.Staged {
				return h.Run(ctx, "git.discard", registry.Args{"path": e.git().abs(f.Path)})
			}
			return nil
		}},
		{ID: "explorer.commit", Grant: string(plugin.CapGit), Title: "Commit what's staged in the Explorer's repo ({all}: everything uncommitted)",
			Args: []registry.Arg{registry.BoolArg("all")}, Run: func(ctx registry.Ctx, a registry.Args) error {
				return h.Run(ctx, "git.commit", registry.Args{"root": e.git().Root(), "all": a.Bool("all")})
			}},
		{ID: "explorer.diff.open", Grant: registry.Open, Title: "Open the selected file's diff", Args: registry.NoArgs, Run: func(ctx registry.Ctx, _ registry.Args) error {
			if f, ok := e.selectedFile(); ok {
				return e.openDiff(ctx, f.Path)
			}
			return nil
		}},
		{ID: "explorer.file.open", Grant: registry.Open, Title: "Open the selected file in the editor", Args: registry.NoArgs, Run: func(ctx registry.Ctx, _ registry.Args) error {
			if f, ok := e.selectedFile(); ok {
				return h.Run(ctx, "editor.open", registry.Args{"path": e.git().abs(f.Path)})
			}
			return nil
		}},
	}
}

func (e *Explorer) Deactivate(ctx context.Context) error {
	e.hunks.busy.Wait()
	return e.Disposer.Deactivate(ctx)
}

// fileHunks are path's staged and unstaged hunks, read off the loop; nil until they're read.
func (e *Explorer) fileHunks(path string) (staged, unstaged []gitx.Hunk, ok bool) {
	x := &e.hunks
	x.mu.Lock()
	defer x.mu.Unlock()
	x.show(path)
	if !x.loaded && !x.loading {
		x.loading, x.since = true, kit.WindowNow(e.h)
		t := e.git()
		x.busy.Go(func() {
			ctx, repo := context.Background(), t.status.Repo()
			st, err := repo.StagedHunks(ctx, path)
			var un []gitx.Hunk
			if err == nil {
				work, _ := os.ReadFile(t.abs(path))
				un, err = repo.UnstagedHunks(ctx, path, work)
			}
			x.mu.Lock()
			if x.path == path {
				x.staged, x.unstaged, x.err, x.loaded = st, un, err, true
				x.gen++
			}
			x.loading = false
			x.mu.Unlock()
			e.h.Redraw()
		})
	}
	return x.staged, x.unstaged, x.loaded
}

// hunksLoading is the selected file's hunks as a load, while Uncommitted waits on them or git couldn't read them.
func (e *Explorer) hunksLoading(sc gitx.Scope) (widget.LoadState, bool) {
	x := &e.hunks
	x.mu.Lock()
	defer x.mu.Unlock()
	switch {
	case sc != gitx.Uncommitted || x.path == "":
		return widget.LoadState{}, false
	case x.err != nil:
		return widget.LoadState{Phase: widget.Failed, Err: x.err}, true
	case x.loaded || !x.loading:
		return widget.LoadState{}, false
	}
	return widget.LoadState{Phase: widget.Pending, Since: x.since}, true
}

// hunkRow is a hunk row's id: its side and index.
func hunkRow(side string, i int) string { return fmt.Sprintf("hunk\x00%s\x00%d", side, i) }

// selectedHunk is the selected hunk row's hunk, and whether it's staged.
func (e *Explorer) selectedHunk() (gitx.Hunk, bool, bool) {
	parts := strings.Split(e.selected, "\x00")
	if len(parts) != 3 || parts[0] != "hunk" {
		return gitx.Hunk{}, false, false
	}
	i, _ := strconv.Atoi(parts[2])
	st, un, ok := e.fileHunks(e.hunks.path)
	if !ok {
		return gitx.Hunk{}, false, false
	}
	hs := un
	if parts[1] == "staged" {
		hs = st
	}
	if i >= len(hs) {
		return gitx.Hunk{}, false, false
	}
	return hs[i], parts[1] == "staged", true
}

func (e *Explorer) session() core.SessionID { return e.h.State().Focus }

// shown is the status the Explorer shows: with line counts while it shows them.
func (e *Explorer) shown() *gitx.State {
	if e.cols.lines || e.scope() != gitx.All {
		return e.git().withCounts()
	}
	return e.git().State()
}

// selectedFile is the selected row's file, in the scope showing.
func (e *Explorer) selectedFile() (gitx.FileState, bool) {
	st := e.shown()
	if st == nil {
		return gitx.FileState{}, false
	}
	f, ok := e.indexFor(st).scope(e.scope()).byID[e.selected]
	return f, ok
}

// openDiff opens a file's diff, from a view that registers diff.open; until one does, the file. Uncommitted's is
// against HEAD, what isn't committed; Changed's the branch's against its base.
func (e *Explorer) openDiff(ctx registry.Ctx, p string) error {
	a := registry.Args{"root": e.git().Root(), "file": p}
	if e.scope() == gitx.Uncommitted {
		a["against"] = "head"
	}
	if e.h.Available("diff.open", a) {
		return e.h.Run(ctx, "diff.open", a)
	}
	return e.h.Run(ctx, "editor.open", registry.Args{"path": e.git().abs(p)})
}

// build draws the Explorer; bare, its host's heading has its scopes and options (Heading).
func (e *Explorer) build(c *ui.Ctx, bare bool) {
	e.bare = bare
	th := c.Theme()
	sc := e.scope()
	st := e.shown()
	var x *explorerIndex
	if st != nil {
		x = e.indexFor(st)
	}
	e.readBadges()
	c.Column("explorer", ui.Style{W: ui.Flex(1), H: ui.Flex(1), Fill: th.C(kit.TExplorerBg), Help: "files/explorer", Role: ui.RoleRegion, Label: "Explorer"}, func(c *ui.Ctx) {
		if e.git().ready && e.git().Root() == "" {
			c.Column("none", ui.Style{W: ui.Flex(1), Pad: ui.PadXY(14, 12), Gap: 6}, func(c *ui.Ctx) {
				c.Text("t", "Not a git repository", widget.MonoTok(c, 11.5, theme.FgMuted))
				c.Text("d", "Open a directory inside a work tree to see its changes.", widget.MonoTok(c, 10.5, theme.FgFaint))
			})
			return
		}
		if st == nil {
			c.Column("loading", ui.Style{W: ui.Flex(1), Pad: ui.PadXY(14, 12)}, func(c *ui.Ctx) {
				s := e.git().load()
				if s.Phase == widget.Ready {
					s = widget.LoadState{Phase: widget.Pending, Since: e.git().asked}
				}
				widget.Async(c, "tree", s, widget.AsyncOpts{Label: "Reading the work tree", Retry: e.Git.reload, Help: "files/explorer"}, nil)
			})
			return
		}
		if !bare {
			c.Row("scopes", ui.Style{W: ui.Flex(1), Pad: ui.Insets{L: 10, R: 8, T: 10, B: 6}, Gap: 6, Cross: ui.Center}, func(c *ui.Ctx) {
				chg, unc, all := x.scope(gitx.Changed).count, x.uncommitted, x.scope(gitx.All).count
				labels := []string{fmt.Sprintf("CHANGED %d", chg), fmt.Sprintf("UNCOMMITTED %d", unc), fmt.Sprintf("ALL %d", all)}
				i := int(sc)
				short := []string{fmt.Sprintf("CHG %d", chg), fmt.Sprintf("UNC %d", unc), fmt.Sprintf("ALL %d", all)}
				if widget.Segmented(c, "seg", labels, &i, widget.SegmentedOpts{Help: "files/explorer#scopes", Label: "Explorer scope", Short: short}) {
					e.keep(func(k *explorerKept) { k.Scope = explorerScopes[i] })
					sc = gitx.Scope(i)
				}
				e.options(c)
			})
		}
		e.subheader(c, st, sc)
		items := e.items(c, st, sc, bare)
		res := widget.Tree(c, fmt.Sprint("tree.", sc), items, widget.TreeOpts{Help: "files/explorer", Label: "Files", KeyMode: ExplorerKeyMode,
			DefaultFocus: true, Select: e.revealed(sc), Trailing: func(c *ui.Ctx, it widget.TreeItem, _ bool) { e.trailing(c, x.scope(sc), sc, it) }})
		e.selected = res.Selected
		if res.Activated != "" {
			e.activate(res.Activated, sc)
		}
		if res.Toggled != "" {
			e.scratch.ReadOpened(res.Toggled, scratchID)
			e.openedIgnored(res.Toggled, st)
		}
		if s, ok := e.hunksLoading(sc); ok {
			c.Row("hunks", ui.Style{W: ui.Flex(1), Pad: ui.PadXY(14, 6)}, func(c *ui.Ctx) {
				widget.Async(c, "wait", s, widget.AsyncOpts{Label: "Reading " + filepath.Base(e.hunks.path) + "'s hunks", Help: "files/explorer#keys"}, nil)
			})
		}
		if !bare || sc != gitx.All { // the navigator's repo node and heading say what All's hint would
			e.footer(c, sc)
		}
	})
}

// options is the cog at the scopes' right: a menu of All's columns and filters.
func (e *Explorer) options(c *ui.Ctx) {
	const help = "files/explorer#columns"
	widget.ToggleMenu(c, "options", []widget.ToolItem{
		{Key: "status", Label: "Status", On: &e.cols.status, Help: help},
		{Key: "lines", Label: "± lines", On: &e.cols.lines, Help: help},
		{Key: "diag", Label: "Diagnostics", On: &e.cols.diag, Help: help},
		{Key: "only", Label: "Changed only", On: &e.changedOnly, Help: help, Shortcut: "⌥C"},
		{Key: "hidden", Label: "Hidden files", On: &e.hidden, Help: help},
	}, widget.MenuButtonOpts{Label: "Explorer options", Size: 22, Help: help,
		Icon: func(c *ui.Ctx, fg render.Color) { icons.Icon(c, e.h, "icon", "settings", 13, fg) }})
}

// subheader is the line under the scopes: what Changed and Uncommitted compare with.
func (e *Explorer) subheader(c *ui.Ctx, st *gitx.State, sc gitx.Scope) {
	if sc == gitx.All {
		return
	}
	c.Row("sub", ui.Style{W: ui.Flex(1), H: ui.Px(26), Pad: ui.PadXY(12, 0), Gap: 6, Cross: ui.Center}, func(c *ui.Ctx) {
		switch sc {
		case gitx.Changed:
			base := st.Base
			if base == "" {
				base = "HEAD"
			}
			c.Text("vs", "vs "+base+"@"+st.BaseHash, widget.MonoTok(c, 10.5, theme.FgFaint))
			view := max(slices.Index(changedLayouts, e.layout()), 0)
			if widget.Segmented(c, "view", changedLayouts, &view, widget.SegmentedOpts{Help: "files/explorer#changed", Label: "Layout"}) {
				e.keep(func(k *explorerKept) { k.Layout = changedLayouts[view] })
			}
			c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
			x := e.indexFor(st).scope(gitx.Changed)
			widget.DiffStat(c, "total", x.add, x.del, widget.DiffStatOpts{})
		case gitx.Uncommitted:
			c.Text("vs", "vs HEAD", widget.MonoTok(c, 10.5, theme.FgFaint))
			c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
			x := e.indexFor(st).scope(gitx.Uncommitted)
			widget.DiffStat(c, "total", x.add, x.del, widget.DiffStatOpts{})
			if widget.Button(c, "commit", "Commit…", widget.ButtonOpts{Ghost: true, Key: "c", Help: "files/commit"}) {
				if err := e.h.Run(context.Background(), "explorer.commit", nil); err != nil {
					kit.NotifyError(e.h, "git.commit", err, true)
				}
			}
		}
	})
}

func (e *Explorer) footer(c *ui.Ctx, sc gitx.Scope) {
	hint := "⌥1 changed · ⌥2 uncommitted · ⌥3 all"
	switch sc {
	case gitx.Uncommitted:
		hint = "s stage · u unstage · x discard · o file · c commit"
	case gitx.Changed:
		hint = "⏎ diff · o file"
	}
	c.Row("footer", ui.Style{W: ui.Flex(1), H: ui.Px(28), Pad: ui.PadXY(12, 0), Cross: ui.Center, Stroke: c.Theme().C(theme.Line)}, func(c *ui.Ctx) {
		c.Text("keys", hint, widget.MonoTok(c, 10, theme.FgFaint))
	})
}

// activate opens a row: in Changed and Uncommitted its diff, in All the file.
func (e *Explorer) activate(id string, sc gitx.Scope) {
	if strings.HasPrefix(id, scratchID) {
		e.openScratch(id)
		return
	}
	_, p, _ := strings.Cut(id, "\x00")
	abs := e.git().abs(p)
	if strings.HasPrefix(id, ignoredID) {
		if abs = e.ignored.Path(id, ignoredID); abs == "" {
			return
		}
	}
	ctx := context.Background()
	var err error
	if sc == gitx.Changed || sc == gitx.Uncommitted {
		err = e.openDiff(ctx, p)
	} else {
		args := registry.Args{"path": abs}
		if e.bare {
			args["place"] = "companion" // from the navigator: beside the conversation, or the plan's doc
		}
		err = e.h.Run(ctx, "editor.open", args)
	}
	if err != nil {
		e.h.Notify(core.Notice{ID: "explorer.open", Severity: core.SevWarning, AutoClear: true, Text: err.Error()})
	}
}

// items are a scope's rows: Uncommitted's in sections, Changed's flat or as a tree, All's as a tree under the
// project's root.
func (e *Explorer) items(c *ui.Ctx, st *gitx.State, sc gitx.Scope, bare bool) []widget.TreeItem {
	key := explorerRowsKey{st: st, sc: sc, th: c.Theme(), root: e.git().Root(), changedOnly: e.changedOnly, hidden: e.hidden, layout: e.layout(),
		statusCol: e.cols.status, bare: bare}
	if sc == gitx.All {
		key.ignored = e.ignored.Version()
	}
	switch sc {
	case gitx.Uncommitted:
		if f, ok := e.selectedFile(); ok && f.Area != gitx.Untracked && f.Code != 'D' {
			e.hunks.mu.Lock()
			e.hunks.show(f.Path)
			e.hunks.mu.Unlock()
		}
		if p := e.hunks.mark().path; p != "" && e.indexFor(st).uncommittedHas(p) {
			e.fileHunks(p) // read off the loop when they're due
		}
		key.hunks = e.hunks.mark()
	}
	if e.rows.key != key || e.rows.items == nil {
		e.rows.key, e.rows.items = key, e.buildItems(c.Theme(), st, sc, bare)
	}
	if it, ok := e.scratchRoot(c, sc); ok {
		return append(slices.Clip(e.rows.items), it)
	}
	return e.rows.items
}

func (e *Explorer) buildItems(th *theme.Resolved, st *gitx.State, sc gitx.Scope, bare bool) []widget.TreeItem {
	files := st.Files(sc)
	switch sc {
	case gitx.Uncommitted:
		var out []widget.TreeItem
		for _, area := range []gitx.Area{gitx.Staged, gitx.Unstaged, gitx.Untracked} {
			sec := widget.TreeItem{ID: "\x01" + area.String(), Label: area.String(), Section: true, Open: true}
			for _, f := range files {
				if f.Area == area {
					sec.Children = append(sec.Children, e.fileItem(th, f, f.Path, sc))
				}
			}
			if len(sec.Children) > 0 {
				out = append(out, sec)
			}
		}
		if p := e.hunks.mark().path; p != "" && e.indexFor(st).uncommittedHas(p) {
			if sec, ok := e.hunkSection(th, p); ok {
				out = append(out, sec)
			}
		}
		return out
	case gitx.Changed:
		if e.layout() == "flat" {
			var out []widget.TreeItem
			for _, f := range files {
				out = append(out, e.fileItem(th, f, f.Path, sc))
			}
			return out
		}
		return e.tree(th, files, sc)
	}
	if e.changedOnly || !e.hidden {
		files = slices.DeleteFunc(slices.Clone(files), func(f gitx.FileState) bool { return f.Code == 0 && (e.changedOnly || isHidden(f.Path)) })
	}
	if bare {
		return e.tree(th, files, sc)
	}
	root := filepath.Base(e.git().Root())
	note := st.Branch
	if st.Ahead > 0 {
		note += fmt.Sprintf(" · ↑%d", st.Ahead)
	}
	if st.Behind > 0 {
		note += fmt.Sprintf(" · ↓%d", st.Behind)
	}
	return []widget.TreeItem{{ID: "\x02", Label: root, Note: note, Swatch: th.C(theme.Accent), Open: true, Children: e.tree(th, files, sc),
		Help: "files/explorer"}}
}

// isHidden reports whether a repo path is a dot file or under a dot directory.
func isHidden(p string) bool {
	return strings.HasPrefix(p, ".") || strings.Contains(p, "/.")
}

// hunkSection is a file's hunks, staged ticked, each row its first line and size.
func (e *Explorer) hunkSection(th *theme.Resolved, path string) (widget.TreeItem, bool) {
	st, un, ok := e.fileHunks(path)
	if !ok || len(st)+len(un) == 0 {
		return widget.TreeItem{}, false
	}
	sec := widget.TreeItem{ID: "\x01hunks", Label: "hunks in " + filepath.Base(path), Section: true, Open: true, Help: "files/explorer#keys"}
	for _, side := range []struct {
		name string
		hs   []gitx.Hunk
	}{{"staged", st}, {"unstaged", un}} {
		for i, h := range side.hs {
			first := h.New
			if len(first) == 0 {
				first = h.Old
			}
			it := widget.TreeItem{ID: hunkRow(side.name, i), Label: fmt.Sprintf("@@ %d", h.NewStart), Glyph: "☐", GlyphTone: th.C(theme.FgFaint),
				Help: "files/explorer#keys"}
			if side.name == "staged" {
				it.Glyph, it.GlyphTone = "☑", th.C(kit.TGitAdded)
			}
			if len(first) > 0 {
				it.Note = strings.TrimSpace(first[0])
			}
			sec.Children = append(sec.Children, it)
		}
	}
	return sec, true
}

// tree nests files by directory, directories first.
func (e *Explorer) tree(th *theme.Resolved, files []gitx.FileState, sc gitx.Scope) []widget.TreeItem {
	changed := map[string]bool{}
	for _, f := range files {
		for i := range len(f.Path) {
			if f.Code != 0 && f.Path[i] == '/' {
				changed[f.Path[:i+1]] = true
			}
		}
	}
	type dir struct {
		dirs  map[string]*dir
		order []string
		files []widget.TreeItem
	}
	top := &dir{dirs: map[string]*dir{}}
	for _, f := range files {
		p := strings.TrimSuffix(f.Path, "/")
		d := top
		parts := strings.Split(p, "/")
		if f.Ignored && strings.HasSuffix(f.Path, "/") {
			parts = append(parts[:len(parts)-1], parts[len(parts)-1]+"/")
		}
		for _, part := range parts[:len(parts)-1] {
			sub, ok := d.dirs[part]
			if !ok {
				sub = &dir{dirs: map[string]*dir{}}
				d.dirs[part] = sub
				d.order = append(d.order, part)
			}
			d = sub
		}
		d.files = append(d.files, e.fileItem(th, f, strings.TrimSuffix(parts[len(parts)-1], "/"), sc))
	}
	var build func(d *dir, prefix string) []widget.TreeItem
	build = func(d *dir, prefix string) []widget.TreeItem {
		slices.Sort(d.order)
		var out []widget.TreeItem
		for _, name := range d.order {
			sub := d.dirs[name]
			// a chain of directories with one directory each shows as one row: internal/pricing
			label, p := name, prefix+name+"/"
			for len(sub.order) == 1 && len(sub.files) == 0 && sc == gitx.Changed {
				label += "/" + sub.order[0]
				p += sub.order[0] + "/"
				sub = sub.dirs[sub.order[0]]
			}
			out = append(out, widget.TreeItem{ID: "\x00" + p, Label: label, Children: build(sub, p), Open: sc == gitx.Changed || changed[p],
				Help: "files/explorer", Subject: e.subject(p)})
		}
		return append(out, d.files...)
	}
	return build(top, "")
}

// fileItem is a file's row: its name tinted by its status, a renamed file's old name after it, a deleted one struck
// through, and in Changed a dot for whether it's committed.
func (e *Explorer) fileItem(th *theme.Resolved, f gitx.FileState, label string, sc gitx.Scope) widget.TreeItem {
	id := "\x00" + f.Path
	if sc == gitx.Uncommitted {
		id = f.Area.String() + id
	}
	it := widget.TreeItem{ID: id, Label: label, Strike: f.Code == 'D', Help: "files/explorer", Subject: e.subject(f.Path)}
	if _, name := kit.GitCodeTokens(f.Code); name != 0 && (sc != gitx.All || e.cols.status) {
		it.Tone = th.C(name)
	}
	if f.Ignored {
		it.Tone, it.Note = th.C(kit.TGitIgnored), "ignored"
		if dir, ok := strings.CutSuffix(f.Path, "/"); ok {
			it.Children = e.ignoredKids(th, e.git().abs(dir))
		}
	}
	if f.Old != "" {
		it.Note = "← " + path.Base(f.Old)
	}
	if sc == gitx.Changed {
		switch f.Area {
		case gitx.Working, gitx.Untracked:
			it.Glyph, it.GlyphTone = "●", th.C(kit.TGitDot)
		case gitx.Both:
			it.Glyph, it.GlyphTone = "◉", th.C(kit.TGitDotBoth)
		default:
			it.Glyph, it.GlyphTone = "○", th.C(kit.TGitDotDone)
		}
	}
	return it
}

// trailing is a row's markers at the right: a directory's changed-file count, a file's diagnostics, ± lines and
// status letter, as the columns say.
func (e *Explorer) trailing(c *ui.Ctx, x *scopeIndex, sc gitx.Scope, it widget.TreeItem) {
	th := c.Theme()
	if it.Section {
		c.Text("n", fmt.Sprint(x.areas[it.ID]), widget.MonoTok(c, 10, theme.FgFaint))
		return
	}
	if strings.HasPrefix(it.ID, "hunk\x00") {
		parts := strings.Split(it.ID, "\x00")
		i, _ := strconv.Atoi(parts[2])
		st, un, _ := e.fileHunks(e.hunks.path)
		hs := un
		if parts[1] == "staged" {
			hs = st
		}
		if i < len(hs) {
			widget.DiffStat(c, "stat", hs[i].NewLines, hs[i].OldLines, widget.DiffStatOpts{})
		}
		return
	}
	_, p, isFile := strings.Cut(it.ID, "\x00")
	if !isFile || p == "" {
		return
	}
	e.badgeMarks(c, e.git().abs(p), len(it.Children) > 0)
	if len(it.Children) > 0 {
		if n := x.changed[p]; n > 0 {
			c.Text("dot", "●", ui.TextStyle{Font: typeset.FontSpec{Family: typeset.Mono, Size: 8}, Color: th.C(kit.TGitDot)})
			c.Text("n", fmt.Sprint(n), widget.MonoTok(c, 10, theme.FgFaint))
		}
		return
	}
	f, found := x.byID[it.ID]
	if !found {
		return
	}
	if e.cols.diag || sc != gitx.All {
		e.diagCounts(c, e.git().abs(p))
	}
	if (e.cols.lines || sc != gitx.All) && (f.Add > 0 || f.Del > 0 || f.Binary && f.Code != 0) {
		widget.DiffStat(c, "stat", f.Add, f.Del, widget.DiffStatOpts{Bar: sc != gitx.Uncommitted, Scale: 80, Binary: f.Binary})
	}
	if letter, _ := kit.GitCodeTokens(f.Code); letter != 0 && (e.cols.status || sc != gitx.All) {
		c.Text("code", string(f.Code), ui.TextStyle{Font: typeset.FontSpec{Family: typeset.Mono, Size: 10, Weight: typeset.SemiBold}, Color: th.C(letter)})
	}
}

// diagCounts are a file's error and warning counts: ✕2 ⚠1.
func (e *Explorer) diagCounts(c *ui.Ctx, file string) {
	errs, warns := 0, 0
	for _, d := range e.h.DiagnosticsFor(file) {
		switch d.Severity {
		case registry.SevError:
			errs++
		case registry.SevWarning:
			warns++
		}
	}
	for _, x := range []struct {
		n     int
		glyph string
		tok   theme.TokenID
	}{{errs, "✕", kit.TDiagError}, {warns, "⚠", kit.TDiagWarning}} {
		if x.n > 0 {
			c.Text(x.glyph, fmt.Sprintf("%s%d", x.glyph, x.n), widget.MonoTok(c, 10.5, x.tok))
		}
	}
}
