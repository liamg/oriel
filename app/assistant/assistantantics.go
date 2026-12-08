package assistant

import (
	"math"
	"math/rand/v2"
	"slices"
	"time"
)

// Antics: with personality on, now and then while it's left alone the buddy does something of its own: looks around,
// dances, stretches, nods off. Each play picks its own size, speed and side, so none is the same twice.

const (
	anticFirst  = 40 * time.Second  // the least wait before the first
	anticGap    = 45 * time.Second  // the least wait between two
	anticSpread = 100 * time.Second // the most added to either wait, at random
	anticFresh  = 6                 // how many of the last played aren't picked again
)

// knobs are one play's own: amp scales how big it is, speed how quick, side which way (-1 or 1), seed shifts its timing.
type knobs struct{ amp, speed, side, seed float64 }

type antic struct {
	name     string
	min, max time.Duration
	pose     func(p *orbPose, t float64, k knobs) // t runs from 0 to 1
}

type antics struct {
	on     bool // one is playing: anticList[i]
	i      int
	start  time.Time
	until  time.Time
	k      knobs
	next   time.Time
	recent []int
}

// anticPose plays an antic while the buddy's left alone, and schedules the next. free says it's left alone: still
// moving, nothing to look at, no pointer over it.
func (x *Assistant) anticPose(c anticClock, p *orbPose, free bool) {
	a := &x.buddy.antics
	now := c.Now()
	if !free || !x.bool("assistant.personality") {
		a.on, a.next = false, time.Time{}
		return
	}
	switch {
	case a.on && now.Before(a.until):
	case a.on:
		a.on, a.next = false, now.Add(anticGap+randDur(anticSpread))
	case a.next.IsZero():
		a.next = now.Add(anticFirst + randDur(anticSpread))
	case !now.Before(a.next):
		x.startAntic(now, -1)
	}
	if !a.on {
		c.WakeAt(a.next)
		return
	}
	an := anticList[a.i]
	an.pose(p, float64(now.Sub(a.start))/float64(a.until.Sub(a.start)), a.k)
	c.WakeAt(now.Add(anticFrame))
}

// anticNow is the name of the antic playing, "" for none.
func (x *Assistant) anticNow(now time.Time) string {
	if a := x.buddy.antics; a.on && now.Before(a.until) {
		return anticList[a.i].name
	}
	return ""
}

// anticFrame is how often a playing antic is drawn.
const anticFrame = 50 * time.Millisecond

type anticClock interface {
	Now() time.Time
	WakeAt(time.Time)
}

// startAntic starts antic i, or with i < 0 one at random that hasn't played lately.
func (x *Assistant) startAntic(now time.Time, i int) {
	a := &x.buddy.antics
	if i < 0 {
		var pick []int
		for j := range anticList {
			if !slices.Contains(a.recent, j) {
				pick = append(pick, j)
			}
		}
		i = pick[rand.IntN(len(pick))]
	}
	an := anticList[i]
	side := 1.0
	if rand.IntN(2) == 0 {
		side = -1
	}
	a.on, a.i, a.start, a.until = true, i, now, now.Add(an.min+randDur(an.max-an.min))
	a.k = knobs{amp: 0.75 + 0.5*rand.Float64(), speed: 0.8 + 0.4*rand.Float64(), side: side, seed: rand.Float64()}
	a.recent = append(a.recent, i)
	if len(a.recent) > anticFresh {
		a.recent = a.recent[1:]
	}
}

func randDur(d time.Duration) time.Duration {
	if d <= 0 {
		return 0
	}
	return time.Duration(rand.Int64N(int64(d)))
}

// The pose helpers. Units are the head's radius; hands rest at (∓1.42, -0.78) and stay within ±1.65 across and
// ±1.2 up and down, so they never leave the picture.

var (
	restL = [3]float64{-1.42, -0.78, 0.2}
	restR = [3]float64{1.42, -0.78, 0.2}
)

// env eases in over the first edge of t and out over the last.
func env(t, edge float64) float64 {
	return smooth(0, edge, t) * (1 - smooth(1-edge, 1, t))
}

func wave(t, n, phase float64) float64 { return math.Sin(2 * math.Pi * (n*t + phase)) }

func lerp3(a, b [3]float64, k float64) [3]float64 {
	return [3]float64{a[0] + (b[0]-a[0])*k, a[1] + (b[1]-a[1])*k, a[2] + (b[2]-a[2])*k}
}

