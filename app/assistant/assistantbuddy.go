package assistant

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// The desk buddy: the Orb with its hands, floating in a corner of the main window, always shown. It turns toward
// what happens, goes amber while something needs you, cheers a merge, and counts what came in. Click it to open Ori's
// window; drag it anywhere.

var buddySize = render.Point{X: 96, Y: 72}

const (
	buddyEase    = 160 * time.Millisecond // how quickly the head turns toward where it looks
	waveFor      = 1200 * time.Millisecond
	buddyFadeOn  = .3 // faded this much while the pointer is over it, still enough to see its eyes follow
	maxYaw       = 34
	maxPitch     = 22
	handTilt     = 50                     // degrees a pointing hand goes above or below level at most
	buddyGesture = 900 * time.Millisecond // one cycle of a gesture's 16 phases
	driftCycle   = 8 * time.Second        // one round of the head's slow drift at rest
	buddyDrift   = 250 * time.Millisecond // how often the head's slow drift at rest is drawn
	buddyFoot    = 40                     // its default spot's height above the main area's foot
)

// buddy is the buddy's own state, on the loop.
type buddy struct {
	place      widget.FloaterState
	saved      widget.FloaterSpot
	id         ui.ID         // its box, which bubbles float beside
	respot     bool          // the spot loaded is kept from its nearest corner once the window's size is known
	yaw, pitch float64       // where the head is turned now, eased toward the target
	eased      time.Time     // when they were last eased
	focused    bool          // the window had focus last frame
	tracked    bool          // focused has been read
	wave       time.Time     // until when it waves
	pet        time.Time     // until when it's squished and ^ ^
	hover      *render.Point // the pointer over it last frame
	rub        rub
	laugh      laugh
	antics     antics
}

func (x *Assistant) buddyFile() string {
	if x.StateDir == "" {
		return ""
	}
	return filepath.Join(x.StateDir, "assistant-buddy.json")
}

func (x *Assistant) loadBuddy() {
	if f := x.buddyFile(); f != "" {
		var spot widget.FloaterSpot
		if b, err := os.ReadFile(f); err == nil && json.Unmarshal(b, &spot) == nil {
			x.buddy.place.Spot, x.buddy.saved, x.buddy.respot = &spot, spot, true
		}
	}
}

// trackFocus notes the window coming to the front and going behind: coming back, Ori waves, and what was held for
// it may go.
func (x *Assistant) trackFocus(c *ui.Ctx) {
	f := c.WindowFocused()
	if f == x.buddy.focused && x.buddy.tracked {
		return
	}
	if f && x.buddy.tracked && x.bool("assistant.personality") {
		x.buddy.wave = c.Now().Add(waveFor)
	}
	if !f && x.buddy.tracked {
		x.left(c.Now())
	}
	x.buddy.focused, x.buddy.tracked = f, true
	if f {
		x.h.Do(func() {
			x.briefSoon()
			x.retroSoon()
			x.remarkSoon()
		})
	}
}

// buddyView is the desk buddy, while assistant.buddy is on.
func (x *Assistant) buddyView(c *ui.Ctx) {
	if !x.bool("assistant.buddy") {
		return
	}
	main, ok := widget.AreaRect(c, widget.AreaMain)
	if !ok && x.buddy.place.Spot == nil {
		return // its default spot comes from the main area, laid out from the next frame
	}
	if s := x.buddy.place.Spot; x.buddy.respot && s != nil {
		spot := widget.SpotAt(s.In(buddySize, c.Size()), buddySize, c.Size())
		x.buddy.place.Spot, x.buddy.respot = &spot, false
	}
	// Its default spot sits above the strip at the main area's foot, where a drawer's ticker shrinks to.
	def := render.Point{X: main.Max.X - buddySize.X - 10, Y: main.Max.Y - buddySize.Y - buddyFoot}
	pose := x.buddyPose(c)
	pose.Halo = x.buddy.hover != nil
	img := orbs(c).get(pose)
	tip := "Ori"
	if k := kit.BoundKey(x.h, "assistant.toggle", nil); k != "" {
		tip += "  " + k
	}
	res := widget.Floater(c, "ori-buddy", &x.buddy.place, widget.FloaterOpts{Size: buddySize, Default: def, FadeOver: buddyFadeOn,
		Label: "Ori", Help: assistantHelp + "#buddy", Tooltip: tip, Area: widget.AreaDesk, NoHover: true}, func(c *ui.Ctx) {
		moon := !x.quietUntil().IsZero()
		amber := x.urgentHeld()
		th := c.Theme()
		c.Paint("orb", ui.Flex(1), ui.Flex(1), func(f render.Frame, r render.Rect) {
			f.Image(img, r.Min)
			if moon {
				drawMoon(f, render.XYWH(r.Min.X+14, r.Min.Y+6, 12, 12), th.C(tOriEye), th.C(tOriAlert), amber)
			}
		})
	})
	switch {
	case res.Clicked && x.talk.on:
		x.endTalk(true)
	case res.Clicked && res.Mods&widget.PrimaryMod() != 0:
		x.talk.want, x.talk.thread = true, true
	case res.Clicked:
		x.buddyClicked()
	}
	x.buddy.id = res.ID
	x.feelPointer(res, c.Now())
	if res.Held && x.bool("assistant.personality") {
		x.buddy.pet = c.Now().Add(happyFor)
	}
	if res.Dropped && x.buddy.place.Spot != nil && *x.buddy.place.Spot != x.buddy.saved {
		x.buddy.saved = *x.buddy.place.Spot
		if f := x.buddyFile(); f != "" {
			b, _ := json.Marshal(x.buddy.saved)
			x.places.Write(f, b)
		}
	}
	quiet := !x.quietUntil().IsZero()
	menu := []widget.MenuItem{{Label: "Tell me a thought", Disabled: x.muse.asking}, {Label: "Quiet for an hour", Checkable: true, Checked: quiet}, {Label: "Hide Ori"}}
	switch widget.ContextMenu(c, "ori-menu", res.ID, menu).Chosen {
	case 0:
		x.museNow(c.Now(), c.LastUsed())
	case 1:
		if quiet {
			x.setQuiet(time.Time{})
		} else {
			x.setQuiet(c.Now().Add(time.Hour))
		}
	case 2:
		x.setOption("assistant.buddy", false)
	}
}

