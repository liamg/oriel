package ratchet

import (
	"go/ast"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/tools/layout"
)

// ceilings may only fall: when a count drops, lower its ceiling to match (AGENTS.md, "Ratchets").
var ceilings = map[string]int{
	"core.Kind* compared outside its kind": 0,
	"kind data read outside its kind":      0,
	"*shell outside app/shell":             0,
	"cfg.Store":                            0,
	"cfg.Host":                             0,
	"functions over 120 lines in app/":     0,
	"files over 900 lines in app/":         0,
	"functions over 120 lines in host/":    0,
	"functions over 120 lines elsewhere":   29,
	"files over 900 lines in host/":        0,
	"Focus calls outside ui/":              0,
	"RequestFocus calls outside ui/":       34,
	"multi-line Input outside Prose":       0,
	"mutable package-level vars":           0,
	// The rest of the tree (cmd, sandbox, render, regex, integ…) is held to the same rule from here, its count only
	// falling: what's truly process-wide (a cgo callback's map, an init-time registry) goes in stateAllowed with why.
	"mutable package-level vars elsewhere": 49,
	"tests writing package-level vars":     0,
	// A test that sleeps guesses how long work takes, and a busy machine makes it wrong: tests wait for the work
	// (apptest's Quiet, a Busy or Wait) or move a clock of their own (internal/clock/clocktest).
	"time.Sleep in tests": 16,
	// Work started with a bare go statement is counted by nothing, so a test can't wait for it: plugin.Go, a
	// plugin.Load, work.Busy or work.Work (whose Loop is for what runs as long as the plugin) count it.
	"go statements in app/": 6,
	// What only a wall clock can measure runs behind the perf build tag (make perf), never in go test ./...
	"wall-clock measures in tests": 3,
	// A timer in a test either guards a hang or guesses how long work takes; a test waits for the work instead.
	"timers in tests": 68,
	// A plugin reads time from h.Clock(), which a test moves: the wall clock is what a scene's never reaches, and
	// timers on it run whatever the test does. What truly needs the real clock says why with "//oriel:realtime
	// <reason>" on its line or the one above, and isn't counted, here or in the test timing ratchets.
	"wall clock read in app/":   113,
	"wall-clock timers in app/": 12,
	// A context with a deadline in a test is a timer by another name: a guess at how long the work takes, which a
	// loaded runner gets wrong. A test waits for the work (internal/waitfor, apptest's waits) and passes t.Context().
	"context timeouts in tests": 61,
	// A loop that yields (runtime.Gosched) or keeps its own deadline (time.Now) until something happens hangs or
	// guesses, and says nothing of what it waited for: internal/waitfor's Poll, Change and Recv do it once, right.
	"spin-waits in tests": 0,
	// A test frames and runs the loop's queue through apptest's waits (Until, Quiet), not a loop of its own.
	"RunQueued in tests outside apptest": 2,
	// Whether a path is in a directory is internal/pathx's (Inside, Rel), not a HasPrefix(rel, "..") that misreads a
	// child named "..foo".
	"hand-written path containment": 0,
}

