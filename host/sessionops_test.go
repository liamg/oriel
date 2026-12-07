package host

import (
	"context"
	"errors"
	"testing"

	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/host/hostapi"
	"github.com/liamg/oriel/internal/waitfor"
)

// Ending a session waits for the work on its worktrees under way, and refuses work asked for after.
func TestEndWaitsForWorkAndRefusesMore(t *testing.T) {
	var o sessionOps
	release, err := o.hold("s1")
	if err != nil {
		t.Fatal(err)
	}
	ended := make(chan func(), 1)
	go func() { ended <- o.end("s1") }()
	waitfor.Poll(t, "s1 ending", func() bool {
		o.mu.Lock()
		defer o.mu.Unlock()
		return o.ending["s1"]
	})
	select {
	case <-ended:
		t.Fatal("the end didn't wait for the work under way")
	default:
	}
	if _, err := o.hold("s1"); !errors.Is(err, hostapi.ErrEnding) {
		t.Errorf("hold while ending = %v, want ErrEnding", err)
	}
	other, err := o.hold("s2")
	if err != nil {
		t.Fatalf("another session's work: %v", err)
	}
	other()
	release()
	done := waitfor.Recv(t, "the end", ended)
	done()
	again, err := o.hold("s1")
	if err != nil {
		t.Fatalf("hold after the end: %v", err)
	}
	again()
}

// Starting the next PR as a session is deleted is refused, not run against a worktree being removed.
func TestNextPRRefusedWhileTheSessionEnds(t *testing.T) {
	r := newRig(t)
	id := r.start(core.SessionSpec{Kind: core.KindWork, Name: "rounding", Repos: []core.RepoID{core.RepoID(r.repo.Dir)}})
	p := r.session(id).Projects[0]
	done := r.w.ops.end(id)
	defer done()
	err := r.w.NextPR(context.Background(), hostapi.NextPRReq{Session: id, Project: p.Name})
	if !errors.Is(err, hostapi.ErrEnding) {
		t.Errorf("NextPR = %v, want ErrEnding", err)
	}
}
