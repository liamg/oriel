package gitui

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/liamg/oriel/app/kit/edits"
	"github.com/liamg/oriel/app/kit/work"
	"github.com/liamg/oriel/internal/clock"

	"github.com/liamg/oriel/registry/services"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/sessionkit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/gitx"
	"github.com/liamg/oriel/host/hostapi"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/text"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// DiffView is the review diff: a repo's branch against its base, every changed file, hunk by hunk.
const DiffView = kit.DiffView

// DiffKeyMode is the focused diff's keys: ]h [h between hunks, r marks one reviewed, gc comments, ? explains.
const DiffKeyMode = kit.DiffKeyMode

// diffPresenter is DecorationCtx.Presenter while the diff asks for a file's decorations: their Blocks go between
// its lines.
const diffPresenter = "diff"

// ExplainUnit is the command the diff's ? runs, {file, line}: explain the code unit there.
const ExplainUnit = "explain.unit.ask"

// Diff is the diff view, its commands and keys, and the review marks it keeps.
type Diff struct {
	kit.Disposer
	h     plugin.Host
	clock clock.Clock // what its remakes are paced by; the system's if nil

	by    map[string]*diffState // by instance: the repo's root
	texts kit.FileTexts         // files with threads the diff doesn't list, read to see if their code is still there
	focus *diffState            // the diff with focus, or the last to have it
	wrap  bool                  // long lines wrap ('wrap'), as of this frame

	mu         sync.Mutex
	files      map[diffKey]*diffFile
	loading    map[diffKey]bool
	started    map[diffKey]time.Time    // when each file's last diff was started, so one changing fast isn't remade each time
	waking     map[diffKey]bool         // a redraw is set for when a file's diff can be made again
	gen        uint64                   // bumped when a diff lands or a local review changes
	reviews    uint64                   // bumped when a local review changes
	styled     map[diffKey]bool         // files the view has shown, whose diffs are made styled from then on
	local      core.State               // reviews made outside a session, as session "local" with each repo's root its project; they last as long as the window
	stats      map[diffKey]kit.FileStat // each changed file's size and time on disk, read off the loop
	statting   bool
	rechecking bool // a frame is set for when the stats read last go stale
	busy       work.Busy
	limit      chan struct{} // diffs made at once
}

type diffKey struct {
	repo, path string
	head       bool // against HEAD: what isn't committed, not the branch's whole change
}

// uncommittedSuffix marks a diff view's instance as the repo's uncommitted change, against HEAD; without it, an
// instance is the repo's root and the diff is the branch's against its base.
const uncommittedSuffix = "#uncommitted"

// diffInstance is the view instance of root's diff, against HEAD or its base.
func diffInstance(root string, head bool) string {
	if head {
		return root + uncommittedSuffix
	}
	return root
}

// instanceRoot is the repo a diff view's instance is of, and whether it's against HEAD.
func instanceRoot(instance string) (root string, head bool) {
	if r, ok := strings.CutSuffix(instance, uncommittedSuffix); ok {
		return r, true
	}
	return instance, false
}

// diffState is one diff view's place: the files open, the selection, and what to do next frame.
type diffState struct {
	root        string
	head        bool              // against HEAD (Uncommitted's), not the base (Changed's)
	width       float32           // the diff's, last frame
	rightShrunk *bool             // its side column shrunk to a strip, or opened, by hand; nil leaves it to the diff's width
	right       widget.SplitState // its side column's width, as dragged
	sides       widget.ShareState // side by side, the old side's share of a line, as dragged
	rowW        float32           // side by side, a line's width last frame
	open        map[string]bool
	expand      bool // diff.expanded: a file not yet shown or folded shows
	sel         diffSel
	span        diffSpan
	reveal      bool
	tries       int  // frames reveal has waited for its target to be built and laid out
	making      bool // reveal's file was waiting for its diff last frame
	centre      bool // reveal puts its target in the middle of the view: a jump, not a step
	focus       bool
	focused     bool                       // it had keyboard focus when last drawn
	goLine      int                        // a line of the selected file to select once it's drawn
	goOld       bool                       // goLine is the old side's
	order       []diffSel                  // every hunk drawn, in order
	lines       map[diffSel]int            // lines each hunk has, as drawn
	bufs        map[string]diffBuf         // the new side of files not open in the editor
	ids         map[diffSel]ui.ID          // hunks and lines as last drawn
	hunks       map[string][]diffHunk      // each file's hunks as last drawn
	before      map[string][]diffHunk      // each file's hunks as last drawn, across frames that draw none: what sel is in
	drawn       map[string]*diffFile       // each file's diff as last drawn
	files       []gitx.FileState           // the files listed, as last drawn
	marks       map[string]map[string]bool // files' marks, read this frame (marksOf)
	reviews     func(file string) core.Review
	toRead      map[string]bool         // files marked read (or not) before their diff landed: marked once it does
	slider      map[string]bool         // image files shown as a slider, not side by side
	waiting     map[string]time.Time    // files whose diff is being made, since when
	pan         []diffPan               // sideways scrolls asked for, for the next frame
	ctx         map[string]*fileContext // each file's hidden lines shown
	rows        map[string]*fileRows    // each file's rows, as last made
	last        *diffList               // the files' rows as one list, as last made
	codeW       float32                 // the width a line's code had last frame
}

