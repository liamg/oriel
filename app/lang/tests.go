package lang

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/liamg/oriel/app/kit/draw"
	"github.com/liamg/oriel/app/kit/statefile"
	"github.com/liamg/oriel/app/kit/work"
	"github.com/liamg/oriel/internal/pathx"
	"github.com/liamg/oriel/syntax"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/testrun"
	"github.com/liamg/oriel/text"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

// TestsView is the Tests panel.
const TestsView = "tests"

var (
	tTestIdle      = theme.Declare("tests.gutter", "accent")
	tTestPassed    = theme.Declare("tests.passed", "ok")
	tTestFailed    = theme.Declare("tests.failed", "error")
	tTestFlaky     = theme.Declare("tests.flaky", "warn")
	tTestSkipped   = theme.Declare("tests.skipped", "fg.faint")
	tTestCovered   = theme.Declare("tests.coverage.covered", "alpha(ok, 70%)")
	tTestUncovered = theme.Declare("tests.coverage.uncovered", "alpha(error, 70%)")
)

// Tests runs tests: ▶ in the gutter on every test the adapters find, runs by scope, their results on
// the lines and in the Tests panel, failures inline at their assertion, watch mode and a coverage gutter.
type Tests struct {
	kit.Disposer
	StateFile func() string // where the runs are kept for the window's directory
	h         plugin.Host
	state     *statefile.StateFile // the runs of the directory the window is on

	set     *testrun.Set
	history *testrun.History

	mu       sync.Mutex
	live     *testrun.Run
	exec     *testrun.Exec
	last     *testrun.Request
	watch    bool
	showCov  bool
	found    map[*text.Buffer]*discovery
	scanned  map[string][]testrun.Item            // every test found in the workspace, by file
	kept     map[string]map[string][]testrun.Item // scanned of the directories the window has left, by directory
	watched  bool                                 // git was watching the work tree scanned: it tells of what changes
	keptGit  map[string]bool                      // which of kept git was watching
	foundNow map[string]bool                      // the files found in an open buffer since the scan began
	scanFrom time.Time                            // when the workspace scan began
	scanGen  int                                  // which scan is the window's directory's: one of a directory left is dropped
	byKey    map[string]testrun.Item              // scanned by key, made when asked for
	pkgs     map[string]bool
	work     work.Work

	panel testsPanel
}

type discovery struct {
	version uint64
	adapter testrun.Adapter
	items   []testrun.Item
}

// testFiles are where the built-in adapters find tests: opening one loads the plugin, whose ▶ then show in it.
var testFiles = []string{"*_test.go", "test_*.py", "*_test.py", "*.test.*", "*.spec.*", "*.rs"}

// Manifest loads it on the first use of one of its commands, keys or views, or a test file opening.
func (x *Tests) Manifest() plugin.Manifest {
	lz := kit.LazyOn(append(x.commands(), registry.Command{ID: "test.results.open"}), x.keymaps())
	lz.Views = []string{TestsView, TestRunView}
	for _, f := range testFiles {
		lz.Events = append(lz.Events, "BufRead "+f)
	}
	return plugin.Manifest{ID: "tests", Lazy: lz}
}

// TestsEntries are the tests' from the start: the navigator's tool, without its count until they load, and its key.
func TestsEntries() *kit.Entries {
	return &kit.Entries{ID: "tests-entries", Contribs: []registry.Contribution{testsTool(nil)},
		Keymaps: []registry.Keymap{{Mode: "global", Keys: "<D-T>", Command: "view.toggle", Args: kit.ViewArgs(TestsView, "Tests", 0), Desc: "Tests"}}}
}

// testsTool is the navigator's Tests tool, with how many failed last.
func testsTool(failed func() int) uireg.NavTool {
	t := uireg.NavTool{Name: "tests", Title: "Tests", Icon: "tests", Order: 20, View: TestsView, Can: core.OwnsChanges}
	if failed != nil {
		t.Count = func(core.SessionID) (int, string) { return failed(), "error" }
	}
	return t
}