func (x *Assistant) setOption(name string, v any) {
	if err := x.h.Options().Set(name, registry.LayerUser, registry.At{}, v); err != nil {
		x.report(err)
	}
}

// buddyPose is the pose for this frame, eased toward where the moments say to look.
func (x *Assistant) buddyPose(c *ui.Ctx) orbPose {
	now := c.Now()
	moving := !c.Still() && c.WindowFocused() && c.WindowVisible()
	personality := x.bool("assistant.personality")
	alert := x.needsYou()
	x.justBlocked(now) // notes when each session came to need you, as it happens
	happy := now.Before(x.face.happy) || now.Before(x.buddy.pet)
	yaw, pitch, point, looking := x.lookTarget(c, now)
	if y, p, ok := x.followPointer(); ok {
		yaw, pitch, looking = y, p, false
	}
	if !looking && moving {
		t := float64(now.UnixMilli()%driftCycle.Milliseconds()) / float64(driftCycle.Milliseconds()) * 2 * math.Pi
		yaw += 5 * math.Sin(t)
		pitch += 2 * math.Sin(t*2)
	}
	if moving && !x.buddy.eased.IsZero() {
		k := 1 - math.Exp(-float64(now.Sub(x.buddy.eased))/float64(buddyEase))
		x.buddy.yaw += (yaw - x.buddy.yaw) * k
		x.buddy.pitch += (pitch - x.buddy.pitch) * k
	} else if x.buddy.eased.IsZero() || c.Still() {
		x.buddy.yaw, x.buddy.pitch = yaw, pitch
	}
	x.buddy.eased = now
	p := orbPose{W: int(math.Ceil(float64(buddySize.X * c.Scale()))), H: int(math.Ceil(float64(buddySize.Y * c.Scale()))), Hands: true,
		Yaw: int8(math.Round(x.buddy.yaw)), Pitch: int8(math.Round(x.buddy.pitch)), Open: 8, Alert: alert, Happy: happy, Spec: true,
		Palette: oriPalette(c)}
	if blink, next := OriBlink(now); moving {
		if blink {
			p.Open = 0
		}
		c.WakeAt(next)
	}
	phase := uint8(now.UnixMilli() % buddyGesture.Milliseconds() * 16 / buddyGesture.Milliseconds())
	laughing := now.Before(x.buddy.laugh.until)
	switch {
	case laughing:
	case happy && personality || now.Before(x.face.happy):
		p.Gesture, p.Phase = handsCheer, phase
		p.Bounce = int8(8 * math.Abs(math.Sin(float64(phase)/16*2*math.Pi)))
	case looking && now.Before(x.face.lookUntil): // a glance; the head keeps looking after, the hands rest
		p.Gesture, p.Point = handsPoint, point
	case now.Before(x.buddy.wave):
		p.Gesture, p.Phase = handsWave, phase
	}
	switch {
	case !moving:
		p.Phase = 0
	case math.Abs(yaw-x.buddy.yaw) > .5 || math.Abs(pitch-x.buddy.pitch) > .5 || p.Gesture != handsRest:
		p.Phase = phase
		c.WakeAt(now.Add(ui.DecorInterval * 4))
	default:
		p.Phase = 0
		c.WakeAt(now.Add(buddyDrift))
	}
	if laughing {
		x.laughPose(&p, now)
		c.WakeAt(now.Add(ui.DecorInterval * 2))
	}
	if !happy && !laughing {
		p.Mood = x.mood(now)
	}
	free := moving && !laughing && !looking && !happy && x.buddy.hover == nil && !x.buddy.place.Dragging() && !x.talk.on &&
		!now.Before(x.buddy.wave)
	x.anticPose(c, &p, free)
	if x.talk.on {
		x.listenPose(&p)
	}
	return p
}