// diffSel is a place in the diff: a file, a hunk of it, a line of the hunk (-1 for the hunk as a whole).
type diffSel struct {
	file       string
	hunk, line int
}

func (x *Diff) Manifest() plugin.Manifest { return plugin.Manifest{ID: "diff"} }

func (x *Diff) Activate(_ context.Context, h plugin.Host) error {
	// A diff waiting out diffRemakeGap is work that ends too: its remaking starts at the frame after.
	x.Add(h.Contribute(registry.Busy{Name: "diff", Busy: func() bool { return x.busy.Busy() || x.remaking() }}))
	x.h = h
	x.by, x.files, x.loading = map[string]*diffState{}, map[diffKey]*diffFile{}, map[diffKey]bool{}
	x.started, x.waking, x.styled = map[diffKey]time.Time{}, map[diffKey]bool{}, map[diffKey]bool{}
	x.local = core.State{Sessions: []core.SessionState{{ID: localReviews}}}
	x.limit = make(chan struct{}, 4)
	x.Add(h.Option(registry.OptionSpec{Name: "diff.layout", Section: "git", Type: registry.Enum, Values: []string{"auto", "split", "unified"}, Default: "auto",
		Scopes: registry.ScopeUser, Help: "How the diff shows a change: old and new side by side, one above the other, or auto, side by side in a diff " + fmt.Sprint(diffSplitMin) + "px wide or more."}))
	x.Add(h.Option(registry.OptionSpec{Name: "diff.expanded", Section: "git", Type: registry.Bool, Default: false,
		Scopes: registry.ScopeUser, Help: "Open every file of the diff expanded, not only the first."}))
	for _, c := range x.commands() {
		x.Add(h.Command(c))
	}
	for _, k := range []registry.Keymap{
		{Keys: "]h", Command: "diff.hunk.next", Desc: "Next hunk"},
		{Keys: "[h", Command: "diff.hunk.prev", Desc: "Hunk before"},
		{Keys: "]f", Command: "diff.file.next", Desc: "Next file"},
		{Keys: "[f", Command: "diff.file.prev", Desc: "File before"},
		{Keys: "]t", Command: "diff.thread.next", Desc: "Next thread"},
		{Keys: "[t", Command: "diff.thread.prev", Desc: "Thread before"},
		{Keys: "R", Command: "diff.file.review", Args: registry.Args{"reviewed": true, "next": true}, Desc: "Mark the file read and move on"},
		{Keys: "j", Command: "diff.line.next", Desc: "Next line"},
		{Keys: "<Down>", Command: "diff.line.next", Desc: "Next line"},
		{Keys: "k", Command: "diff.line.prev", Desc: "Line before"},
		{Keys: "<Up>", Command: "diff.line.prev", Desc: "Line before"},
		{Keys: "r", Command: "diff.review", Desc: "Mark reviewed"},
		{Keys: "gc", Command: "diff.comment", Desc: "Comment"},
		{Keys: "ga", Command: "diff.comment", Args: registry.Args{"to": "agent"}, Desc: "Ask the agent"},
		{Keys: "?", Command: "diff.explain", Desc: "Explain"},
		{Keys: "o", Command: "diff.source.open", Desc: "Open in the editor"},
		{Keys: "<CR>", Command: "diff.expand", Desc: "Show or fold the file"},
		{Keys: "zA", Command: "diff.expand", Args: registry.Args{"all": true}, Desc: "Show every file, or fold them all"},
		{Keys: "zo", Command: "diff.context.expand", Desc: "Show hidden lines around the hunk"},
		{Keys: "zR", Command: "diff.context.expand", Args: registry.Args{"all": true}, Desc: "Show every hidden line of the file"},
		{Keys: "zl", Command: "diff.lines.scroll", Args: registry.Args{"columns": 1}, Desc: "Scroll right"},
		{Keys: "zh", Command: "diff.lines.scroll", Args: registry.Args{"columns": -1}, Desc: "Scroll left"},
		{Keys: "zL", Command: "diff.lines.scroll", Args: registry.Args{"halves": 1}, Desc: "Scroll right half a screen"},
		{Keys: "zH", Command: "diff.lines.scroll", Args: registry.Args{"halves": -1}, Desc: "Scroll left half a screen"},
		{Keys: "q", Command: "view.close", Desc: "Close"},
		{Keys: "<Leader>hd", Command: "diff.file.toggle", Desc: "Back to the file in the editor"},
	} {
		k.Mode = DiffKeyMode
		x.Add(h.Keymap(k))
	}
	x.Add(h.Keymap(registry.Keymap{Mode: "n", Keys: "<Leader>hd", Command: "diff.file.toggle", Desc: "The file's diff"}))
	x.Add(h.View(DiffView, diffView{x}))
	for _, it := range x.lineMenu() {
		it.When, it.Source = registry.MenuWhen{View: DiffView, Subject: diffLineSubject}, "builtin:diff"
		x.Add(h.Contribute(it))
	}
	return nil
}