func (x *Tests) Activate(_ context.Context, h plugin.Host) error {
	x.Add(h.Contribute(registry.Busy{Name: "tests", Busy: x.work.Busy}))
	x.h = h
	x.set = testrun.Builtin()
	x.set.Languages = func() *syntax.Set { return kit.Languages(h) }
	x.Add(registry.DisposeFunc(testrun.Contribute(x.set, h.Contributions(testrun.ContributionKind))))
	x.found = map[*text.Buffer]*discovery{}
	x.state = statefile.NewStateFile(h, statefile.StateFileOpts{Name: "test runs", Path: x.StateFile, Load: x.loadHistory})
	x.Add(registry.DisposeFunc(x.state.Close))
	// The files git sees change are read again, in whichever work tree the window is on.
	x.Add(kit.Git(h).WatchWindow(func(root string, paths []string) {
		ws := x.workspace().Root
		for _, p := range paths {
			// One told late, of the tree the window has left, isn't this directory's.
			if p := filepath.Join(root, filepath.FromSlash(p)); pathx.InsideResolved(p, ws) {
				x.rescan(p)
			}
		}
	}))
	// A directory's tests stay with it: the window back on one shows them at once, and reads only what changed.
	x.Add(kit.OnDirChanged(h, "the tests of the directory", func(ev kit.DirChanged) {
		x.mu.Lock()
		x.scanGen++
		if x.kept == nil {
			x.kept = map[string]map[string][]testrun.Item{}
		}
		if x.keptGit == nil {
			x.keptGit = map[string]bool{}
		}
		if ev.Was != "" && x.scanned != nil {
			x.kept[ev.Was], x.keptGit[ev.Was] = x.scanned, x.watched
		}
		kept, back := x.kept[ev.Dir]
		watched := back && x.keptGit[ev.Dir]
		x.scanned, x.byKey, x.pkgs, x.last, x.watched = kept, nil, nil, nil, watched
		delete(x.kept, ev.Dir)
		delete(x.keptGit, ev.Dir)
		x.mu.Unlock()
		// Back on one git watches, its tests stand: the watch hands over the files that changed while it was away.
		// Outside a repo nothing tells, so it's scanned again.
		if !watched {
			h.Do(x.scan) // off the loop: the hook only notes the move
		}
	}))
	x.Add(h.Decoration("tests", uireg.DecorationFunc(x.decorations)))
	for _, c := range x.commands() {
		x.Add(h.Command(c))
	}
	for _, k := range x.keymaps() {
		x.Add(h.Keymap(k))
	}
	x.Add(registry.On(h, registry.Hook{Label: "re-run the tests the save affects"}, func(_ registry.Ctx, w *kit.BufWritePost) (registry.Verdict, error) {
		if x.watch {
			x.watchSaved(w.File)
		}
		return registry.Verdict{}, nil
	}))
	for _, a := range x.editorActions() {
		x.Add(h.Contribute(a))
	}
	x.Add(h.View(TestsView, testsView{x}))
	x.Add(h.Contribute(testsTool(x.failed)))
	x.scan()
	for _, d := range x.evidence() {
		x.Add(d)
	}
	x.Add(h.View("status-line.left.65-tests", uireg.ViewFunc(func(uireg.ViewCtx) ui.Node { return &ui.Func{Key: "tests", Fn: x.statusSegment} })))
	return nil
}

func (x *Tests) commands() []registry.Command {
	return slices.Concat(x.runCommands(), x.controlCommands(), x.debugCommands(), x.outputCommands())
}

