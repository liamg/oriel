package testrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/liamg/oriel/internal/clock"
	"github.com/liamg/oriel/internal/procgroup"
)

// killGroup runs the command in a process group of its own, and stops the whole group when the run is cancelled:
// go test and npx start children of their own.
func killGroup(c *exec.Cmd) {
	procgroup.Own(c)
	c.Cancel = func() error { return procgroup.Kill(c) }
}

// waitDelay is how long a run waits, after its command exits, for children still holding its output.
var waitDelay = 3 * time.Second

// Request is a run to start.
type Request struct {
	Adapter   Adapter
	Workspace Workspace
	Items     []Item // empty runs everything
	Mode      Mode
	Trigger   string        // what asked: "nearest", "file", "last", "failed", "package", "all", "watch"…
	By        By            // who asked
	Change    string        // a fingerprint of the code being tested (a tree hash), for flaky detection
	Timeout   time.Duration // kill the run after this long; tests still running time out. Zero: no limit
	ID        string        // the run's id; one is made when empty
	Clock     clock.Clock   // times Timeout and stamps the run; the system's if nil
}

// errTimedOut ends a run whose Timeout ran out.
var errTimedOut = errors.New("testrun: timed out")

// Exec is a run in progress.
type Exec struct {
	run    *Run
	cancel context.CancelFunc
	done   chan struct{}
	err    error
}

// Start runs req's command and streams what it reports to emit, from a goroutine of its own, as it happens.
// Events are folded into the Run that Wait returns. Cancel the context, or call Cancel, to stop it.
func Start(ctx context.Context, req Request, emit func(Event)) (*Exec, error) {
	cmd, err := req.Adapter.Command(req.Workspace, req.Items, req.Mode)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "oriel-testrun-")
	if err != nil {
		return nil, err
	}
	if err := writeFiles(dir, cmd.Files); err != nil {
		return nil, err
	}
	expand := func(s string) string { return strings.ReplaceAll(s, RunDir, dir) }
	args := make([]string, len(cmd.Args))
	for i, a := range cmd.Args {
		args[i] = expand(a)
	}
	if len(args) == 0 {
		return nil, errors.New("testrun: empty command")
	}
	clk := clock.Or(req.Clock)
	ctx, cancelCause := context.WithCancelCause(ctx)
	cancel := func() { cancelCause(context.Canceled) }
	stopTimeout := func() bool { return false }
	if req.Timeout > 0 {
		stopTimeout = clk.AfterFunc(req.Timeout, func() { cancelCause(errTimedOut) }).Stop
	}
	c := exec.CommandContext(ctx, args[0], args[1:]...)
	c.Dir = cmd.Dir
	c.Env = append(os.Environ(), "ORIEL_TESTRUN_DIR="+dir)
	for _, e := range cmd.Env {
		c.Env = append(c.Env, expand(e))
	}
	killGroup(c)
	c.WaitDelay = waitDelay
	pr, pw := io.Pipe()
	var rawBuf bytes.Buffer
	c.Stdout = io.MultiWriter(&rawBuf, pw) // copied by Wait, so WaitDelay bounds a child left holding it
	var stderr bytes.Buffer
	c.Stderr = &stderr
	if cmd.Stderr {
		c.Stderr = c.Stdout // the pipe's writer: one stream, in the order it was written
	}

	id := req.ID
	if id == "" {
		id = NewRunID()
	}
	run := &Run{ID: id, Trigger: req.Trigger, By: req.By, Change: req.Change, Mode: req.Mode.String(),
		Adapter: req.Adapter.Name(), Args: args, Start: clk.Now()}
	for _, it := range req.Items {
		run.Scope = append(run.Scope, it.Key())
	}
	if err := c.Start(); err != nil {
		stopTimeout()
		cancel()
		_ = os.RemoveAll(dir)
		return nil, err
	}
	x := &Exec{run: run, cancel: cancel, done: make(chan struct{})}
	var mu sync.Mutex
	send := func(e Event) {
		resolveLoc(req, cmd.Dir, &e)
		mu.Lock()
		run.Apply(e)
		mu.Unlock()
		if emit != nil {
			emit(e)
		}
	}
	go func() {
		defer close(x.done)
		defer func() { _ = os.RemoveAll(dir) }()
		parsed := make(chan error, 1)
		go func() {
			err := req.Adapter.Parse(pr, send)
			_, _ = io.Copy(io.Discard, pr)
			parsed <- err
		}()
		werr := c.Wait()
		if errors.Is(werr, exec.ErrWaitDelay) {
			werr = nil // it exited cleanly; a child kept its output open
		}
		_ = pw.Close()
		perr := <-parsed
		mu.Lock()
		run.Raw = rawBuf.String()
		run.Stderr = stderr.String()
		mu.Unlock()
		switch {
		case context.Cause(ctx) == errTimedOut || context.Cause(ctx) == context.DeadlineExceeded:
			run.finishUnfinished(ReasonTimeout, fmt.Sprintf("run timed out after %s", req.Timeout), send)
			run.Status = StatusTimedOut
		case ctx.Err() != nil:
			run.Status = StatusCanceled
		case perr != nil:
			x.err = perr
			run.Status = StatusError
		default:
			run.Status = run.overall(werr)
		}
		if cmd.CoverFile != "" && req.Mode == ModeCoverage {
			x.readCoverage(req, filepath.Join(dir, cmd.CoverFile))
		}
		run.End = clk.Now()
		stopTimeout()
		cancel()
	}()
	return x, nil
}

// writeFiles writes a command's files into dir, by their slash paths in it.
func writeFiles(dir string, files map[string][]byte) error {
	for name, b := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// readCoverage reads the run's coverage from the file at path, if its adapter reads coverage.
func (x *Exec) readCoverage(req Request, path string) {
	cv, ok := req.Adapter.(Coverer)
	if !ok {
		return
	}
	f, err := os.Open(path)
	if err != nil {
		return
	}
	x.run.Coverage, err = cv.Coverage(req.Workspace, f)
	_ = f.Close()
	if err != nil && x.err == nil {
		x.err = err
	}
}

// Cancel stops the run.
func (x *Exec) Cancel() { x.cancel() }

// Done is closed when the run has finished.
func (x *Exec) Done() <-chan struct{} { return x.done }

// Wait waits for the run to finish and returns it.
func (x *Exec) Wait() (*Run, error) {
	<-x.done
	return x.run, x.err
}

// resolveLoc makes a failure's relative location absolute: against its package's directory (PackageDirer), the
// run's, or the directory of the test it's for (Go prints names relative to the package).
func resolveLoc(req Request, dir string, e *Event) {
	if e.Failure == nil || e.Failure.Loc == nil || filepath.IsAbs(e.Failure.Loc.File) {
		return
	}
	f := filepath.FromSlash(e.Failure.Loc.File)
	if pd, ok := req.Adapter.(PackageDirer); ok {
		if d, ok := pd.PackageDir(req.Workspace, e.Package); ok {
			if p := filepath.Join(d, f); fileExists(p) {
				e.Failure.Loc.File = p
				return
			}
		}
	}
	if p := filepath.Join(dir, f); fileExists(p) {
		e.Failure.Loc.File = p
		return
	}
	for _, it := range req.Items {
		if it.Package != e.Package || it.File == "" {
			continue
		}
		d := it.File
		if it.Kind != KindPackage {
			d = filepath.Dir(d)
		}
		if p := filepath.Join(d, f); fileExists(p) {
			e.Failure.Loc.File = p
			return
		}
	}
}
