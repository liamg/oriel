package work

import (
	"sync"
	"testing"

	"github.com/liamg/oriel/internal/waitfor"
)

// Busy can be waited on while more is added, which a sync.WaitGroup panics at.
func TestBusyWaitsWhileMoreIsAdded(t *testing.T) {
	var b Busy
	stop := make(chan struct{})
	var adders sync.WaitGroup
	adders.Add(1)
	go func() {
		defer adders.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			b.Add(1)
			go b.Done()
		}
	}()
	for range 1000 {
		b.Wait()
	}
	close(stop)
	adders.Wait()
	done := make(chan struct{})
	go func() { b.Wait(); close(done) }()
	waitfor.Recv(t, "Wait to return with nothing running", done)
}