// runCommands run tests by scope.
func (x *Tests) runCommands() []registry.Command {
	scope := func(trigger string) func(registry.Ctx, registry.Args) error {
		return func(_ registry.Ctx, a registry.Args) error {
			return x.runScope(trigger, a.String("file"), testrun.ModeRun)
		}
	}
	return []registry.Command{
		{ID: "test.run", Grant: string(plugin.CapExec), Title: "Run a test: {key}, as the gutter's ▶ does; with coverage if {coverage}", Args: []registry.Arg{registry.BoolArg("coverage"), registry.StringArg("file"), registry.StringArg("key")}, Run: func(_ registry.Ctx, a registry.Args) error {
			mode := testrun.ModeRun
			if a.Bool("coverage") {
				mode = testrun.ModeCoverage
			}
			return x.runKeys(a.String("file"), []string{a.String("key")}, "gutter", mode)
		}},
		{ID: "test.nearest.run", Grant: string(plugin.CapExec), Title: "Run the test at the cursor", Args: []registry.Arg{registry.StringArg("file")}, Run: scope("nearest")},
		{ID: "test.file.run", Grant: string(plugin.CapExec), Title: "Run this file's tests, or {file}'s", Args: []registry.Arg{registry.StringArg("file")}, Run: scope("file")},
		{ID: "test.package.run", Grant: string(plugin.CapExec), Title: "Run this package's tests", Args: []registry.Arg{registry.StringArg("file")}, Run: scope("package")},
		{ID: "test.all.run", Grant: string(plugin.CapExec), Title: "Run every test", Args: []registry.Arg{registry.StringArg("file")}, Run: scope("all")},
		{ID: "test.failed.run", Grant: string(plugin.CapExec), Title: "Run the tests that failed last time", Args: []registry.Arg{registry.StringArg("file")}, Run: scope("failed")},
		{ID: "test.last.run", Grant: string(plugin.CapExec), Title: "Run the last run again", Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error {
			x.mu.Lock()
			last := x.last
			x.mu.Unlock()
			if last == nil {
				return fmt.Errorf("no run yet")
			}
			req := *last
			req.ID, req.Trigger, req.Change = "", "last", testrun.Fingerprint(req.Workspace.Root)
			return x.start(req)
		}},
	}
}

// controlCommands toggle coverage and watching, stop a run and step through failures.
func (x *Tests) controlCommands() []registry.Command {
	return []registry.Command{
		{ID: "test.coverage.run", Grant: string(plugin.CapExec), Title: "Run this file's tests with coverage", Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error {
			return x.runScope("file", "", testrun.ModeCoverage)
		}},
		{ID: "test.coverage.toggle", Grant: registry.Open, Title: "Show or hide the coverage gutter", Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error {
			x.showCov = !x.showCov
			x.h.RefreshDecorations("tests")
			return nil
		}},
		{ID: "test.watch", Grant: string(plugin.CapExec), Title: "Re-run the tests a save affects (toggle)", Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error {
			x.watch = !x.watch
			return nil
		}},
		{ID: "test.cancel", Grant: registry.Open, Title: "Stop the run", Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error {
			x.mu.Lock()
			defer x.mu.Unlock()
			if x.exec != nil {
				x.exec.Cancel()
			}
			return nil
		}},
		{ID: "test.failure.next", Grant: registry.Open, Title: "Go to the next failure", Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error { return x.nextFailure() }},
	}
}

