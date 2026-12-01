package uireg_test

import (
	"testing"

	"github.com/liamg/oriel/registry/uireg"
)

// The queue gathers every source's items, by source, each keyed by its source; a source that panics gives none, and
// a disposed one goes.
func TestNeedsItems(t *testing.T) {
	r := uireg.New()
	bus := r.Contribute(uireg.NeedsSource{Name: "bus", Items: func() []uireg.NeedsItem {
		return []uireg.NeedsItem{{ID: "q1", Type: "question"}, {ID: "r1", Type: "review-request"}}
	}})
	r.Contribute(uireg.NeedsSource{Name: "asks", Items: func() []uireg.NeedsItem { return []uireg.NeedsItem{{ID: "p1"}} }})
	r.Contribute(uireg.NeedsSource{Name: "boom", Items: func() []uireg.NeedsItem { panic("boom") }})
	var keys []string
	for _, c := range uireg.NeedsItems(r) {
		keys = append(keys, c.Key())
	}
	if want := []string{"asks/p1", "bus/q1", "bus/r1"}; !equal(keys, want) {
		t.Errorf("items %v, want %v", keys, want)
	}
	bus.Dispose()
	if cs := uireg.NeedsItems(r); len(cs) != 1 || cs[0].Key() != "asks/p1" {
		t.Errorf("after the bus went: %+v", cs)
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
