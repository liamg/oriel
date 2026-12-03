package work_test

import (
	"testing"

	"github.com/liamg/oriel/app/kit/work"
)

// One ask at a time; a refresh while one is out makes it go again, once; a plain ask while one is out doesn't.
func TestRefetch(t *testing.T) {
	var r work.Refetch
	done, started := r.Begin(false)
	if !started || r.Busy() == nil {
		t.Fatal("the first ask didn't start")
	}
	if d, s := r.Begin(false); s || d != done {
		t.Error("a second ask started while one was out")
	}
	r.Begin(true)
	r.Begin(true)
	if !r.Answered(true) || r.Busy() == nil {
		t.Error("a refresh while an ask was out didn't make it go again")
	}
	if r.Answered(true) {
		t.Error("two refreshes while an ask was out made it go again twice")
	}
	if r.Busy() != nil {
		t.Error("still busy once it answered")
	}
	if _, s := r.Begin(false); !s {
		t.Error("no ask started after the last ended")
	}
}

// A refresh is never lost: one that comes before the ask under way has answered makes it go again, and one after
// starts an ask of its own.
func TestRefetchKeepsEveryRefresh(t *testing.T) {
	var r work.Refetch
	r.Begin(false)
	if r.Answered(true) {
		t.Fatal("an ask with no refresh went again")
	}
	if _, s := r.Begin(true); !s {
		t.Error("a refresh as the ask had answered started nothing")
	}
	r.Begin(true)
	if r.Answered(false) {
		t.Error("a failed ask went again")
	}
	r.Begin(false)
	if r.Answered(true) {
		t.Error("a refresh the failed ask had left made the next one go again")
	}
}
