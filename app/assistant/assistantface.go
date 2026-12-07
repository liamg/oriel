package assistant

import "time"

// face is where Ori's face looks and how it feels, eased toward by the drawing.
type face struct {
	look      string    // the session the latest moment came from; lookToast for a notification; "" for up and right
	lookUntil time.Time // when it eases back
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
	if looking := now.Before(x.face.lookUntil); looking && (x.face.notable && !m.Notable || m.Session == "" && x.face.look != lookToast && x.face.look != "") {
		return // something less, or nowhere in particular, doesn't take its eye
	}
	place := m.Session
	if place == "" && m.Kind == momentNotified {
		place = lookToast
	}
	x.face.look, x.face.lookUntil, x.face.notable = place, now.Add(lookFor), m.Notable
	if m.Kind == momentMerged || m.Kind == momentPlanDone {
		x.face.happy = now.Add(happyFor)
	}
}
