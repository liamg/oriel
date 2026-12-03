package apptest

import (
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/liamg/oriel/render"
)

// LooksEnv set to "strict" fails a test at each look taken while the app had work under way, rather than listing them
// once it has failed.
const LooksEnv = "ORIEL_TEST_LOOKS"

// A look is a test's read of the frame (Text, Access and what's built on them: Has, Find, Node, Count…) outside a
// wait. One taken while work is still under way may see the frame from before the work lands: the race behind most
// flaky scene tests. Each is noted, and a failing test lists them with what was busy.
type look struct{ at, what, busy string }

// Text is the last frame's runs of text, one a line (Headless.Text), noted as a look.
func (s *Scene) Text() string {
	s.looked("Text")
	return s.Headless.Text()
}

// Access is the last frame's accessibility tree (Headless.Access), noted as a look.
func (s *Scene) Access() *render.AccessNode {
	s.looked("the accessibility tree")
	return s.Headless.Access()
}

// List is the last frame's display list (Headless.List), noted as a look.
func (s *Scene) List() *render.List {
	s.looked("the display list")
	return s.Headless.List()
}

// wait marks a wait begun, until the func it answers is called: what's read meanwhile is the wait's condition, not a
// look.
func (s *Scene) wait() func() {
	s.waits++
	return func() { s.waits-- }
}

// looked notes a look taken while the app has work under way: a contributor busy, work handed to the loop and not
// yet run, or a redraw asked for since the frame was drawn (busyNow).
func (s *Scene) looked(what string) {
	if s.midway || s.waits > 0 || s.Headless == nil {
		return
	}
	busy := s.busyNow()
	if len(busy) == 0 {
		return
	}
	at := lookedFrom()
	if at == "" {
		return
	}
	l := look{at: at, what: what, busy: strings.Join(busy, ", ")}
	if s.strictLooks {
		s.T.Errorf("%s: read %s while the app was still busy (%s): wait for what it shows (Until, WantFrame, Quiet), or "+
			"look inside Midway", l.at, l.what, l.busy)
		return
	}
	for _, o := range s.looks {
		if o.at == l.at {
			return
		}
	}
	if len(s.looks) < 10 {
		s.looks = append(s.looks, l)
	}
}

// lookedFrom is where outside this package and the headless app the look was taken.
func lookedFrom() string {
	pcs := make([]uintptr, 32)
	n := runtime.Callers(3, pcs)
	frames := runtime.CallersFrames(pcs[:n])
	for {
		f, more := frames.Next()
		if !strings.HasPrefix(f.Function, "github.com/liamg/oriel/app/apptest.") && !strings.HasPrefix(f.Function, "github.com/liamg/oriel/app/shell.") {
			if f.File == "" {
				return ""
			}
			return fmt.Sprintf("%s:%d", shortPath(f.File), f.Line)
		}
		if !more {
			return ""
		}
	}
}

// shortPath is file from its package's directory on.
func shortPath(file string) string {
	parts := strings.Split(file, "/")
	if len(parts) > 2 {
		return strings.Join(parts[len(parts)-2:], "/")
	}
	return file
}

// reportLooks lists, once the test has failed, the looks it took while the app was busy: the likeliest reason a
// test that passes on a quiet machine fails on a loaded one.
func (s *Scene) reportLooks() {
	if !s.T.Failed() || len(s.looks) == 0 {
		return
	}
	var b strings.Builder
	b.WriteString("these reads of the frame came while the app was still busy, so they may have seen it before that work " +
		"landed; wait for what they check (Until, WantFrame, Quiet), or look inside Midway:")
	for _, l := range s.looks {
		fmt.Fprintf(&b, "\n  %s: %s, with %s", l.at, l.what, l.busy)
	}
	s.T.Log(b.String())
}

// strictLooksFromEnv says whether LooksEnv asks for looks to fail.
func strictLooksFromEnv() bool { return os.Getenv(LooksEnv) == "strict" }