// debugCommands debug and explain tests, and show the panel.
func (x *Tests) debugCommands() []registry.Command {
	return []registry.Command{
		{ID: "test.debug", Grant: string(plugin.CapExec), Title: "Debug a test: {key} as found in {file}, as ⇧ on the gutter's ▶ does; {line} sets a breakpoint to stop at",
			Available: x.debugAvailable, Args: []registry.Arg{registry.StringArg("file"), registry.StringArg("key"), registry.IntArg("line")}, Run: x.debugTest},
		{ID: "test.nearest.debug", Grant: string(plugin.CapExec), Title: "Debug the test at the cursor", Available: func(registry.Args) bool { return x.h.Available("test.debug", nil) },
			Args: registry.NoArgs, Run: func(ctx registry.Ctx, _ registry.Args) error {
				it, ok := x.nearest()
				if !ok {
					return fmt.Errorf("no test at the cursor")
				}
				return x.h.Run(ctx, "test.debug", registry.Args{"key": it.Key(), "file": it.File})
			}},
		{ID: "test.explain", Grant: string(plugin.CapAgentPrompt), Title: "Ask to explain a failure: {key}; the answer shows under it", Available: func(registry.Args) bool { return x.h.Available(registry.ExplainCommand, nil) },
			Args: []registry.Arg{registry.StringArg("key")}, Run: func(ctx registry.Ctx, a registry.Args) error {
				res, _ := x.result(a.String("key"))
				if res == nil || res.Failure == nil {
					return fmt.Errorf("no failure to explain")
				}
				return plugin.RunSlow(ctx, x.h, plugin.Slow{ID: "test.explain." + res.Key(), Doing: "Reading " + res.Test},
					func(context.Context) ([]byte, error) {
						if res.Failure.Loc == nil {
							return nil, nil
						}
						src, _ := os.ReadFile(res.Failure.Loc.File)
						return src, nil
					},
					func(ctx registry.Ctx, src []byte) error {
						args := failureTrouble(res, src).Args()
						args["key"] = failureKey(res.Key())
						return x.h.Run(ctx, registry.ExplainCommand, args)
					})
			}},
		{ID: "tests.open", Grant: registry.Open, Title: "Show the Tests panel", Args: registry.NoArgs, Run: func(ctx registry.Ctx, _ registry.Args) error {
			return x.h.Run(ctx, "view.open", testsPanelArgs())
		}},
		{ID: "tests.toggle", Grant: registry.Open, Title: "Show or hide the Tests panel", Args: registry.NoArgs, Run: func(ctx registry.Ctx, _ registry.Args) error {
			return x.h.Run(ctx, "view.toggle", testsPanelArgs())
		}},
	}
}

func testsPanelArgs() registry.Args {
	return registry.Args{"id": TestsView, "place": "dock", "edge": "bottom", "size": 300, "title": "Tests"}
}

func (x *Tests) keymaps() []registry.Keymap {
	var ks []registry.Keymap
	for _, k := range []registry.Keymap{
		{Keys: "<Leader>t", Desc: "+tests"},
		{Keys: "<Leader>tt", Command: "test.file.run", Desc: "Run file"},
		{Keys: "<Leader>tr", Command: "test.nearest.run", Desc: "Run nearest"},
		{Keys: "<Leader>td", Command: "test.nearest.debug", Desc: "Debug nearest"},
		{Keys: "<Leader>tT", Command: "test.all.run", Desc: "Run all"},
		{Keys: "<Leader>tl", Command: "test.last.run", Desc: "Run last"},
		{Keys: "<Leader>ts", Command: "tests.toggle", Desc: "Toggle summary"},
		{Keys: "<Leader>to", Command: "test.output.open", Desc: "Show output"},
		{Keys: "<Leader>tO", Command: "tests.output.open", Desc: "Toggle output panel"},
		{Keys: "<Leader>tS", Command: "test.cancel", Desc: "Stop"},
		{Keys: "<Leader>tw", Command: "test.watch", Desc: "Toggle watch"},
		{Keys: "<Leader>ta", Command: "test.attach", Desc: "Attach to test"},
		{Keys: "<Leader>tf", Command: "test.file.run", Desc: "Run file"},
		{Keys: "<Leader>tF", Command: "test.failed.run", Desc: "Run failed"},
		{Keys: "<Leader>tp", Command: "test.package.run", Desc: "Run package"},
		{Keys: "<Leader>tc", Command: "test.coverage.run", Desc: "Run with coverage"},
		{Keys: "]t", Command: "test.failure.next", Desc: "Next failure"},
	} {
		k.Mode = "n"
		ks = append(ks, k)
	}
	return append(ks, registry.Keymap{Mode: "global", Keys: "<M-r>", Command: "test.file.run", Desc: "Run this file's tests"})
}

func (x *Tests) editorActions() []registry.EditorAction {
	isTest := func(path string) bool { return x.hasTests(path) }
	return []registry.EditorAction{
		{Name: "tests.file", Icon: "▶", Label: "file", Command: "test.file.run", When: isTest, Order: 10, Help: "editor/pane#tests"},
		{Name: "tests.failed", Label: "failed", Command: "test.failed.run", When: isTest, Order: 20, Help: "editor/pane#tests"},
		{Name: "tests.watch", Icon: "●", Label: "watch", Command: "test.watch", When: isTest, On: func(registry.EditorWindow) bool { return x.watch }, Order: 30,
			Help: "editor/pane#tests"},
		{Name: "tests.coverage", Label: "coverage", Command: "test.coverage.run", On: func(registry.EditorWindow) bool { return x.showCov }, Order: 40,
			When: func(path string) bool { return isTest(path) || len(x.h.CoverageFor(path)) > 0 },
			Help: "editor/pane#tests"},
	}
}

