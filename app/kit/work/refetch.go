package work

// Refetch is a list asked for off the loop, one ask at a time. A refresh asked for while an ask is under way makes that
// ask go once more as it answers: it may have started before what the refresh is for. Its methods are called with
// the owner's lock held.
type Refetch struct {
	busy  chan struct{}
	again bool
}

// Busy is the ask under way, closed when it answers; nil when there's none.
func (r *Refetch) Busy() <-chan struct{} {
	if r.busy == nil {
		return nil
	}
	return r.busy
}

// Begin starts an ask, answering the channel to close when it's done and true; with one under way it answers that one
// and false, and a refresh marks it to go again.
func (r *Refetch) Begin(refresh bool) (chan struct{}, bool) {
	if r.busy != nil {
		r.again = r.again || refresh
		return r.busy, false
	}
	r.busy = make(chan struct{})
	return r.busy, true
}

// Answered is the ask under way answering, ok if its answer is good: it says to go once more, for a refresh asked for
// while it was out, else ends the ask, so a refresh after it starts one of its own. Its owner takes the answer under
// the same hold of its lock, then closes the channel Begin gave.
func (r *Refetch) Answered(ok bool) (again bool) {
	again, r.again = r.again && ok, false
	if !again {
		r.busy = nil
	}
	return again
}
