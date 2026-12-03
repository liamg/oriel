// Command chaoschanged runs the tests a change touches under make test-chaos's conditions (ORIEL_TEST_CHAOS: work off
// the loop slowed by a random while), a few times each, so a test that passes only because that work was quick
// fails on the change that wrote it rather than later on a loaded runner. A test counts as touched when a line of
// it changed, or a line of a helper in its package's tests that it names.
//
//	chaoschanged [-count n] [-chaos ms] [revs]
//
// revs is what git diff compares: origin/main...HEAD unless given (CI passes HEAD^1 HEAD, a pull request's merge
// commit against its base).
package main

import (
	"bufio"
	"flag"
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/liamg/oriel/tools/layout"
)

func main() {
	count := flag.Int("count", 3, "runs of each test")
	chaos := flag.Int("chaos", 60, "the longest while work off the loop is slowed by, in milliseconds")
	flag.Parse()
	revs := flag.Args()
	if len(revs) == 0 {
		revs = []string{"origin/main...HEAD"}
	}
	wd, _ := os.Getwd()
	root, err := layout.Root(wd)
	if err != nil {
		fail(err)
	}
	git := exec.Command("git", append(append([]string{"diff", "-U0", "--no-color"}, revs...), "--", "*_test.go")...)
	git.Dir = root
	diff, err := git.Output()
	if err != nil {
		fail(fmt.Errorf("git diff %s: %w", strings.Join(revs, " "), err))
	}
	touched, err := Touched(root, ChangedLines(string(diff)))
	if err != nil {
		fail(err)
	}
	if len(touched) == 0 {
		fmt.Println("chaoschanged: no tests changed")
		return
	}
	failed := false
	for _, dir := range slices.Sorted(maps.Keys(touched)) {
		names := touched[dir]
		args := []string{"test", "-count", strconv.Itoa(*count), "-shuffle=on", "-run", "^(" + strings.Join(names, "|") + ")$", "./" + dir}
		fmt.Printf("chaoschanged: go %s\n", strings.Join(args, " "))
		cmd := exec.Command("go", args...)
		cmd.Dir, cmd.Stdout, cmd.Stderr = root, os.Stdout, os.Stderr
		cmd.Env = append(os.Environ(), fmt.Sprintf("ORIEL_TEST_CHAOS=%d", *chaos))
		if err := cmd.Run(); err != nil {
			failed = true
		}
	}
	if failed {
		os.Exit(1)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "chaoschanged:", err)
	os.Exit(2)
}

var hunk = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@`)

// ChangedLines reads a unified diff for the lines each file has new or changed, by its slash path; a hunk that only
// removes lines counts the line after them.
func ChangedLines(diff string) map[string][]int {
	out := map[string][]int{}
	file := ""
	sc := bufio.NewScanner(strings.NewReader(diff))
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		line := sc.Text()
		if name, ok := strings.CutPrefix(line, "+++ "); ok {
			file = ""
			if name != "/dev/null" {
				file = strings.TrimPrefix(name, "b/")
			}
			continue
		}
		m := hunk.FindStringSubmatch(line)
		if m == nil || file == "" {
			continue
		}
		start, _ := strconv.Atoi(m[1])
		n := 1
		if m[2] != "" {
			n, _ = strconv.Atoi(m[2])
		}
		for i := range max(n, 1) {
			out[file] = append(out[file], start+i)
		}
	}
	return out
}

// Touched are the tests, by package directory, that changed lines fall in: a Test function, or one in the same
// package's test files that names a helper they fall in. Files the build leaves out (another platform's, perf's) and
// testdata are passed over.
func Touched(root string, changed map[string][]int) (map[string][]string, error) {
	helpers := map[string]map[string]bool{} // dir → helpers changed
	tests := map[string]map[string]bool{}
	add := func(m map[string]map[string]bool, dir, name string) {
		if m[dir] == nil {
			m[dir] = map[string]bool{}
		}
		m[dir][name] = true
	}
	for file, lines := range changed {
		if !strings.HasSuffix(file, "_test.go") || strings.Contains("/"+file, "/testdata/") || strings.HasPrefix(file, "vendor/") {
			continue
		}
		f, fset, ok, err := parseBuilt(filepath.Join(root, file))
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		dir := filepath.ToSlash(filepath.Dir(file))
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			from, to := fset.Position(fn.Pos()).Line, fset.Position(fn.End()).Line
			if !slices.ContainsFunc(lines, func(l int) bool { return l >= from && l <= to }) {
				continue
			}
			if isTest(fn) {
				add(tests, dir, fn.Name.Name)
			} else if fn.Recv == nil {
				add(helpers, dir, fn.Name.Name)
			}
		}
	}
	for dir, names := range helpers {
		files, _ := filepath.Glob(filepath.Join(root, dir, "*_test.go"))
		for _, path := range files {
			f, _, ok, err := parseBuilt(path)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
			for _, d := range f.Decls {
				if fn, ok := d.(*ast.FuncDecl); ok && isTest(fn) && mentions(fn, names) {
					add(tests, dir, fn.Name.Name)
				}
			}
		}
	}
	out := map[string][]string{}
	for dir, names := range tests {
		out[dir] = slices.Sorted(maps.Keys(names))
	}
	return out, nil
}

// parseBuilt parses a test file, and says whether this platform's default build has it.
func parseBuilt(path string) (*ast.File, *token.FileSet, bool, error) {
	if ok, err := build.Default.MatchFile(filepath.Dir(path), filepath.Base(path)); err != nil || !ok {
		return nil, nil, false, err
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	return f, fset, err == nil, err
}

func isTest(fn *ast.FuncDecl) bool {
	return fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Test") && fn.Name.Name != "TestMain"
}

// mentions says whether fn names any of names.
func mentions(fn *ast.FuncDecl, names map[string]bool) bool {
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && names[id.Name] {
			found = true
		}
		return !found
	})
	return found
}