func (x *Diff) commands() []registry.Command {
	h := x.h
	has := func(registry.Args) bool { return x.focus != nil }
	on := func(fn func(st *diffState, a registry.Args) error) func(registry.Ctx, registry.Args) error {
		return func(_ registry.Ctx, a registry.Args) error {
			if x.focus == nil {
				return errors.New("no diff is open")
			}
			return fn(x.focus, a)
		}
	}
	move := func(fn func(*diffState, int), d int) func(registry.Ctx, registry.Args) error {
		return on(func(st *diffState, _ registry.Args) error { fn(st, d); return nil })
	}
	return []registry.Command{
		{ID: "diff.open", Grant: registry.Open, Title: "Open the diff of the work tree at {root} (the project in front's if none), at its {file} (a path in the repo) if given, against the merge-base with its base branch, or {against} \"head\" for what isn't committed; at the file's {line}, of its {side} old or new (the default)",
			Args: []registry.Arg{registry.StringArg("against"), registry.StringArg("file"), registry.IntArg("line"), registry.StringArg("root"), registry.StringArg("side")}, Run: func(ctx registry.Ctx, a registry.Args) error {
				return x.open(ctx, a.String("root"), a.String("file"), a.Int("line"), a.String("side") == "old", a.String("against") == "head")
			}},
		{ID: "diff.changes.open", Grant: registry.Open, Title: "Open the session's Changes beside what's in front: the diff of the work tree at {root} (its primary project's if none)",
			Args: []registry.Arg{registry.StringArg("root")}, Run: func(ctx registry.Ctx, a registry.Args) error {
				root, err := workRoot(x.h, a.String("root"))
				if err != nil {
					return err
				}
				kit.Git(x.h).Tree(root)
				return x.h.Run(ctx, "view.open", registry.Args{"id": DiffView, "instance": diffInstance(root, false), "place": "companion"})
			}},
		{ID: "diff.file.toggle", Grant: registry.Open, Title: "Switch between the file you're editing and its diff: from the editor, the diff at the cursor's line; from the diff, the editor at its selected line",
			Args: registry.NoArgs, Run: func(ctx registry.Ctx, _ registry.Args) error { return x.toggleFile(ctx) }},
		{ID: "diff.layout.toggle", Grant: registry.Open, Title: "Show the diff split or unified: {layout}, or the other one", Args: []registry.Arg{registry.StringArg("layout")}, Run: func(ctx registry.Ctx, a registry.Args) error {
			l := a.String("layout")
			if l == "" {
				l = map[string]string{"split": "unified", "unified": "split"}[x.layoutOf(x.focus)]
			}
			// Kept in the user's settings.toml, as the settings page keeps it, so it's still the choice after a restart.
			if h.Available("settings.set", nil) {
				return h.Run(ctx, "settings.set", registry.Args{"name": "diff.layout", "value": l, "scope": "user"})
			}
			return h.Options().Set("diff.layout", registry.LayerUser, registry.At{}, l)
		}},
		{ID: "diff.hunk.next", Grant: registry.Open, Title: "Diff: the next hunk", Available: has, Args: registry.NoArgs, Run: move(x.moveHunk, 1)},
		{ID: "diff.hunk.prev", Grant: registry.Open, Title: "Diff: the hunk before", Available: has, Args: registry.NoArgs, Run: move(x.moveHunk, -1)},
		{ID: "diff.line.next", Grant: registry.Open, Title: "Diff: the next line", Available: has, Args: registry.NoArgs, Run: move(x.moveLine, 1)},
		{ID: "diff.line.prev", Grant: registry.Open, Title: "Diff: the line before", Available: has, Args: registry.NoArgs, Run: move(x.moveLine, -1)},
		{ID: "diff.review", Grant: registry.Open, Title: "Mark the selected hunk reviewed, or not again; or {path}'s hunk {hunk} (0-based)", Available: has,
			Args: []registry.Arg{registry.IntArg("hunk"), registry.StringArg("path")}, Run: on(func(st *diffState, a registry.Args) error { return x.reviewHunk(st, hunkArg(st, a)) })},
		{ID: "diff.file.review", Grant: registry.Open, Title: "Mark every hunk of {path} (the selected file if none) reviewed, or {reviewed}; with {next}, then move to the next file", Available: has,
			Args: []registry.Arg{registry.BoolArg("next"), registry.StringArg("path"), registry.AnyArg("reviewed")}, Run: on(func(st *diffState, a registry.Args) error {
				var want *bool
				if v, ok := a["reviewed"].(bool); ok {
					want = &v
				}
				if err := x.reviewFile(st, cmp.Or(a.String("path"), st.sel.file), want); err != nil {
					return err
				}
				if a.Bool("next") {
					x.moveFile(st, 1)
				}
				return nil
			})},
		{ID: "diff.file.next", Grant: registry.Open, Title: "Diff: the next file", Available: has, Args: registry.NoArgs, Run: move(x.moveFile, 1)},
		{ID: "diff.file.prev", Grant: registry.Open, Title: "Diff: the file before", Available: has, Args: registry.NoArgs, Run: move(x.moveFile, -1)},
		{ID: "diff.thread.next", Grant: registry.Open, Title: "Diff: the next thread on its lines, a review's findings among them", Available: has, Args: registry.NoArgs,
			Run: move(x.moveThread, 1)},
		{ID: "diff.thread.prev", Grant: registry.Open, Title: "Diff: the thread before on its lines", Available: has, Args: registry.NoArgs, Run: move(x.moveThread, -1)},
		{ID: "diff.comment", Grant: string(plugin.CapAgentPrompt), Title: "Open a thread on the selected line of the diff, or its hunk's lines: {to} the agent or the author, as thread.new", Available: has, Args: []registry.Arg{registry.StringArg("to")}, Run: on(x.comment)},
		{ID: "diff.explain", Grant: string(plugin.CapAgentPrompt), Title: "Explain the code unit of the selected line (" + ExplainUnit + ")", Available: has, Args: registry.NoArgs, Run: on(x.explain)},
		{ID: "diff.source.open", Grant: registry.Open, Title: "Open the selected line in the editor", Available: has, Args: registry.NoArgs, Run: on(x.source)},
		{ID: "diff.wrap.toggle", Grant: registry.Open, Title: "Wrap the diff's long lines, or stop wrapping them: {wrap}, or the other way (the editor's 'wrap')", Args: []registry.Arg{registry.AnyArg("wrap")}, Run: func(_ registry.Ctx, a registry.Args) error {
			on, ok := a["wrap"].(bool)
			if !ok {
				on = !x.wraps()
			}
			return x.setWrap(on)
		}},
		{ID: "diff.context.expand", Grant: registry.Open, Title: "Show unchanged lines the diff hides: {path}'s (the selected file's) gap {gap} (0 above the first hunk) {dir} up, down or all, by {lines} (20); without a gap, both ways around the selected hunk, or with {all} every one",
			Available: has, Args: []registry.Arg{registry.BoolArg("all"), registry.StringArg("dir"), registry.AnyArg("gap"), registry.IntArg("lines"), registry.StringArg("path")}, Run: on(x.moreContext)},
		{ID: "diff.lines.scroll", Grant: registry.Open, Title: "Scroll the selected file's lines across, with 'wrap' off: by {columns}, or {halves} of the view; less than 0 goes left", Available: has,
			Args: []registry.Arg{registry.IntArg("columns"), registry.IntArg("halves")}, Run: on(func(st *diffState, a registry.Args) error {
				st.pan = append(st.pan, diffPan{file: st.sel.file, columns: a.Int("columns"), halves: a.Int("halves")})
				return nil
			})},
		{ID: "diff.expand", Grant: registry.Open, Title: "Show or fold a file of the diff: {path}, the selected one if none; with {all}, show every file, or fold them all when every one shows", Available: has,
			Args: []registry.Arg{registry.BoolArg("all"), registry.StringArg("path")}, Run: on(func(st *diffState, a registry.Args) error {
				if a.Bool("all") {
					expandAll(st)
					return nil
				}
				p := cmp.Or(a.String("path"), st.sel.file)
				st.open[p] = !st.isOpen(p)
				return nil
			})},
	}
}