// hands puts the hands at l and r, eased from rest by k.
func hands(p *orbPose, l, r [3]float64, k float64) {
	q := func(v [3]float64) [3]int8 {
		return [3]int8{int8(math.Round(max(-1.65, min(1.65, v[0])) * 50)), int8(math.Round(max(-1.2, min(1.2, v[1])) * 50)),
			int8(math.Round(max(-1.2, min(1.25, v[2])) * 50))}
	}
	p.Gesture = handsFree
	p.Hand = [2][3]int8{q(lerp3(restL, l, k)), q(lerp3(restR, r, k))}
}

// mirror swaps a hand's side.
func mirror(v [3]float64) [3]float64 { return [3]float64{-v[0], v[1], v[2]} }

// sided is l and r with side -1 swapping them across.
func sided(l, r [3]float64, side float64) ([3]float64, [3]float64) {
	if side < 0 {
		return mirror(r), mirror(l)
	}
	return l, r
}

func i8(v float64) int8    { return int8(math.Round(max(-127, min(127, v)))) }
func u8(v float64) uint8   { return uint8(math.Round(max(0, min(255, v)))) }
func open(v float64) uint8 { return u8(max(0, min(8, v))) }

// anticList is every antic.
var anticList = []antic{
	{"look around", 3 * time.Second, 5 * time.Second, func(p *orbPose, t float64, k knobs) {
		e := env(t, .15)
		look := math.Sin(2*math.Pi*t*k.speed*1.5+k.seed) * k.side
		p.Yaw, p.Pitch = i8(look*maxYaw*e), i8(float64(p.Pitch)+6*e*wave(t, .5, 0))
		if math.Abs(t-.5) < .04 {
			p.Open = 0
		}
	}},
	{"dance", 4 * time.Second, 6 * time.Second, func(p *orbPose, t float64, k knobs) {
		e, beats := env(t, .1), 8*k.speed
		b := math.Abs(math.Sin(math.Pi * beats * t))
		p.Happy = true
		p.Bounce = i8(14 * k.amp * b * e)
		p.Roll = i8(12 * k.amp * e * wave(t, beats/2, 0) * k.side)
		p.Sway = i8(10 * k.amp * e * wave(t, beats/2, 0) * k.side)
		up := wave(t, beats/2, 0)
		hands(p, [3]float64{-1.3, -0.2 + 0.7*up, 0.3}, [3]float64{1.3, -0.2 - 0.7*up, 0.3}, e)
	}},
	{"stretch", 3 * time.Second, 4500 * time.Millisecond, func(p *orbPose, t float64, k knobs) {
		e := env(t, .35)
		p.Open, p.Pitch, p.Bounce = open(8-8*e), i8(float64(p.Pitch)+8*e), i8(12*e*k.amp)
		p.Talk = u8(2 * e)
		hands(p, [3]float64{-1.2, 1.15, 0.1}, [3]float64{1.2, 1.15, 0.1}, e)
	}},
	{"yawn", 2500 * time.Millisecond, 3500 * time.Millisecond, func(p *orbPose, t float64, k knobs) {
		e := env(t, .3)
		p.Talk, p.Open, p.Pitch = u8(4*e), open(8-7*e), i8(float64(p.Pitch)+10*e)
		l, r := sided(restL, [3]float64{0.15, -0.5, 1.15}, k.side)
		hands(p, l, r, env(t, .25))
	}},
	{"wave", 2 * time.Second, 3 * time.Second, func(p *orbPose, t float64, k knobs) {
		e := env(t, .15)
		p.Happy, p.Yaw = true, i8(14*k.side*e)
		sw := 0.15 * wave(t, 4*k.speed, 0)
		l, r := sided(restL, [3]float64{1.35 + sw, 0.45 + sw/3, 0.3}, k.side)
		hands(p, l, r, e)
	}},
	{"nod off", 5 * time.Second, 7 * time.Second, func(p *orbPose, t float64, k knobs) {
		drop := smooth(0, .7, t) * (1 - smooth(.78, .84, t))
		p.Open, p.Pitch = open(8-8*drop), i8(float64(p.Pitch)-20*drop)
		p.Roll = i8(8 * drop * k.side)
		if jolt := env((t-.78)/.14, .3); t > .78 && t < .92 {
			p.Bounce, p.Open = i8(14*jolt), 8
		}
	}},
	{"peek at the page", 2500 * time.Millisecond, 4 * time.Second, func(p *orbPose, t float64, k knobs) {
		e := env(t, .2)
		p.Yaw, p.Pitch, p.Open = i8(-20*e*k.side), i8(-maxPitch*e), open(8-3*e)
	}},
	{"hop", 1800 * time.Millisecond, 2600 * time.Millisecond, func(p *orbPose, t float64, k knobs) {
		h := math.Abs(math.Sin(math.Pi * 3 * t))
		p.Bounce, p.Happy = i8(14*k.amp*h), true
		hands(p, [3]float64{-1.45, -0.2, 0.2}, [3]float64{1.45, -0.2, 0.2}, h)
	}},
	{"juggle", 3 * time.Second, 4500 * time.Millisecond, func(p *orbPose, t float64, k knobs) {
		e, n := env(t, .12), 6*k.speed
		a := wave(t, n, 0)
		p.Pitch = i8(float64(p.Pitch) + 8*e)
		hands(p, [3]float64{-0.9, -0.5 + 0.55*a, 0.9}, [3]float64{0.9, -0.5 - 0.55*a, 0.9}, e)
	}},
	{"drum its fingers", 2 * time.Second, 3 * time.Second, func(p *orbPose, t float64, k knobs) {
		e := env(t, .15)
		p.Gesture, p.Point, p.Phase = handsTap, handAngle(-90+30*k.side), uint8(int(t*40*k.speed)%16)
		p.Pitch, p.Yaw = i8(-10*e), i8(10*k.side*e)
	}},
	{"hum", 3 * time.Second, 5 * time.Second, func(p *orbPose, t float64, k knobs) {
		e := env(t, .2)
		p.Open, p.Talk = open(8-5*e), u8(e*(1+wave(t, 3*k.speed, 0))/2*2)
		p.Roll = i8(10 * e * wave(t, 1.5*k.speed, k.seed))
		p.Sway = i8(5 * e * wave(t, 1.5*k.speed, k.seed))
	}},
	{"shrug", 1500 * time.Millisecond, 2200 * time.Millisecond, func(p *orbPose, t float64, k knobs) {
		e := env(t, .3)
		p.Roll, p.Mood, p.Pitch = i8(10*e*k.side), -1, i8(float64(p.Pitch)+4*e)
		hands(p, [3]float64{-1.6, -0.05, 0.3}, [3]float64{1.6, -0.05, 0.3}, e)
	}},
	{"clap", 2 * time.Second, 3 * time.Second, func(p *orbPose, t float64, k knobs) {
		e := env(t, .2)
		gap := 0.15 + 0.35*math.Abs(wave(t, 3*k.speed, 0))
		p.Happy = true
		hands(p, [3]float64{-gap, -0.7, 1.1}, [3]float64{gap, -0.7, 1.1}, e)
	}},
	{"think", 3 * time.Second, 4500 * time.Millisecond, func(p *orbPose, t float64, k knobs) {
		e := env(t, .2)
		p.Yaw, p.Pitch, p.Open = i8(16*e*k.side), i8(15*e), open(8-2*e)
		tap := 0.04 * math.Max(0, wave(t, 4, 0))
		l, r := sided(restL, [3]float64{0.3, -0.8 + tap, 1.05}, k.side)
		hands(p, l, r, e)
	}},
	{"sneeze", 2500 * time.Millisecond, 3200 * time.Millisecond, func(p *orbPose, t float64, k knobs) {
		build := smooth(0, .6, t) * (1 - smooth(.6, .64, t))
		snap := env((t-.62)/.2, .2)
		if t < .62 || t > .82 {
			snap = 0
		}
		after := smooth(.62, .7, t) * (1 - smooth(.85, 1, t))
		p.Pitch = i8(float64(p.Pitch) + 18*build - 16*snap)
		p.Open, p.Talk = open(8-6*build-8*snap), u8(3*build+2*snap)
		p.Bounce = i8(-8 * snap)
		p.Yaw = i8(6 * after * k.side)
		hands(p, [3]float64{-1.3, -0.6 + 0.4*build, 0.3}, [3]float64{1.3, -0.6 + 0.4*build, 0.3}, build+snap)
	}},
	{"shiver", 1500 * time.Millisecond, 2200 * time.Millisecond, func(p *orbPose, t float64, k knobs) {
		e := env(t, .15)
		p.Yaw, p.Sway = i8(5*e*wave(t, 14, 0)), i8(3*e*wave(t, 14, .25))
		p.Open, p.Mood = open(8-2*e), -1
		hands(p, [3]float64{-1.15, -0.65, 0.4}, [3]float64{1.15, -0.65, 0.4}, e)
	}},
	{"air guitar", 3 * time.Second, 4500 * time.Millisecond, func(p *orbPose, t float64, k knobs) {
		e := env(t, .15)
		strum := 0.18 * wave(t, 10*k.speed, 0)
		p.Happy = true
		p.Pitch = i8(-8 * e * math.Abs(wave(t, 2*k.speed, 0)))
		p.Roll = i8(10 * e * k.side)
		l, r := sided([3]float64{-1.45, -0.15, 0.4}, [3]float64{0.8, -0.85 + strum, 0.9}, k.side)
		hands(p, l, r, e)
	}},
	{"peekaboo", 2500 * time.Millisecond, 3500 * time.Millisecond, func(p *orbPose, t float64, k knobs) {
		cover := smooth(0, .25, t) * (1 - smooth(.6, .7, t))
		spread := smooth(.6, .7, t) * (1 - smooth(.85, 1, t))
		p.Happy = t > .6
		p.Bounce = i8(10 * spread)
		l, r := lerp3(restL, [3]float64{-0.3, 0.05, 1.12}, cover), lerp3(restR, [3]float64{0.3, 0.05, 1.12}, cover)
		l, r = lerp3(l, [3]float64{-1.5, 0.4, 0.3}, spread), lerp3(r, [3]float64{1.5, 0.4, 0.3}, spread)
		hands(p, l, r, 1)
	}},
	{"hiccup", 2 * time.Second, 3 * time.Second, func(p *orbPose, t float64, k knobs) {
		var j float64
		for _, at := range []float64{.15 + .1*k.seed, .5, .8 - .05*k.seed} {
			j = max(j, math.Max(0, 1-math.Abs(t-at)/.05))
		}
		p.Bounce, p.Open, p.Talk = i8(12*j), open(8+j), u8(1.5*j)
		hands(p, [3]float64{-1.42, -0.78 + 0.3*j, 0.2}, [3]float64{1.42, -0.78 + 0.3*j, 0.2}, 1)
	}},
	{"head bob", 3 * time.Second, 5 * time.Second, func(p *orbPose, t float64, k knobs) {
		e, beats := env(t, .15), 6*k.speed
		p.Happy = true
		p.Pitch = i8(float64(p.Pitch) - 10*e*math.Abs(wave(t, beats/2, 0)))
		p.Gesture, p.Point, p.Phase = handsTap, handAngle(-90+30*k.side), uint8(int(t*beats*8)%16)
	}},
	{"wink", 1200 * time.Millisecond, 1800 * time.Millisecond, func(p *orbPose, t float64, k knobs) {
		e := env(t, .25)
		p.Yaw, p.Roll, p.Mood = i8(12*e*k.side), i8(6*e*k.side), 1
		if t > .3 && t < .7 {
			p.Wink = i8(k.side)
		}
	}},
	{"dizzy", 2500 * time.Millisecond, 3500 * time.Millisecond, func(p *orbPose, t float64, k knobs) {
		e := env(t, .2)
		a := 2 * math.Pi * 2 * k.speed * t * k.side
		p.Roll, p.Sway = i8(10*e*math.Sin(a)), i8(8*e*math.Sin(a))
		p.Yaw, p.Pitch = i8(10*e*math.Cos(a)), i8(float64(p.Pitch)+6*e*math.Sin(a))
		p.Open = open(8 - 4*e)
	}},
	{"point at something", 2 * time.Second, 3 * time.Second, func(p *orbPose, t float64, k knobs) {
		e := env(t, .2)
		ang := (20 + 40*k.seed) * k.side
		if k.side < 0 {
			ang = 180 + ang
		}
		p.Gesture, p.Point = handsPoint, handAngle(ang)
		p.Yaw, p.Pitch = i8(maxYaw*e*math.Cos(ang*math.Pi/180)), i8(10*e)
		p.Open = open(8 + e)
	}},
}