// needsYou says whether a session waits on the user now.
// mood is the resting face: tense while two sessions need the user or CI is red on their PR, content while nothing
// waits on them.
func (x *Assistant) mood(now time.Time) int8 {
	waiting := 0
	for _, s := range x.h.State().Sessions {
		if !s.Archived && needsYou(s.Status) {
			waiting++
		}
	}
	red := map[string]time.Time{}
	x.mu.Lock()
	for _, m := range x.watcher.moments {
		switch m.Kind {
		case momentCIFailed:
			red[m.URL] = m.At
		case momentMerged:
			delete(red, m.URL)
		}
	}
	x.mu.Unlock()
	ci := false
	for _, at := range red {
		ci = ci || now.Sub(at) < ciRedFor
	}
	switch {
	case waiting >= 2 || ci:
		return -1
	case waiting == 0:
		return 1
	}
	return 0
}

// ciRedFor is how long a failed check keeps the face tense, unless its PR merges.
const ciRedFor = 6 * time.Hour

func (x *Assistant) needsYou() bool {
	return slices.ContainsFunc(x.h.State().Sessions, func(s core.SessionState) bool { return !s.Archived && needsYou(s.Status) })
}

// lookTarget is where the head turns, in degrees, and which way a hand points: toward the session the latest
// moment came from, by its tab, for a couple of seconds; else up and to the right, at rest.
func (x *Assistant) lookTarget(c *ui.Ctx, now time.Time) (yaw, pitch float64, point int8, looking bool) {
	if !x.looking(now) {
		return 6, 4, 0, false
	}
	if now.Before(x.face.lookUntil) {
		c.WakeAt(x.face.lookUntil)
	}
	view := c.Size()
	at := x.buddy.place.At
	from := render.Point{X: at.X + buddySize.X/2, Y: at.Y + buddySize.Y/2}
	to := render.Point{X: view.X * .8, Y: 0}
	st := x.h.State()
	if x.face.look == lookToast {
		to = render.Point{X: view.X, Y: view.Y}
	} else if i := slices.Index(st.Tabs, core.SessionID(x.face.look)); i >= 0 {
		to.X = view.X * (.15 + .7*(float32(i)+.5)/float32(len(st.Tabs)))
	}
	dx, dy := float64(to.X-from.X), float64(from.Y-to.Y)
	yaw = max(-maxYaw, min(maxYaw, dx/float64(max(view.X, 1))*2*maxYaw))
	pitch = max(-maxPitch, min(maxPitch, dy/float64(max(view.Y, 1))*1.4*maxPitch))
	point = handAngle(math.Atan2(dy, dx) * 180 / math.Pi)
	return yaw, pitch, point, true
}

// handAngle is where a hand points for a direction in degrees, in 10° steps: never more than handTilt from level, so
// the hand stays beside the head, not on it.
func handAngle(deg float64) int8 {
	side := 0.0
	if math.Abs(deg) > 90 {
		side, deg = 180, math.Copysign(180-math.Abs(deg), deg)
	}
	deg = max(-handTilt, min(handTilt, deg))
	if side != 0 {
		deg = side - deg
	}
	return int8(math.Round(deg / 10))
}

// drawMoon is do-not-disturb's crescent, amber while something urgent waits.
func drawMoon(f render.Frame, r render.Rect, calm, urgent render.Color, amber bool) {
	c := calm
	if amber {
		c = urgent
	}
	var p render.Path
	cx, cy, rad := r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2, r.Dx()/2
	const steps = 16
	for i := 0; i <= steps; i++ {
		a := math.Pi/2 + math.Pi*float64(i)/steps
		pt := render.Point{X: cx + rad*float32(math.Cos(a)), Y: cy - rad*float32(math.Sin(a))}
		if i == 0 {
			p.MoveTo(pt)
		} else {
			p.LineTo(pt)
		}
	}
	for i := steps; i >= 0; i-- {
		a := math.Pi/2 + math.Pi*float64(i)/steps
		p.LineTo(render.Point{X: cx + rad*.45*float32(math.Cos(a)), Y: cy - rad*float32(math.Sin(a))})
	}
	p.Close()
	f.Path(&p, render.Style{Fill: c})
}

// buddyClicked brings back the bubbles waiting; with none, or with them up, it opens the window where the news is:
// the top bubble's topic, else the latest conversation. Open, it closes it.
func (x *Assistant) buddyClicked() {
	b := &x.bubbles
	switch {
	case x.open:
	case b.shown && len(b.queue) > 0:
		x.discuss(b.queue[0])
		return
	case len(b.queue) > 0:
		x.raise(x.h.Clock().Now())
		return
	default:
		x.openTopic(x.latestTopic())
	}
	kit.RunOrNotify(x.h, "assistant", "assistant.toggle", nil)
}