func (x *Diff) Deactivate(ctx context.Context) error {
	x.busy.Wait()
	return x.Disposer.Deactivate(ctx)
}

// hunkArg is the hunk {path} {hunk} names, or the selected one.
func hunkArg(st *diffState, a registry.Args) diffSel {
	if a.String("path") == "" {
		return diffSel{file: st.sel.file, hunk: st.sel.hunk, line: -1}
	}
	return diffSel{file: a.String("path"), hunk: a.Int("hunk"), line: -1}
}

// diffSplitMin is how wide a diff is that auto shows side by side; diffRightMin, one that has room for the columns
// plugins put at its right (a second opinion).
const (
	diffSplitMin = 900
	diffRightMin = 1000
	diffRightW   = 360 // the side column's width until it's dragged
	diffRightLo  = 240 // the narrowest it's dragged to
)

// sidesOpts are the limits of the old and new sides' shares of a line, side by side: each keeps a fifth of it.
func (st *diffState) sidesOpts() widget.ShareGrabOpts {
	return widget.ShareGrabOpts{Min: .2, Max: .8, Width: cmp.Or(st.rowW, st.width), Label: "Resize the old and new sides", Help: "files/diff#layout"}
}

// layoutOf is how st's diff shows a change: as diff.layout says, auto being side by side in a diff diffSplitMin px wide
// or more.
func (x *Diff) layoutOf(st *diffState) string {
	switch v, _ := registry.Option[string](x.h.Options(), "diff.layout", registry.At{}); v {
	case "split", "unified":
		return v
	}
	if st != nil && st.width > 0 && st.width < diffSplitMin {
		return "unified"
	}
	return "split"
}

