package registry

import (
	"slices"
	"strings"
)

// Busy is work a contributor has under way off the loop, whose end changes what's shown: a read, a diff, an answer
// on its way. What waits for the app to settle (a test before it clicks or looks) waits until none is.
type Busy struct {
	Name string
	Busy func() bool
	What func() []string // the parts under way, named for a test that never settles; optional
	// Waiting says the work under way is only waiting on the registry's clock (a debounce, a read due later), not
	// running: a test's wait moves its own clock on for it, and never while work runs. Nil when the work always runs.
	Waiting func() bool
	Source  string
}

func (Busy) ContributionKind() string   { return "busy" }
func (b Busy) ContributionName() string { return b.Name }

// BusyNow are the names of the work under way now, sorted.
func BusyNow(r Contributions) []string {
	var out []string
	for _, b := range ContributionsOf[Busy](r) {
		if b.Busy != nil && b.Busy() {
			name := b.Name
			if b.What != nil {
				if w := b.What(); len(w) > 0 {
					name += " (" + strings.Join(w, ", ") + ")"
				}
			}
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// RunningNow says some work under way is running, not only waiting on the clock (Busy.Waiting).
func RunningNow(r Contributions) bool {
	for _, b := range ContributionsOf[Busy](r) {
		if b.Busy != nil && b.Busy() && (b.Waiting == nil || !b.Waiting()) {
			return true
		}
	}
	return false
}
