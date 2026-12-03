package registry_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
)

// A timeline groups a run of one person's pushes, with nothing between, into one push of all their commits; another
// person's push, or anything else, starts a new run. A head's checks are told once, as they last finished.
func TestGroupPREvents(t *testing.T) {
	push := func(who, sha string) registry.PREvent {
		return registry.PREvent{Kind: registry.PREventPush, Who: who, Ref: sha}
	}
	ci := func(sha, state string) registry.PREvent {
		return registry.PREvent{Kind: registry.PREventCI, Ref: sha, State: state}
	}
	got := registry.GroupPREvents([]registry.PREvent{
		{Kind: registry.PREventOpened, Who: "liam"},
		push("liam", "a"), push("liam", "b"), push("liam", "c"),
		ci("c", "failed"), ci("c", "ok"),
		{Kind: registry.PREventReview, Who: "priya", State: "changes"},
		push("bob", "d"), push("liam", "e"),
	})
	want := []registry.PREvent{
		{Kind: registry.PREventOpened, Who: "liam"},
		{Kind: registry.PREventPush, Who: "liam", Ref: "c", Count: 3},
		ci("c", "ok"),
		{Kind: registry.PREventReview, Who: "priya", State: "changes"},
		push("bob", "d"), push("liam", "e"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("grouped:\n%+v\nwant:\n%+v", got, want)
	}
}

// A host with no Timeline of its own gives what its Lookup knows: opened, its events, its head's checks once none is
// running, and its merge.
func TestPRTimelineFromLookup(t *testing.T) {
	at := func(m int) time.Time { return time.Date(2026, 11, 2, 10, m, 0, 0, time.UTC) }
	h := registry.HostSite{CodeHost: registry.CodeHost{Name: "lab", Lookup: func(context.Context, registry.Site, string) (registry.ReviewDetail, error) {
		return registry.ReviewDetail{Request: registry.ReviewRequest{Author: "mkhan", Opened: at(0), Updated: at(9)}, Base: "main", Commit: "abc",
			State:  core.PRMerged,
			Checks: []registry.Check{{Name: "test", State: registry.CheckFailed, Completed: at(5)}, {Name: "lint", State: registry.CheckOK, Completed: at(4)}},
			Events: []registry.PREvent{{Kind: registry.PREventPush, Who: "mkhan", At: at(1)}, {Kind: registry.PREventPush, Who: "mkhan", At: at(2)}}}, nil
	}}}
	got, err := registry.PRTimeline(context.Background(), h, "https://lab/x/1")
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, e := range got {
		kinds = append(kinds, e.Kind)
	}
	if want := []string{"opened", "push", "ci", "merged"}; !reflect.DeepEqual(kinds, want) {
		t.Fatalf("kinds %v, want %v: %+v", kinds, want, got)
	}
	if got[1].Count != 2 || got[2].State != "failed" || got[2].Count != 1 || !got[2].At.Equal(at(5)) || got[3].Text != "main" {
		t.Errorf("the events: %+v", got)
	}
}