// isOpen says whether path's file shows its hunks: as it was last shown or folded, else as diff.expanded says.
func (st *diffState) isOpen(path string) bool {
	if open, ok := st.open[path]; ok {
		return open
	}
	return st.expand
}

// anyFolded says whether a file of the diff is folded.
func (st *diffState) anyFolded() bool {
	return slices.ContainsFunc(st.files, func(f gitx.FileState) bool { return !st.isOpen(f.Path) })
}

// expandAll shows every file of the diff, or folds them all when every one already shows.
func expandAll(st *diffState) {
	open := st.anyFolded()
	for _, f := range st.files {
		st.open[f.Path] = open
	}
}

func (x *Diff) state(instance string) *diffState {
	st := x.by[instance]
	if st == nil {
		root, head := instanceRoot(instance)
		st = &diffState{root: root, head: head, open: map[string]bool{}, sel: diffSel{hunk: -1, line: -1}, bufs: map[string]diffBuf{}}
		x.by[instance] = st
	}
	return st
}

// workRoot is the work tree a command acts on: root as given, else the project in front, which for a session whose
// workspace is in front is its primary project.
func workRoot(h plugin.Host, root string) (string, error) {
	if root != "" {
		return filepath.Clean(root), nil
	}
	here := h.Here()
	root = here.Project
	for _, s := range h.State().Sessions {
		if string(s.ID) == here.Session && root != "" && filepath.Clean(s.Dir) == filepath.Clean(root) {
			if p, ok := s.Primary(); ok {
				root = p.Dir
			}
		}
	}
	if root == "" {
		return "", errors.New("no project is open")
	}
	return filepath.Clean(root), nil
}

// repoFile is file as a path in its repo, with forward slashes; "" for the whole repo.
func repoFile(file string) (string, error) {
	if file == "" {
		return "", nil
	}
	if !filepath.IsLocal(filepath.FromSlash(file)) {
		return "", fmt.Errorf("file %s isn't a path in the repo", file)
	}
	return filepath.ToSlash(filepath.Clean(file)), nil
}

// open shows the diff of the work tree at root (the project in front's when ""), with its file open and selected, at
// its line when line isn't 0: the old side's when old.
func (x *Diff) open(ctx registry.Ctx, root, file string, line int, old, head bool) error {
	root, err := workRoot(x.h, root)
	if err != nil {
		return err
	}
	if file, err = repoFile(file); err != nil {
		return err
	}
	st := x.state(diffInstance(root, head))
	if file != "" {
		st.open[file] = true
		st.sel = diffSel{file: file, hunk: -1, line: -1}
		st.reveal, st.goLine, st.goOld = true, line, old
	}
	st.focus = true
	kit.Git(x.h).Tree(root)
	return x.h.Run(ctx, "view.open", registry.Args{"id": DiffView, "instance": diffInstance(root, head), "place": "tab"})
}

// localReviews is the session x.local keeps reviews made outside one in.
const localReviews = "local"

// session is the session and project whose work tree root is, for marks that last; ok is false outside one.
func (x *Diff) session(root string) (core.SessionState, string, bool) {
	return projectSession(x.h, root)
}

// projectSession is the session and project whose work tree is root, the session in front first; ok is false
// outside one.
func projectSession(h plugin.Host, root string) (core.SessionState, string, bool) {
	return kit.SessionAt(h.State(), root)
}