func (x *Tests) Deactivate(ctx context.Context) error {
	x.mu.Lock()
	if x.exec != nil {
		x.exec.Cancel()
	}
	x.mu.Unlock()
	x.work.Stop()
	return x.Disposer.Deactivate(ctx)
}

// Wait waits for the work it has running off the loop: discovery, a scan, a run's end.
func (x *Tests) Wait() { x.work.Wait() }

// Running says a test run is in progress.
func (x *Tests) Running() bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.exec != nil
}

// loadHistory takes the runs kept for the window's directory: none for nil.
func (x *Tests) loadHistory(b []byte) {
	x.history = testrun.NewHistory(20)
	if b == nil {
		return
	}
	if hs, err := testrun.LoadHistory(bytes.NewReader(b)); err == nil {
		x.history = hs
	}
	x.h.Redraw()
}

func (x *Tests) workspace() testrun.Workspace { return testrun.Workspace{Root: editorDir(x.h)} }

// discover is the tests in a buffer, found again when it changes.
func (x *Tests) discover(path string, buf *text.Buffer) *discovery {
	snap := buf.Snapshot()
	x.mu.Lock()
	d := x.found[buf]
	x.mu.Unlock()
	if d != nil && d.version == snap.Version()+1 {
		return d
	}
	src := testrun.Source{Path: path, Text: snap}
	if doc, ok := syntaxOf(x.h, buf); ok {
		src.Syntax = doc
	}
	a, items := x.set.Discover(x.workspace(), src)
	d = &discovery{version: snap.Version() + 1, adapter: a, items: items}
	x.mu.Lock()
	x.found[buf] = d
	x.mu.Unlock()
	if pathx.InsideResolved(path, editorDir(x.h)) && x.set.TestFile(path) {
		x.setFound(path, items)
	}
	return d
}

func (x *Tests) hasTests(path string) bool {
	if f, ok := openBuffer(x.h, path); ok {
		return len(x.discover(path, f.Text).items) > 0
	}
	return false
}

// result is a test's latest outcome: the run in progress's, or the last finished run's that ran it.
func (x *Tests) result(key string) (*testrun.Result, *testrun.Run) {
	x.mu.Lock()
	live := x.live
	x.mu.Unlock()
	if live != nil {
		x.mu.Lock()
		r, ok := live.Result(key)
		x.mu.Unlock()
		if ok {
			return r, live
		}
	}
	runs := x.history.Runs()
	for i := len(runs) - 1; i >= 0; i-- {
		if r, ok := runs[i].Result(key); ok {
			return r, runs[i]
		}
	}
	return nil, nil
}

// subResults are the results of a test's subtests, from the same run as its own.
func subResults(run *testrun.Run, key string) (passed, failed int) {
	if run == nil {
		return
	}
	for _, r := range run.Tests {
		if strings.HasPrefix(r.Key(), key+"/") {
			switch {
			case r.Status == testrun.StatusPassed:
				passed++
			case r.Status.Failing():
				failed++
			}
		}
	}
	return
}

