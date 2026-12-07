package host

import (
	"fmt"
	"sync"

	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/host/hostapi"
)

// sessionOps keeps work on a session's worktrees and the session's end apart: work holds the session while it runs;
// an end waits for what holds it, and refuses new work until it's done.
type sessionOps struct {
	mu     sync.Mutex
	cond   *sync.Cond
	held   map[core.SessionID]int
	ending map[core.SessionID]bool
}

func (o *sessionOps) init() {
	if o.cond == nil {
		o.cond = sync.NewCond(&o.mu)
		o.held = map[core.SessionID]int{}
		o.ending = map[core.SessionID]bool{}
	}
}

// hold keeps session id from ending until release; hostapi.ErrEnding while it's ending.
func (o *sessionOps) hold(id core.SessionID) (release func(), err error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.init()
	if o.ending[id] {
		return nil, fmt.Errorf("%w: %s", hostapi.ErrEnding, id)
	}
	o.held[id]++
	return func() {
		o.mu.Lock()
		defer o.mu.Unlock()
		if o.held[id]--; o.held[id] == 0 {
			delete(o.held, id)
			o.cond.Broadcast()
		}
	}, nil
}

// end waits for what holds session id, then refuses new holds until done.
func (o *sessionOps) end(id core.SessionID) (done func()) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.init()
	o.ending[id] = true
	for o.held[id] > 0 {
		o.cond.Wait()
	}
	return func() {
		o.mu.Lock()
		defer o.mu.Unlock()
		delete(o.ending, id)
	}
}

// holding runs fn while session id is held.
func holding[T any](w *Host, id core.SessionID, fn func() (T, error)) (T, error) {
	release, err := w.ops.hold(id)
	if err != nil {
		var zero T
		return zero, err
	}
	defer release()
	return fn()
}

// holdingErr is holding for fn with only an error.
func holdingErr(w *Host, id core.SessionID, fn func() error) error {
	_, err := holding(w, id, func() (struct{}, error) { return struct{}{}, fn() })
	return err
}
