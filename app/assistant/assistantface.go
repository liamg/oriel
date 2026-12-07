package assistant

import "time"

// face is where Ori's face looks and how it feels, eased toward by the drawing.
type face struct {
	look      string    // the session the latest moment came from; "" for the default, up and right
	lookUntil time.Time // when it eases back
	happy     time.Time // until when its eyes are ^ ^
}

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
	x.face.look, x.face.lookUntil = m.Session, now.Add(lookFor)
	if m.Kind == momentMerged || m.Kind == momentPlanDone {
		x.face.happy = now.Add(happyFor)
	}
}

// noteworthy is a notable moment, for a remark.
func (x *Assistant) noteworthy(m moment) {}