func (x *Tests) decorations(ctx uireg.DecorationCtx) []uireg.Decoration {
	var out []uireg.Decoration
	d := x.discover(ctx.Path, ctx.Buffer)
	debug := len(d.items) > 0 && x.canDebug(d.adapter, d.items[0])
	for _, it := range d.items {
		if it.Line < ctx.Top || it.Line >= ctx.Bottom {
			continue
		}
		style, note := tTestIdle.Name(), ""
		res, run := x.result(it.Key())
		if res != nil {
			took := ""
			if res.Duration > 0 {
				took = kit.Duration(res.Duration)
			}
			switch {
			case res.Status == testrun.StatusRunning:
				note = "running…"
			case res.Status == testrun.StatusPassed && x.history.Flaky(it.Key()):
				style, note = "tests.flaky", "◌ flaky · "+took
			case res.Status == testrun.StatusPassed:
				style, note = "tests.passed", strings.TrimSpace("✓ "+took)
			case res.Status.Failing():
				style = "tests.failed"
				note = "✕ " + took
				if p, f := subResults(run, it.Key()); f > 0 && p+f > 1 {
					note = strings.TrimSuffix(fmt.Sprintf("✕ %d of %d failed · %s", f, p+f, took), " · ")
				} else if it.Kind == testrun.KindRow && res.Failure != nil && res.Failure.Got != "" {
					note = "✕ got " + res.Failure.Got
				}
			case res.Status == testrun.StatusSkipped:
				style, note = tTestSkipped.Name(), "skipped"
			}
		}
		out = append(out, testSign(it, ctx.Path, style, debug))
		if note != "" {
			out = append(out, uireg.Decoration{Kind: uireg.VirtualText, Line: it.Line, Text: note, Style: style, Priority: 20})
		}
	}
	out = append(out, x.failureBlocks(ctx, d)...)
	if x.showCov {
		for l, hits := range x.h.CoverageFor(ctx.Path) {
			if l < ctx.Top || l >= ctx.Bottom {
				continue
			}
			edge := tTestCovered.Name()
			if hits == 0 {
				edge = tTestUncovered.Name()
			}
			out = append(out, uireg.Decoration{Kind: uireg.LineBg, Line: l, Edge: edge, Priority: -5})
		}
	}
	return out
}

// testSign is a test's ▶: a click runs it, ⇧ debugs it where its adapter can, and a right-click offers more.
func testSign(it testrun.Item, file, style string, debug bool) uireg.Decoration {
	args := registry.Args{"key": it.Key(), "file": file}
	d := uireg.Decoration{Kind: uireg.Sign, Line: it.Line, Text: "▶", Style: style, Command: "test.run", Args: args,
		Tooltip: "Run · right-click for more", Priority: 20, Menu: []uireg.SignItem{
			{Label: "Run test", Command: "test.run", Args: args},
			{Label: "Debug test", Command: "test.debug", Args: args},
			{Label: "Run with coverage", Command: "test.run", Args: registry.Args{"key": it.Key(), "file": file, "coverage": true}},
			{Label: "Run file", Command: "test.file.run", Args: registry.Args{"file": file}},
		}}
	if debug {
		d.Modified, d.Tooltip = map[string]string{"shift": "test.debug"}, "Run · ⇧ debug · right-click for more"
	}
	return d
}

// nearest is the test at the cursor: the innermost one starting at or above it.
func (x *Tests) nearest() (testrun.Item, bool) {
	p := window(x.h)
	if p.Text == nil {
		return testrun.Item{}, false
	}
	path := p.Path
	d := x.discover(path, p.Text)
	line := p.Cursor.Line
	best, ok := testrun.Item{}, false
	for _, it := range d.items {
		if it.Line > line {
			continue
		}
		if it.Kind == testrun.KindRow && it.Line != line {
			continue
		}
		if !ok || it.Line >= best.Line {
			best, ok = it, true
		}
	}
	return best, ok
}