// review is what of a file's change has been reviewed: in its session, or for the window outside one.
func (x *Diff) review(root, file string) core.Review {
	if se, project, ok := x.session(root); ok {
		return se.ReviewOf(project, file)
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.local.Sessions[0].ReviewOf(root, file)
}

// marks are the changes of a file marked reviewed.
func (x *Diff) marks(root, file string) map[string]bool {
	return hunkSet(x.review(root, file))
}

// record applies a review event: through the session host, so it lasts, or for as long as the window outside a
// session. ev's session, and its project outside one, are filled in.
func (x *Diff) record(root string, ev core.Event, send func(c hostapi.ShipCalls, sid core.SessionID, project string) error) error {
	se, project, ok := x.session(root)
	if !ok {
		x.mu.Lock()
		err := ev.Apply(&x.local)
		x.gen++
		x.reviews++
		x.mu.Unlock()
		x.h.Redraw()
		return err
	}
	c, err := sessionkit.ShipCalls(x.h)
	if err != nil {
		return err
	}
	x.busy.Go(func() {
		if err := send(c, se.ID, project); err != nil {
			kit.NotifyError(x.h, "diff.review", err, false)
		}
	})
	return nil
}

// setMarks marks changes of a file reviewed or not, with how many changes the file has (of), for whether it's read.
func (x *Diff) setMarks(root, file string, ids []string, on bool, of int) error {
	if len(ids) == 0 {
		return nil
	}
	local := core.HunksReviewed{Session: localReviews, Project: root, File: file, Hunks: slices.Clone(ids), Reviewed: on, Of: of}
	return x.record(root, local, func(c hostapi.ShipCalls, sid core.SessionID, project string) error {
		ev := local
		ev.Session, ev.Project = sid, project
		return c.SetReviewed(ev)
	})
}

// hunkAt is the hunk a place names, as last drawn.
func (st *diffState) hunkAt(s diffSel) (diffHunk, bool) {
	hs := st.hunks[s.file]
	if s.hunk < 0 || s.hunk >= len(hs) {
		return diffHunk{}, false
	}
	return hs[s.hunk], true
}

// reviewed says whether every change of a hunk is marked.
func reviewed(h diffHunk, marks map[string]bool) bool {
	for _, id := range h.ids {
		if !marks[id] {
			return false
		}
	}
	return len(h.ids) > 0
}

func (x *Diff) reviewHunk(st *diffState, s diffSel) error {
	h, ok := st.hunkAt(s)
	if !ok {
		return errors.New("no hunk is selected")
	}
	return x.setMarks(st.root, s.file, h.ids, !reviewed(h, x.marks(st.root, s.file)), changesIn(st, s.file))
}

// fileMark is the one mark of a file with no hunks to mark (a rename, a binary, an empty file): read whole.
const fileMark = "file"

// reviewFile marks every hunk of a file, reviewed unless want says otherwise, or every one already is; a file with no
// hunks takes fileMark. One whose diff hasn't landed yet is marked once it does.
func (x *Diff) reviewFile(st *diffState, file string, want *bool) error {
	d := st.drawn[file]
	hs := st.hunks[file]
	if d != nil {
		hs = d.hunks
	}
	if d == nil && len(hs) == 0 {
		if st.toRead == nil {
			st.toRead = map[string]bool{}
		}
		st.toRead[file] = want == nil || *want
		return nil
	}
	marks := x.marks(st.root, file)
	ids, all := []string{fileMark}, marks[fileMark]
	if len(hs) > 0 {
		ids, all = nil, true
		for _, h := range hs {
			ids = append(ids, h.ids...)
			all = all && reviewed(h, marks)
		}
	}
	on := !all
	if want != nil {
		on = *want
	}
	return x.setMarks(st.root, file, ids, on, len(ids))
}

// changesIn is how many changes file's diff has, as last drawn.
func changesIn(st *diffState, file string) int {
	hs := st.hunks[file]
	if d := st.drawn[file]; d != nil {
		hs = d.hunks
	}
	n := 0
	for _, h := range hs {
		n += len(h.ids)
	}
	return n
}

// comment opens a thread on the selection's lines, between them in the diff.
func (x *Diff) comment(st *diffState, args registry.Args) error {
	path, line, end, old := st.selRemoved()
	ok := old
	if !old {
		path, line, end, ok = st.selLine()
	}
	if !ok {
		return errors.New("no hunk is selected")
	}
	a := registry.Args{"file": path, "line": line, "to": args.String("to")}
	if old {
		a["side"] = "old"
	}
	if end > line {
		a["end_line"] = end
	}
	return x.h.Run(context.Background(), "thread.new", a)
}

// explain opens the selected line in the editor and asks for its code unit to be explained there.
func (x *Diff) explain(st *diffState, _ registry.Args) error {
	path, line, _, ok := st.selLine()
	if !ok {
		return errors.New("no hunk is selected")
	}
	if err := x.h.Run(context.Background(), "editor.open", registry.Args{"path": path, "line": line}); err != nil {
		return err
	}
	return x.h.Run(context.Background(), ExplainUnit, registry.Args{"file": path, "line": line})
}

func (x *Diff) source(st *diffState, _ registry.Args) error {
	path, line, _, ok := st.selLine()
	if !ok {
		return errors.New("no hunk is selected")
	}
	return x.h.Run(context.Background(), "editor.open", registry.Args{"path": path, "line": line})
}

// diffFor is a file's diff as last made, and makes it again (off the loop) when what it's made from has changed, or
// styled when the view asks for one (styled) and it's plain. current is false while the diff is older than the file.
func (x *Diff) diffFor(tree services.GitTree, st *gitx.State, f gitx.FileState, styled, head bool) (d *diffFile, current bool) {
	root := tree.Root()
	work := filepath.Join(root, filepath.FromSlash(f.Path))
	rev := st.BaseHash
	if head {
		rev = st.Head // the commit's hash, so a commit makes the diff again
	}
	in := diffInput{rev: rev, path: f.Path, old: f.Old, code: f.Code, add: f.Add, del: f.Del, repo: root, work: work}
	if f.Code == 'A' || f.Code == '?' {
		in.rev = ""
	}
	var buf services.EditorBuffer
	open := false
	if ed, ok := services.EditorsOf(x.h); ok {
		buf, open = ed.Buffer(work)
	}
	if open {
		in.buf, in.version = buf.Text, buf.Text.Snapshot().Version()
	}
	k := diffKey{root, f.Path, head}
	if !open {
		var read bool
		if in.size, in.mtime, read = x.stat(k); !read {
			x.mu.Lock()
			d = x.files[k]
			x.mu.Unlock()
			return d, false // made once the file's stat is in
		}
	}
	x.mu.Lock()
	if styled {
		x.styled[k] = true
	}
	styled = x.styled[k]
	d, busy := x.files[k], x.loading[k]
	x.mu.Unlock()
	current = d != nil && d.in == in
	if (d == nil || d.in != in || styled && !d.styled) && !busy {
		if d != nil && d.in != in && !x.mayRemake(k) {
			return d, false
		}
		// A diff is made in stages, each shown as it lands: plain, then styled.
		var styling bool
		switch {
		case d == nil:
			x.h.Log().Debug("making a diff", "path", f.Path)
		case d.in != in:
			styling = d.styled
			x.h.Log().Debug("remaking a diff", "path", f.Path, "changed", changedInputs(d.in, in))
		default:
			styling = true
			x.h.Log().Debug("styling a diff", "path", f.Path)
		}
		var newText []byte
		if open {
			newText = buf.Bytes()
		}
		x.mu.Lock()
		x.loading[k] = true
		if d == nil || d.in != in {
			x.started[k] = clock.Or(x.clock).Now() // a stage on the same text doesn't hold back its remaking
		}
		x.mu.Unlock()
		x.busy.Go(func() {
			x.limit <- struct{}{}
			nd := loadDiff(x.h, in, newText, styling)
			<-x.limit
			x.mu.Lock()
			x.files[k], x.loading[k] = nd, false
			x.gen++
			x.mu.Unlock()
			x.h.Redraw()
		})
	}
	return d, current
}

// made is the diff made last of a file, nil before one is; it starts none.
func (x *Diff) made(root, path string, head bool) *diffFile {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.files[diffKey{root, path, head}]
}

// stat is a file's size and time on disk as last read, read again off the loop when it's older than kit.StatFresh;
// read is false until it's first in. A read still fresh asks for a frame once it isn't, so a change shows.
func (x *Diff) stat(k diffKey) (size, mtime int64, read bool) {
	x.mu.Lock()
	if x.stats == nil {
		x.stats = map[diffKey]kit.FileStat{}
	}
	st, seen := x.stats[k]
	if !seen {
		x.stats[k] = kit.FileStat{}
	}
	now := x.h.Clock().Now()
	stale := !st.In || now.Sub(st.Read) > kit.StatFresh
	start := stale && !x.statting
	if start {
		x.statting = true
	}
	recheck := !stale && !x.rechecking
	if recheck {
		x.rechecking = true
	}
	x.mu.Unlock()
	if start {
		x.busy.Go(x.restat)
	}
	if recheck {
		x.h.Clock().AfterFunc(st.Read.Add(kit.StatFresh).Sub(now)+time.Millisecond, func() {
			x.mu.Lock()
			x.rechecking = false
			x.mu.Unlock()
			x.h.Redraw()
		})
	}
	return st.Size, st.MTime, st.In
}

// restat reads again every file whose read is older than kit.StatFresh.
func (x *Diff) restat() {
	x.mu.Lock()
	var due []diffKey
	now := x.h.Clock().Now()
	for k, st := range x.stats {
		if !st.In || now.Sub(st.Read) > kit.StatFresh {
			due = append(due, k)
		}
	}
	x.mu.Unlock()
	changed := false
	read := make(map[diffKey]kit.FileStat, len(due))
	for _, k := range due {
		read[k] = kit.StatNow(filepath.Join(k.repo, filepath.FromSlash(k.path)), x.h.Clock().Now())
	}
	x.mu.Lock()
	for k, st := range read {
		if old := x.stats[k]; !old.In || old.Size != st.Size || old.MTime != st.MTime {
			changed = true
		}
		x.stats[k] = st
	}
	for _, st := range x.stats {
		changed = changed || !st.In // asked for while this read ran: the next frame reads it
	}
	x.statting = false
	if changed {
		x.gen++
	}
	x.mu.Unlock()
	if changed {
		x.h.Redraw()
	}
}

// diffRemakeGap is the least time between starting a file's diffs: one written to over and over is remade at this
// pace at most, not on every write.
const diffRemakeGap = 500 * time.Millisecond

// mayRemake reports whether k's diff can be made again now, and if not, has a frame drawn when it can.
func (x *Diff) mayRemake(k diffKey) bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	c := clock.Or(x.clock)
	wait := diffRemakeGap - c.Now().Sub(x.started[k])
	if wait <= 0 {
		return true
	}
	if !x.waking[k] {
		x.waking[k] = true
		c.AfterFunc(wait, func() {
			x.mu.Lock()
			delete(x.waking, k)
			x.gen++ // what was made from the old diff asks for the new one
			x.mu.Unlock()
			x.h.Redraw()
		})
	}
	return false
}

