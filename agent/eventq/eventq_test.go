package eventq

import (
	"testing"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/internal/isolate"
	"github.com/liamg/oriel/internal/waitfor"
)

// Pushing never waits on a reader, and what was pushed comes out in order before the channel closes.
func TestQueue(t *testing.T) {
	isolate.Test(t)
	q := New()
	done := make(chan struct{})
	go func() {
		for i := range 1000 {
			q.Push(agent.Ready{ID: string(rune('a' + i%26))})
		}
		q.Close()
		close(done)
	}()
	waitfor.Recv(t, "the pushes, with no reader", done)
	n := 0
	for ev := range q.Out() {
		if ev.(agent.Ready).ID != string(rune('a'+n%26)) {
			t.Fatalf("event %d out of order: %+v", n, ev)
		}
		n++
	}
	if n != 1000 {
		t.Errorf("%d events came out, want 1000", n)
	}
	q.Push(agent.Ready{})
}