// stateAllowed are the package-level vars MutableVars may pass over, by "dir.name", and why each is safe to share.
var stateAllowed = map[string]string{
	"plugin.native":         "linked-in native plugins, registered from their init (oriel build --with)",
	"ui/widget.fadeIn":      "a transition read, never written",
	"ui/widget.tickIn":      "a transition read, never written",
	"ui/widget.fade":        "a transition read, never written",
	"ui/widget.dropIn":      "a transition read, never written",
	"ui/widget.riseIn":      "a transition read, never written",
	"ui/widget.slideIn":     "a transition read, never written",
	"ui/widget.platform":    "the platform's editing modifiers, from GOOS",
	"core.dataTypes":        "kinds' data types, registered from init",
	"core.eventsMu":         "guards the event types, registered from init",
	"core.eventTypes":       "event types, registered from init",
	"core.eventNames":       "event types, registered from init",
	"agent/packs.loaded":    "the embedded packs, parsed once on first use",
	"agent/prompts.builtin": "the embedded prompts, parsed once on first use",
	"text.boundaryCache":    "a test's memo of a pure function",

	"cmd/oriel/dev.started":          "the process's start, for the startup time it reports",
	"fswatch.opened":                 "the descriptors every watcher holds, against the process's own limit",
	"fswatch.fdBudget":               "the process's descriptor limit, read once",
	"internal/fsx.inFrame":           "a check build's goroutines in a frame, by goroutine id",
	"internal/isolate.started":       "the test binary's running tests, each isolated once",
	"internal/isolate.userHome":      "the HOME the test binary started with",
	"internal/leaktest.checked":      "the test binary's running tests, each checked once",
	"render/gio.atspiShared":         "the process's one registration on the accessibility bus",
	"render/gio.appkitBridges":       "a cgo callback table: AppKit calls back with a handle",
	"render/gio.appkitIDs":           "a cgo callback table's handles",
	"render/gio.closeWindows":        "a cgo callback table: AppKit calls back with a handle",
	"render/gio.closeIDs":            "a cgo callback table's handles",
	"render/gio.dropWindows":         "a cgo callback table: AppKit calls back with a handle",
	"render/gio.dropIDs":             "a cgo callback table's handles",
	"render/gio.hoverIDs":            "a cgo callback table's handles",
	"render/gio.occlusionWindows":    "a cgo callback table: AppKit calls back with a handle",
	"render/gio.occlusionIDs":        "a cgo callback table's handles",
	"render/gio.sideWindows":         "a cgo callback table: AppKit calls back with a handle",
	"render/gio.sideIDs":             "a cgo callback table's handles",
	"render/typeset.bundled":         "the embedded fonts, parsed once on first use",
	"render/typeset.faceIDs":         "face ids unique in the process, for caches every window shares",
	"render/typeset.systemFontFiles": "the system's font files, found once",
	"sandbox.alwaysMu":               "guards the machine's always-allow file",
	"sandbox/container.buildMu":      "one image build at a time on the machine's container engine",
	"sandbox/helper.carried":         "a custom build's helper, set from its generated init",
	"sandbox/runner.provisionMu":     "guards the machine's toolchain directory",
	"syntax.builtin":                 "the embedded grammars, decompressed once on first use",
	"syntax.packs":                   "the embedded pack checksums, parsed once",
	"theme.tokensMu":                 "guards the tokens, declared from package vars",
	"theme.tokens":                   "tokens, declared from package vars",
	"theme.byName":                   "tokens, declared from package vars",
	"theme.semantic":                 "theme's own tokens, declared from package vars",
	"theme.pairsMu":                  "guards the readable pairs, declared beside their tokens",
	"theme.pairs":                    "readable pairs, declared beside their tokens",
	"vim/vimtest.oracleFlag":         "a test binary's flag",
	"vim/vimtest.specCache":          "the vendored specs, read once a test binary",
	"vim/vimtest/nvim.versionOnce":   "the pinned nvim, checked once a test binary",
	"vim/vimtest/nvim.versionErr":    "the pinned nvim, checked once a test binary",
	"voice.pulseLoaded":              "libpulse, loaded into the process once",
	"zstd.predefined":                "the RFC's default tables, built at init and only read",
}

// handWritten are files less those generated.
func handWritten(files []File) []File {
	var out []File
	for _, f := range files {
		if !ast.IsGenerated(f.AST) {
			out = append(out, f)
		}
	}
	return out
}

// tests are files' tests alone.
func tests(files []File) []File {
	var out []File
	for _, f := range files {
		if strings.HasSuffix(f.Path, "_test.go") {
			out = append(out, f)
		}
	}
	return out
}

