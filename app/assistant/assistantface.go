package assistant

import (
	"slices"
	"time"

	"github.com/liamg/oriel/core"
)

// face is where Ori's face looks and how it feels, eased toward by the drawing.
type face struct {
	look      string    // the session the latest moment came from; lookToast for a notification; "" for up and right
	lookUntil time.Time // when it eases back
	lookAt    time.Time // when it turned there
	lookWhy   momentKind
	notable   bool      // what it's looking at is notable
	happy     time.Time // until when its eyes are ^ ^
}

// lookToast is where notifications show, as a place to look.
const lookToast = "toast"

const (
	lookFor  = 2 * time.Second
	happyFor = 1500 * time.Millisecond
)

// react turns the face toward a moment, and cheers a merge or a finished plan.
func (x *Assistant) react(m moment) {
	now := x.h.Clock().Now()
	if m.Kind == momentYouSaid {
		return
	}
	if m.Kind == momentMerged || m.Kind == momentPlanDone {
		x.face.happy = now.Add(happyFor)
	}
	if looking := x.looking(now); looking && (x.face.notable && !m.Notable || m.Session == "" && x.face.look != lookToast && x.face.look != "") {
		return // something less, or nowhere in particular, doesn't take its eye
	}
	place := m.Session
	if place == "" && m.Kind == momentNotified {
		place = lookToast
	}
	if place == "" {
		return // nowhere to turn to
	}
	if now.Equal(x.face.lookAt) && m.Notable == x.face.notable && x.lookOrder(x.face.look) <= x.lookOrder(place) {
		return // moments at the same instant land in any order: the leftmost place keeps its eye
	}
	x.face.look, x.face.lookUntil, x.face.notable, x.face.lookAt, x.face.lookWhy = place, now.Add(lookFor), m.Notable, now, m.Kind
}

// lookOrder is where a place to look comes, left to right: the tabs in order, then the toasts, then nowhere.
func (x *Assistant) lookOrder(place string) int {
	tabs := x.h.State().Tabs
	if i := slices.Index(tabs, core.SessionID(place)); i >= 0 {
		return i
	}
	if place == lookToast {
		return len(tabs)
	}
	return len(tabs) + 1
}

// lookedPast says what took its eye is over: a session it turned to for needing you no longer does.
// looking says the face is turned to where the last moment was: for lookFor, or, at a session that needs you, for as
// long as it does.
func (x *Assistant) looking(now time.Time) bool {
	if x.lookedPast() {
		return false
	}
	return now.Before(x.face.lookUntil) || x.face.lookWhy == momentNeedsYou && x.face.look != ""
}

func (x *Assistant) lookedPast() bool {
	if x.face.lookWhy != momentNeedsYou {
		return false
	}
	se, ok := x.h.State().Session(core.SessionID(x.face.look))
	return !ok || !needsYou(se.Snapshot().Status)
}
