package app_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/registry"
)

// lookRecorder is a test's T that keeps what the harness logs and errors, and fails when told to, so a test can see
// what a failing test is told.
type lookRecorder struct {
	testing.TB
	fail       bool
	logs, errs []string
}

func (r *lookRecorder) Failed() bool    { return r.fail || r.TB.Failed() }
func (r *lookRecorder) Log(args ...any) { r.logs = append(r.logs, fmt.Sprint(args...)) }
func (r *lookRecorder) Errorf(f string, args ...any) {
	r.errs = append(r.errs, fmt.Sprintf(f, args...))
}

// busyScene is a scene with work of the test's under way while busy is set.
func busyScene(rec *lookRecorder) (*apptest.Scene, *bool) {
	s := apptest.New(rec, apptest.Options{})
	busy := new(bool)
	s.Registry().Contribute(registry.Busy{Name: "the test's work", Busy: func() bool { return *busy }})
	s.Quiet()
	return s, busy
}

// A failing test lists the reads of the frame it took while the app was busy, outside a wait, where it took them: the
// likeliest reason it passed on a quiet machine. Reads in a wait's condition, in Midway, or settled first aren't.
func TestAFailingTestListsTheReadsTakenWhileBusy(t *testing.T) {
	rec := &lookRecorder{}
	t.Run("scene", func(t *testing.T) {
		rec.TB = t
		s, busy := busyScene(rec)
		*busy = true
		_ = s.Has("nothing") // the race: read while the work is under way
		s.Midway(func() { _ = s.Text() })
		s.Until("the frame", func() bool { return s.Text() != "" })
		*busy = false
		s.WantFrame()
		_ = s.Text()
		rec.fail = true
	})
	report := strings.Join(rec.logs, "\n")
	if n := strings.Count(report, "looks_test.go:"); n != 1 {
		t.Fatalf("the report lists %d reads, want the one taken while busy:\n%s", n, report)
	}
	if !strings.Contains(report, "the test's work") || !strings.Contains(report, "Text") {
		t.Errorf("the report doesn't say what was read and what was busy:\n%s", report)
	}
}

// A passing test is told nothing about them.
func TestAPassingTestHearsNothingOfReadsWhileBusy(t *testing.T) {
	rec := &lookRecorder{}
	t.Run("scene", func(t *testing.T) {
		rec.TB = t
		s, busy := busyScene(rec)
		*busy = true
		_ = s.Text()
	})
	if len(rec.logs) > 0 {
		t.Errorf("a passing test logged: %q", rec.logs)
	}
}

// With ORIEL_TEST_LOOKS=strict, each read taken while busy fails the test where it's taken.
func TestStrictLooksFailAtTheRead(t *testing.T) {
	t.Setenv(apptest.LooksEnv, "strict")
	rec := &lookRecorder{}
	t.Run("scene", func(t *testing.T) {
		rec.TB = t
		s, busy := busyScene(rec)
		_ = s.Text()
		*busy = true
		_ = s.Find("nothing")
		*busy = false
	})
	if len(rec.errs) != 1 || !strings.Contains(rec.errs[0], "looks_test.go:") || !strings.Contains(rec.errs[0], "the test's work") {
		t.Errorf("errors %q, want one at the read taken while busy", rec.errs)
	}
}