// changedInputs names what differs between two diffs' inputs, for the log.
func changedInputs(a, b diffInput) string {
	var out []string
	for _, c := range []struct {
		name string
		same bool
	}{{"rev", a.rev == b.rev}, {"path", a.path == b.path && a.old == b.old}, {"status", a.code == b.code},
		{"counts", a.add == b.add && a.del == b.del}, {"size", a.size == b.size}, {"mtime", a.mtime == b.mtime},
		{"buffer", a.buf == b.buf && a.version == b.version}, {"repo", a.repo == b.repo && a.work == b.work}} {
		if !c.same {
			out = append(out, c.name)
		}
	}
	return strings.Join(out, " ")
}

// newBuffer is the buffer of a file's new side, for its decorations: the editor's when it's open, else one of the
// diff's own, edited to the text each new diff is made from so anchors in it follow the changes.
func (x *Diff) newBuffer(st *diffState, file string, d *diffFile) *text.Buffer {
	if d.in.buf != nil {
		return d.in.buf
	}
	b := st.bufs[file]
	switch {
	case b.buf == nil:
		b = diffBuf{from: d, buf: text.New(d.newText, text.Author{Kind: text.File})}
	case b.from != d:
		snap := b.buf.Snapshot()
		if old := snap.Bytes(); !bytes.Equal(old, d.newText) {
			_, err := b.buf.Apply(text.Edit{Ranges: edits.HunkEdits(snap, gitx.DiffLines(old, d.newText)), Author: text.Author{Kind: text.File}})
			if err != nil || !bytes.Equal(b.buf.Snapshot().Bytes(), d.newText) {
				b.buf = text.New(d.newText, text.Author{Kind: text.File})
			}
		}
		b.from = d
	}
	st.bufs[file] = b
	return b.buf
}

