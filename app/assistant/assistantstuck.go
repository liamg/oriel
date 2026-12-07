package assistant

import (
	"fmt"
	"strings"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/sessionkit"
	"github.com/liamg/oriel/conversation"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/host/hostapi"
	"github.com/liamg/oriel/internal/clock"
	"github.com/liamg/oriel/plugin"
)

// Stuck agents: a session working stuckAfter with no file changed and no task done, or failing the same test
// stuckFails times running, is asked what's blocking it, and its answer is a remark. Not again for stuckAgain.

const (
	stuckAfter = 20 * time.Minute
	stuckFails = 3
	stuckAgain = time.Hour
)

const momentStuck momentKind = "stuck"

// stuckWatch is a session's progress, on the loop.
type stuckWatch struct {
	progress time.Time // when it last changed a file or finished a task, or started working
	flagged  time.Time
	failing  string // the test failing in its last run
	fails    int    // how many runs running it's failed
}

type stuck struct {
	of    map[core.SessionID]*stuckWatch
	timer clock.Timer
}

func (x *Assistant) stuckOf(id core.SessionID) *stuckWatch {
	if x.stuck.of == nil {
		x.stuck.of = map[core.SessionID]*stuckWatch{}
	}
	w := x.stuck.of[id]
	if w == nil {
		w = &stuckWatch{progress: x.h.Clock().Now()}
		x.stuck.of[id] = w
	}
	return w
}

// watchStuck follows an event's progress: edits and finished tasks are progress, a run failing the same test again
// counts towards stuck.
func (x *Assistant) watchStuck(ev core.Event) {
	now := x.h.Clock().Now()
	for _, se := range x.h.State().Sessions {
		if se.Status == core.StatusWorking && x.watcher.status[se.ID] != core.StatusWorking {
			x.stuckOf(se.ID).progress = now
		}
	}
	switch e := ev.(type) {
	case core.TranscriptAppended:
		plan := false
		for _, it := range e.Items {
			if it.Diff != nil {
				x.stuckOf(e.Session).progress = now
				plan = plan || x.planDocChanged(e.Session, it.Diff.Path)
			}
		}
		if plan {
			x.clashSoon(e.Session)
		}
	case core.TaskChanged:
		if e.Task.Status == core.TaskCompleted {
			x.stuckOf(e.Session).progress = now
		}
	case core.TestRunRecorded:
		w := x.stuckOf(e.Session)
		if e.Run.OK || e.Run.Ended.IsZero() {
			if e.Run.OK {
				w.failing, w.fails = "", 0
			}
			break
		}
		failing := e.Run.Command
		if len(e.Run.Failing) > 0 {
			failing = e.Run.Failing[0]
		}
		if failing == w.failing {
			w.fails++
		} else {
			w.failing, w.fails = failing, 1
		}
		if w.fails >= stuckFails {
			x.flagStuck(e.Session, fmt.Sprintf("%s has failed %d times running", failing, w.fails))
		}
	}
	x.stuckSoon()
}

// stuckSoon flags the sessions working with no progress for stuckAfter, and wakes when the next may be.
func (x *Assistant) stuckSoon() {
	if x.stuck.timer != nil {
		x.stuck.timer.Stop()
		x.stuck.timer = nil
	}
	if !x.remarking() {
		return
	}
	now := x.h.Clock().Now()
	var next time.Time
	for _, se := range x.h.State().Sessions {
		if se.Archived || se.Status != core.StatusWorking {
			continue
		}
		w := x.stuckOf(se.ID)
		due := w.progress.Add(stuckAfter)
		if again := w.flagged.Add(stuckAgain); again.After(due) {
			due = again
		}
		if !now.Before(due) {
			x.flagStuck(se.ID, fmt.Sprintf("working %s with no file changed and no task done", awayFor(now.Sub(w.progress))))
			continue
		}
		if next.IsZero() || due.Before(next) {
			next = due
		}
	}
	if !next.IsZero() {
		x.stuck.timer = x.h.Clock().AfterFunc(next.Sub(now), func() { x.h.Do(x.stuckSoon) })
	}
}

// flagStuck asks a stuck session what's blocking it, and makes its answer a remark.
func (x *Assistant) flagStuck(id core.SessionID, why string) {
	w := x.stuckOf(id)
	now := x.h.Clock().Now()
	if !x.remarking() || (!w.flagged.IsZero() && now.Sub(w.flagged) < stuckAgain) {
		return
	}
	w.flagged = now
	se, ok := x.h.State().Session(id)
	if !ok {
		return
	}
	name := kit.Label(se.Snapshot())
	plugin.Go(x.h, "asking "+name+" what blocks it", func() {
		answer := "it didn't say"
		if c, err := sessionkit.SessionCalls(x.h); err == nil {
			if out, err := c.Fork(x.work.Ctx(), hostapi.ForkReq{Session: id, Prompt: "Oriel's assistant, Ori, asks: you look stuck. What's blocking you? One or two sentences."}); err == nil {
				answer = strings.TrimSpace(out)
			}
		}
		x.h.Do(func() {
			x.add(moment{Kind: momentStuck, Session: string(id), Name: name, Text: fmt.Sprintf("%s looks stuck: %s. Asked, it says: %s", name, why, clipLine(answer, 300)),
				Notable: true, Key: string(id), Offers: []conversation.Item{{Title: "Open " + name, Session: string(id)}}})
		})
	})
}