// runScope runs the tests a scope names, from file, or the current file for "".
func (x *Tests) runScope(trigger, file string, mode testrun.Mode) error {
	ws := x.workspace()
	p := window(x.h)
	path, buf := p.Path, p.Text
	if file != "" {
		f, ok := openBuffer(x.h, file)
		if !ok {
			return fmt.Errorf("%s isn't open", file)
		}
		path, buf = file, f.Text
	}
	if buf == nil {
		return fmt.Errorf("no file at the cursor")
	}
	d := x.discover(path, buf)
	a := d.adapter
	if a == nil {
		if as := x.set.Detect(ws); len(as) > 0 {
			a = as[0]
		}
	}
	if a == nil {
		return fmt.Errorf("no test runner for this project")
	}
	var items []testrun.Item
	switch trigger {
	case "nearest":
		it, ok := x.nearest()
		if !ok {
			return fmt.Errorf("no test at the cursor")
		}
		items = []testrun.Item{it}
	case "file":
		for _, it := range d.items {
			if it.Kind == testrun.KindTest || it.Kind == testrun.KindSuite && len(it.Path) == 1 {
				items = append(items, it)
			}
		}
		if len(items) == 0 {
			return fmt.Errorf("no tests in this file")
		}
	case "package":
		if len(d.items) == 0 {
			return fmt.Errorf("no tests in this file")
		}
		items = []testrun.Item{{Package: d.items[0].Package, Kind: testrun.KindPackage}}
	case "failed":
		runs := x.history.Runs()
		if len(runs) == 0 {
			return fmt.Errorf("no run yet")
		}
		for _, r := range runs[len(runs)-1].Failed() {
			if r.Test != "" {
				items = append(items, testrun.Item{Package: r.Package, Name: r.Test, Kind: testrun.KindTest})
			}
		}
		if len(items) == 0 {
			return fmt.Errorf("nothing failed last time")
		}
	}
	return x.start(testrun.Request{Adapter: a, Workspace: ws, Items: items, Mode: mode, Trigger: trigger, By: testrun.ByUser,
		Change: testrun.Fingerprint(ws.Root)})
}

// runKeys runs tests by key, as discovered in file.
func (x *Tests) runKeys(file string, keys []string, trigger string, mode testrun.Mode) error {
	f, ok := openBuffer(x.h, file)
	if !ok {
		return fmt.Errorf("%s isn't open", file)
	}
	d := x.discover(file, f.Text)
	var items []testrun.Item
	for _, it := range d.items {
		if slices.Contains(keys, it.Key()) {
			items = append(items, it)
		}
	}
	if d.adapter == nil || len(items) == 0 {
		return fmt.Errorf("no such test")
	}
	ws := x.workspace()
	return x.start(testrun.Request{Adapter: d.adapter, Workspace: ws, Items: items, Mode: mode, Trigger: trigger, By: testrun.ByUser,
		Change: testrun.Fingerprint(ws.Root)})
}

// watchSaved runs the tests a saved file affects.
func (x *Tests) watchSaved(file string) {
	ws := x.workspace()
	x.work.Go(func(context.Context) {
		affected, err := x.set.Affected(ws, file)
		x.h.Do(func() {
			if err != nil {
				x.h.Notify(core.Notice{ID: "tests.watch", Severity: core.SevWarning, Text: err.Error()})
				return
			}
			for a, items := range affected {
				if err := x.start(testrun.Request{Adapter: a, Workspace: ws, Items: items, Mode: testrun.ModeWatch, Trigger: "watch",
					By: testrun.ByWatch, Change: testrun.Fingerprint(ws.Root)}); err != nil {
					x.h.Notify(core.Notice{ID: "tests.watch", Severity: core.SevWarning, Text: err.Error()})
				}
			}
		})
	})
}