func repoRoot(t *testing.T) string {
	wd, _ := os.Getwd()
	r, err := layout.Root(wd)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func without(files []File, prefixes ...string) []File {
	var out []File
	for _, f := range files {
		keep := true
		for _, p := range prefixes {
			if strings.HasPrefix(f.Path, p) {
				keep = false
			}
		}
		if keep {
			out = append(out, f)
		}
	}
	return out
}

func TestRatchets(t *testing.T) {
	root := repoRoot(t)
	app, err := Parse(root, "app")
	if err != nil {
		t.Fatal(err)
	}
	host, err := Parse(root, "host")
	if err != nil {
		t.Fatal(err)
	}
	all, err := Parse(root, ".")
	if err != nil {
		t.Fatal(err)
	}
	all = without(all, "tools/", "spec/")
	notUI := without(all, "ui/")
	productDirs := []string{"app", "plugin", "ui", "gitx", "core", "registry", "host", "agent"}
	product, err := ParseAll(root, productDirs...)
	if err != nil {
		t.Fatal(err)
	}
	rest, err := ParseAll(root, ".")
	if err != nil {
		t.Fatal(err)
	}
	rest = without(rest, "tools/", "spec/", "vendor/", "third_party/", ".claude/", ".git/")
	for _, d := range productDirs {
		rest = without(rest, d+"/")
	}
	withTests, err := ParseAll(root, ".")
	if err != nil {
		t.Fatal(err)
	}
	withTests = without(withTests, "tools/", "spec/", "vendor/", "internal/testhook/")
	counts := map[string][]Hit{
		"core.Kind* compared outside its kind": KindCompares(without(all, "core/")),
		"kind data read outside its kind":      KindStandIns(without(all, "core/")),
		"*shell outside app/shell":             TypeRefs(without(app, "app/shell/"), "shell"),
		"cfg.Store":                            Selectors(app, "cfg.Store"),
		"cfg.Host":                             Selectors(app, "cfg.Host"),
		"functions over 120 lines in app/":     LongFuncs(app, 120),
		"files over 900 lines in app/":         LongFiles(app, 900),
		"functions over 120 lines in host/":    LongFuncs(host, 120),
		"files over 900 lines in host/":        LongFiles(host, 900),
		"functions over 120 lines elsewhere":   LongFuncs(handWritten(without(all, "app/", "host/", "third_party/")), 120),
		"Focus calls outside ui/":              UICalls(notUI, "Focus", "FocusInto"),
		"RequestFocus calls outside ui/":       UICalls(notUI, "RequestFocus"),
		"multi-line Input outside Prose":       Multiline(notUI),
		"mutable package-level vars":           MutableVars(product, layout.Module, stateAllowed),
		"mutable package-level vars elsewhere": MutableVars(rest, layout.Module, stateAllowed),
		"tests writing package-level vars":     allowedOut(TestVarWrites(withTests, layout.Module), stateAllowed),
		"time.Sleep in tests":                  Realtime(withTests, PkgSelectors(tests(withTests), "time", "Sleep")),
		"go statements in app/":                GoStmts(without(app, "app/apptest/")),
		"wall-clock measures in tests":         Realtime(withTests, wallClock(Untagged(tests(withTests), "perf"))),
		"timers in tests":                      Realtime(withTests, AnyPkgSelectors(Untagged(tests(withTests), "perf"), "time", "After", "Tick", "NewTimer", "NewTicker", "AfterFunc")),
		"context timeouts in tests":            Realtime(withTests, AnyPkgSelectors(Untagged(tests(withTests), "perf"), "context", "WithTimeout", "WithDeadline")),
		"spin-waits in tests":                  SpinWaits(Untagged(tests(withTests), "perf")),
		"wall clock read in app/":              Realtime(app, AnyPkgSelectors(without(app, "app/apptest/"), "time", "Now", "Since", "Until")),
		"wall-clock timers in app/":            Realtime(app, AnyPkgSelectors(without(app, "app/apptest/"), "time", "After", "Tick", "NewTimer", "NewTicker", "AfterFunc")),
		"RunQueued in tests outside apptest":   Calls(without(Untagged(tests(withTests), "perf"), "app/apptest/"), "RunQueued"),
		"hand-written path containment":        DotDotPrefixes(without(all, "internal/pathx/", "catalog/lint.go", "vim/ex.go", "vim/vimtest/mine/")),
	}
	for name, hits := range counts {
		ceiling, ok := ceilings[name]
		if !ok {
			t.Errorf("%s: no ceiling", name)
			continue
		}
		switch n := len(hits); {
		case n > ceiling:
			for _, h := range hits {
				t.Logf("  %s: %s", h.Pos, h.What)
			}
			t.Errorf("%s: %d, over its ceiling of %d", name, n, ceiling)
		case n < ceiling:
			t.Logf("%s: %d, under its ceiling of %d: lower the ceiling", name, n, ceiling)
		}
	}
}

// A session's kind-specific data is its kind's (core.KindData), not fields every session carries, which would stand in
// for its kind: se.PR != "".
func TestNoKindFields(t *testing.T) {
	st := reflect.TypeFor[core.SessionState]()
	for _, name := range []string{"PR", "PRRef", "Job", "Review", "Unplanned"} {
		if _, ok := st.FieldByName(name); ok {
			t.Errorf("core.SessionState has %s: it belongs in its kind's data", name)
		}
	}
}

// wallClock finds what measures the machine rather than the code: elapsed time and the process's allocations.
func wallClock(files []File) []Hit {
	return append(PkgSelectors(files, "time", "Since"), append(PkgSelectors(files, "runtime", "ReadMemStats"), PkgSelectors(files, "testing", "AllocsPerRun")...)...)
}

// allowedOut drops the hits on vars allowed.
func allowedOut(hits []Hit, allowed map[string]string) []Hit {
	var out []Hit
	for _, h := range hits {
		if allowed[h.What] == "" {
			out = append(out, h)
		}
	}
	return out
}
