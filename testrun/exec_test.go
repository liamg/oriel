package testrun

import (
	"context"
	"io"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/liamg/oriel/internal/clock/clocktest"
	"github.com/liamg/oriel/internal/testhook"
	"github.com/liamg/oriel/internal/waitfor"
)

func goBasic(t *testing.T) (Workspace, string) {
	root := fixtureRoot(t, "go/basic")
	return Workspace{Root: root, Env: []string{"GOWORK=off", "GOFLAGS=-count=1"}}, root
}

func TestExecStreamsEventsIntoARun(t *testing.T) {
	ws, root := goBasic(t)
	file := filepath.Join(root, "calc", "calc_test.go")
	items := []Item{{Package: "example.com/basic/calc", Name: "TestGotWant", File: file, Kind: KindTest}}
	var seen []Event
	x, err := Start(context.Background(), Request{Adapter: &Go{}, Workspace: ws, Items: items, Trigger: "nearest", By: ByUser}, func(e Event) {
		seen = append(seen, e)
	})
	if err != nil {
		t.Fatal(err)
	}
	run, err := x.Wait()
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) == 0 || seen[0].Kind != Started {
		t.Fatalf("events = %+v", seen)
	}
	r, ok := run.Result(items[0].Key())
	if !ok || r.Status != StatusFailed || r.Failure == nil {
		t.Fatalf("result = %+v", r)
	}
	if loc := r.Failure.Loc; loc == nil || loc.File != file || loc.Line != 15 {
		t.Errorf("loc = %+v, want %s:16", loc, file)
	}
	if run.Status != StatusFailed || run.ID == "" || run.Trigger != "nearest" || run.By != ByUser || run.End.Before(run.Start) {
		t.Errorf("run = %s %q %q %s", run.Status, run.ID, run.Trigger, run.By)
	}
	if !strings.Contains(run.Raw, `"Action":"fail"`) || len(run.Scope) != 1 {
		t.Errorf("raw output or scope missing: scope %q", run.Scope)
	}
	if p, f, s := run.Counts(); p != 0 || f != 1 || s != 0 {
		t.Errorf("counts = %d %d %d", p, f, s)
	}
}

func slowItem(root string) []Item {
	return []Item{{Package: "example.com/basic/slow", Name: "TestSlow", File: filepath.Join(root, "slow", "slow_test.go"), Kind: KindTest}}
}

func TestExecCancel(t *testing.T) {
	ws, root := goBasic(t)
	started := make(chan struct{})
	var once bool
	x, err := Start(context.Background(), Request{Adapter: &Go{}, Workspace: ws, Items: slowItem(root)}, func(e Event) {
		if e.Kind == Started && e.Test == "TestSlow" && !once {
			once = true
			close(started)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	waitfor.Recv(t, "TestSlow to start", started)
	x.Cancel()
	run, _ := x.Wait()
	if run.Status != StatusCanceled {
		t.Errorf("status = %s, want canceled", run.Status)
	}
}

// A run still going when its Timeout runs out on its clock is killed, and the tests it was running time out.
func TestExecTimeout(t *testing.T) {
	ws, root := goBasic(t)
	clk := clocktest.New(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	started := make(chan struct{})
	var once sync.Once
	x, err := Start(context.Background(), Request{Adapter: &Go{}, Workspace: ws, Items: slowItem(root), Timeout: 3 * time.Second, Clock: clk}, func(e Event) {
		if e.Kind == Started && e.Test == "TestSlow" {
			once.Do(func() { close(started) })
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	waitfor.Recv(t, "TestSlow to start", started)
	clk.Advance(3 * time.Second)
	run, _ := x.Wait()
	if run.Status != StatusTimedOut {
		t.Errorf("status = %s, want timed out", run.Status)
	}
	r, ok := run.Result(slowItem(root)[0].Key())
	if !ok || r.Status != StatusTimedOut || r.Failure == nil || r.Failure.Reason != ReasonTimeout {
		t.Errorf("TestSlow = %+v", r)
	}
}

// shell is an adapter that runs a shell line and reads nothing from it.
type shell struct {
	Go
	line string
}

func (s *shell) Command(Workspace, []Item, Mode) (Cmd, error) {
	return Cmd{Args: []string{"sh", "-c", s.line}}, nil
}
func (*shell) Parse(r io.Reader, _ func(Event)) error { _, err := io.Copy(io.Discard, r); return err }

// os/exec: "If WaitDelay is non-zero, ... Wait ... closes the I/O pipes after the command exits" — a child left
// holding the runner's stdout doesn't keep the run going.
func TestExecEndsWhenAChildHoldsStdout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a shell line")
	}
	testhook.Set(t, &waitDelay, 200*time.Millisecond)
	x, err := Start(context.Background(), Request{Adapter: &shell{line: "echo hi; sleep 30 &"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitfor.Recv(t, "the run to end with a child holding its stdout", x.Done())
	if run, _ := x.Wait(); run.Raw != "hi\n" || run.Status == StatusError {
		t.Errorf("raw = %q, status %s", run.Raw, run.Status)
	}
}