// start runs req, the one before it stopping first; its events show as they come.
func (x *Tests) start(req testrun.Request) error {
	x.mu.Lock()
	if x.exec != nil {
		x.exec.Cancel()
	}
	if req.ID == "" {
		req.ID = testrun.NewRunID()
	}
	live := &testrun.Run{ID: req.ID, Trigger: req.Trigger, By: req.By, Change: req.Change, Mode: req.Mode.String(), Adapter: req.Adapter.Name(),
		Start: x.h.Clock().Now()}
	for _, it := range req.Items {
		live.Scope = append(live.Scope, it.Key())
	}
	x.live = live
	defer x.h.RefreshDecorations("tests")
	if req.By == testrun.ByUser {
		r := req
		x.last = &r
	}
	x.mu.Unlock()
	exec, err := testrun.Start(context.Background(), req, func(e testrun.Event) {
		x.mu.Lock()
		if x.live == live {
			live.Apply(e)
		}
		x.mu.Unlock()
		x.h.RefreshDecorations("tests")
	})
	if err != nil {
		x.mu.Lock()
		x.live = nil
		x.mu.Unlock()
		return err
	}
	x.mu.Lock()
	x.exec = exec
	x.mu.Unlock()
	x.work.Go(func(context.Context) {
		run, err := exec.Wait()
		x.h.Do(func() {
			x.mu.Lock()
			if x.exec == exec {
				x.exec, x.live = nil, nil
			}
			x.mu.Unlock()
			x.h.RefreshDecorations("tests")
			if run == nil {
				if err != nil {
					kit.NotifyError(x.h, "tests.run", err, false)
				}
				return
			}
			if run.Status == testrun.StatusCanceled {
				return
			}
			x.history.Add(run)
			if req.Mode == testrun.ModeCoverage && run.Coverage != nil {
				x.h.ClearCoverage("tests")
				for file, hits := range run.Coverage.Files {
					x.h.SetCoverage("tests", file, hits)
				}
				x.showCov = true
			}
			x.saveHistory()
			x.h.RefreshDecorations("tests")
		})
	})
	return nil
}

// saveHistory keeps the runs for the window's directory, off the loop.
func (x *Tests) saveHistory() {
	var b bytes.Buffer
	if err := x.history.Save(&b); err == nil {
		x.state.Write(b.Bytes())
	}
}

// nextFailure goes to the next failing test's assertion, in any file.
func (x *Tests) nextFailure() error {
	runs := x.history.Runs()
	if len(runs) == 0 {
		return fmt.Errorf("no run yet")
	}
	var locs []*testrun.Loc
	for _, r := range runs[len(runs)-1].Failed() {
		if r.Failure != nil && r.Failure.Loc != nil {
			locs = append(locs, r.Failure.Loc)
		}
	}
	if len(locs) == 0 {
		return fmt.Errorf("no failure to go to")
	}
	p := window(x.h)
	path, line := p.Path, p.Cursor.Line
	next := locs[0]
	for _, l := range locs {
		if l.File == path && l.Line > line {
			next = l
			break
		}
	}
	ctx := context.Background()
	return x.h.Run(ctx, "editor.open", registry.Args{"path": next.File, "line": next.Line + 1})
}

// counts is the last run's counts as the sidebar's Tests entry notes them: "48 ✓", "2 ✕"; "" before a run.
func (x *Tests) counts() string {
	if x == nil {
		return ""
	}
	runs := x.history.Runs()
	if len(runs) == 0 {
		return ""
	}
	passed, failed, _ := runs[len(runs)-1].Counts()
	if failed > 0 {
		return fmt.Sprintf("%d ✕", failed)
	}
	return fmt.Sprintf("%d ✓", passed)
}

// statusSegment is TESTS with the last run's counts, or the one running.
func (x *Tests) statusSegment(c *ui.Ctx) {
	x.mu.Lock()
	live := x.live
	x.mu.Unlock()
	var passed, failed int
	label := "TESTS"
	switch {
	case live != nil:
		x.mu.Lock()
		passed, failed, _ = live.Counts()
		x.mu.Unlock()
		label = "TESTS …"
	default:
		runs := x.history.Runs()
		if len(runs) == 0 {
			return
		}
		passed, failed, _ = runs[len(runs)-1].Counts()
	}
	c.Row("tests", ui.Style{H: ui.Flex(1), Gap: 6, Cross: ui.Center, Help: "editor/pane#tests", Role: ui.RoleStatus, Label: "Tests"}, func(c *ui.Ctx) {
		c.Text("l", label, draw.StatusText(c, kit.TStatusFg))
		if failed > 0 {
			c.Text("f", fmt.Sprintf("%d ✕", failed), draw.StatusText(c, tTestFailed))
		}
		c.Text("p", fmt.Sprintf("%d ✓", passed), draw.StatusText(c, tTestPassed))
	})
}

// failed is how many tests failed in the last run.
func (x *Tests) failed() int {
	runs := x.history.Runs()
	if len(runs) == 0 {
		return 0
	}
	_, failed, _ := runs[len(runs)-1].Counts()
	return failed
}
