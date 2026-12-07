package assistant

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui/widget"
)

// Petting: while the pointer is over the buddy its eyes follow it, and rubbing it (the pointer going back and forth
// over it) makes it laugh, a little differently each time; keep rubbing and it laughs harder.

const (
	rubWindow  = 900 * time.Millisecond // the turns that count toward a rub
	rubTurns   = 3                      // turns within rubWindow that make a rub
	rubStep    = 3                      // the least move that counts, in pixels
	followStep = 4                      // the head turns toward the pointer in steps of this many degrees
	laughMax   = 4 * time.Second
)

type rub struct {
	last  float32 // the pointer's x when the last move counted
	dir   int     // which way it last went: -1, 0 or 1
	turns []time.Time
}

// laugh is one laugh's own shape, picked at random as it starts.
type laugh struct {
	start, until time.Time
	bounce       float64       // the highest lift, in hundredths of its radius
	beat         time.Duration // one "ha"
	wobble       float64       // the head's sway, in degrees
	sway         float64       // the sway's speed, in beats
	talk         float64       // how wide the mouth opens, 1 to 4
	phase        float64       // where in its sway it starts
	hard         int           // how many rubs it's had
}

// feelPointer follows the pointer over the buddy, and starts or stokes a laugh when it's rubbed.
func (x *Assistant) feelPointer(res widget.FloaterResult, now time.Time) {
	b := &x.buddy
	if !res.Hovered || b.place.Dragging() {
		b.hover, b.rub = nil, rub{}
		return
	}
	p := res.Pointer
	b.hover = &p
	r := &b.rub
	if d := p.X - r.last; d >= rubStep || d <= -rubStep {
		dir := 1
		if d < 0 {
			dir = -1
		}
		if r.dir != 0 && dir != r.dir {
			r.turns = append(r.turns, now)
		}
		r.dir, r.last = dir, p.X
	}
	for len(r.turns) > 0 && now.Sub(r.turns[0]) > rubWindow {
		r.turns = r.turns[1:]
	}
	if len(r.turns) >= rubTurns && x.bool("assistant.personality") {
		r.turns = nil
		x.startLaugh(now)
	}
}

// startLaugh starts a laugh, or makes the one going on longer and harder.
func (x *Assistant) startLaugh(now time.Time) {
	l := &x.buddy.laugh
	if now.Before(l.until) {
		l.hard++
		l.bounce = min(l.bounce*1.25, 16)
		l.talk = min(l.talk+0.6, 4)
		l.until = l.until.Add(time.Duration(700+rand.IntN(500)) * time.Millisecond)
		if most := now.Add(laughMax); l.until.After(most) {
			l.until = most
		}
		return
	}
	*l = laugh{start: now, until: now.Add(time.Duration(1100+rand.IntN(900)) * time.Millisecond),
		bounce: 5 + 6*rand.Float64(), beat: time.Duration(150+rand.IntN(140)) * time.Millisecond,
		wobble: 3 + 8*rand.Float64(), sway: 2 + 3*rand.Float64(), talk: 1.5 + 2*rand.Float64(), phase: 2 * math.Pi * rand.Float64()}
}

// laughPose is the laugh's pose now: ^ ^ eyes, the head bobbing on each "ha" with its mouth open, swaying, hands up;
// it eases in and out.
func (x *Assistant) laughPose(p *orbPose, now time.Time) {
	l := x.buddy.laugh
	t := float64(now.Sub(l.start)) / float64(l.beat)
	left := float64(l.until.Sub(now)) / float64(l.beat)
	ease := min(1, t/1.5, left/2)
	ha := math.Abs(math.Sin(math.Pi * t))
	p.Happy = true
	p.Bounce = int8(l.bounce * ha * ease)
	p.Talk = uint8(math.Round(1 + (l.talk-1)*ha*ease))
	p.Yaw += int8(math.Round(l.wobble * ease * math.Sin(l.phase+2*math.Pi*t/l.sway)))
	p.Gesture, p.Phase = handsCheer, uint8(int(t*8)%16)
	if l.hard > 1 {
		p.Pitch -= int8(min(l.hard, 4) * 2) // doubled over
	}
}

// followPointer is where the head turns to look at the pointer over it, in steps; ok is false with none there.
func (x *Assistant) followPointer() (yaw, pitch float64, ok bool) {
	b := x.buddy
	if b.hover == nil {
		return 0, 0, false
	}
	c := render.Point{X: b.place.At.X + buddySize.X/2, Y: b.place.At.Y + buddySize.Y*.42}
	step := func(v, most float64) float64 {
		return math.Round(max(-most, min(most, v))/followStep) * followStep
	}
	yaw = step(float64(b.hover.X-c.X)/float64(buddySize.X/2)*maxYaw, maxYaw)
	pitch = step(float64(c.Y-b.hover.Y)/float64(buddySize.Y/2)*maxPitch, maxPitch)
	return yaw, pitch, true
}