// diffBuf is a file's new side as a buffer, and the diff it was last brought up to.
type diffBuf struct {
	from *diffFile
	buf  *text.Buffer
}

type diffView struct{ x *Diff }

func (v diffView) Title(instance string) string {
	root, head := instanceRoot(instance)
	if head {
		return "Uncommitted · " + filepath.Base(root)
	}
	return "Changes · " + filepath.Base(root)
}
func (v diffView) EdgeToEdge() {}

// Shrunk is the diff put away beside what it's the companion of, or in its dock: shrunk, never closed from there.
func (v diffView) Shrunk(string) uireg.Shrunk { return uireg.Shrunk{Icon: "git"} }
func (v diffView) ModeLabel(string) (string, string) {
	return "REVIEW", ""
}
func (v diffView) Build(vc uireg.ViewCtx) ui.Node {
	return &ui.Func{Key: "diff", Fn: func(c *ui.Ctx) { v.x.view(c, vc) }}
}

// diffPersisted is a diff as the layout keeps it across restarts: its repo and the file selected.
type diffPersisted struct {
	Root string `json:"root"`
	File string `json:"file,omitempty"`
	Head bool   `json:"head,omitempty"` // against HEAD: the uncommitted change
}

func (v diffView) Persist(instance string) (json.RawMessage, bool) {
	root, head := instanceRoot(instance)
	p := diffPersisted{Root: root, Head: head}
	if st := v.x.by[instance]; st != nil {
		p.File = st.sel.file
	}
	b, _ := json.Marshal(p)
	return b, true
}

func (v diffView) Revive(state json.RawMessage) (string, error) {
	var p diffPersisted
	if err := json.Unmarshal(state, &p); err != nil {
		return "", err
	}
	if !gitx.IsRepo(p.Root) {
		return "", fmt.Errorf("%s isn't a git repository", p.Root)
	}
	instance := diffInstance(p.Root, p.Head)
	st := v.x.state(instance)
	if p.File != "" {
		st.open[p.File] = true
		st.sel = diffSel{file: p.File, hunk: -1, line: -1}
		st.reveal = true
	}
	return instance, nil
}

// remaking says a file's diff waits out diffRemakeGap to be made again.
func (x *Diff) remaking() bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	return len(x.waking) > 0
}
