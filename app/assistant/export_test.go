package assistant

import (
	"image"

	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/internal/clock"
	"github.com/liamg/oriel/render"
	"slices"
	"strings"
)

// What the package's outside tests read and set of its plugin.

type (
	SessionLine = sessionLine
	PRLine      = prLine
	AsstFile    = asstFile
	WhereLine   = whereLine
)

func (x *Assistant) SetClock(c clock.Clock)  { x.conv.Clock = c }
func (x *Assistant) Busy() bool              { return x.conv.Busy() }
func (x *Assistant) Open() bool              { return x.open }
func (x *Assistant) WindowRect() render.Rect { return x.win.Rect }

// FaceNow is what the face shows now: the session it's turned to, amber, ^ ^, and its count.
type FaceNow struct {
	Look         string
	Alert, Happy bool
	Yaw, Pitch   float64 // where its head is turned
	Laughing     bool
	Antic        string // what it's doing by itself, "" for nothing
	Listening    bool
	Mood         int8
}

func (x *Assistant) Face() FaceNow {
	now := x.h.Clock().Now()
	f := FaceNow{Alert: x.needsYou(), Happy: now.Before(x.face.happy),
		Yaw: x.buddy.yaw, Pitch: x.buddy.pitch, Laughing: now.Before(x.buddy.laugh.until),
		Antic: x.anticNow(now), Listening: x.talk.on, Mood: x.mood(now)}
	if x.looking(now) {
		f.Look = x.face.look
	}
	return f
}

// Bubble is the text of the bubble showing, "" for none.
func (x *Assistant) Bubble() string {
	if !x.bubbles.shown || len(x.bubbles.queue) == 0 {
		return ""
	}
	return x.bubbles.queue[0].text
}

func (x *Assistant) NotesDir() string { return x.notesDir() }

// SetAsideRoll sets the roll for asides: roll(n) is below n.
func (x *Assistant) SetAsideRoll(roll func(n int) int) { x.asides.roll = roll }

// Topics are the topics' names, newest first.
func (x *Assistant) Topics() string {
	var out []string
	for _, tp := range x.topics.List {
		out = append(out, tp.Name)
	}
	return strings.Join(out, "\n")
}

// SeesWorking says Ori has seen session id start working.
func (x *Assistant) SeesWorking(id core.SessionID) bool {
	return x.watcher.status[id] == core.StatusWorking
}

// SeesFocus says Ori has seen session id come in front.
func (x *Assistant) SeesFocus(id core.SessionID) bool { return x.catch.focus == id }

const (
	BubbleFor   = bubbleFor
	BubbleGap   = bubbleGap
	TypingPause = typingPause
	LullWorking = lullWorking
	LullIdle    = lullIdle
	LookFor     = lookFor
	DriftCycle  = driftCycle
	BlockedFor  = blockedFor
)

// Raised says the bubble saying text has come up.
func (x *Assistant) Raised(text string) bool {
	return slices.ContainsFunc(x.bubbles.queue, func(b bubble) bool { return b.text == text && b.raised })
}

// Queued is the text of each bubble waiting, in the order they'd come.
func (x *Assistant) Queued() []string {
	var out []string
	for _, b := range x.bubbles.queue {
		out = append(out, b.text)
	}
	return out
}

// Quiet says do-not-disturb is on.
func (x *Assistant) Quiet() bool { return !x.quietUntil().IsZero() }

// AnticPictures is each antic drawn at steps moments through it, with the buddy's own size and palette.
func AnticPictures(steps int) map[string][]*image.RGBA {
	out := map[string][]*image.RGBA{}
	for _, an := range anticList {
		for j := range steps {
			p := orbPose{W: 96, H: 72, Hands: true, Open: 8, Yaw: 6, Pitch: 4, Spec: true}
			p.Palette = orbPalette{Face: render.Color{R: 40, G: 40, B: 60, A: 255}, Ring: render.Color{R: 250, G: 200, B: 40, A: 255},
				Eye: render.Color{R: 255, G: 160, B: 40, A: 255}, Smile: render.Color{R: 255, G: 160, B: 40, A: 255}}
			an.pose(&p, (float64(j)+.5)/float64(steps), knobs{amp: 1.25, speed: 1.2, side: float64(j%2*2 - 1), seed: .5})
			out[an.name] = append(out[an.name], drawOrb(p))
		}
	}
	return out
}

// RestPicture is the buddy at rest, as AnticPictures draws it.
func RestPicture() *image.RGBA {
	return drawOrb(orbPose{W: 96, H: 72, Hands: true, Open: 8, Yaw: 6, Pitch: 4, Spec: true,
		Palette: orbPalette{Face: render.Color{R: 40, G: 40, B: 60, A: 255}, Ring: render.Color{R: 250, G: 200, B: 40, A: 255},
			Eye: render.Color{R: 255, G: 160, B: 40, A: 255}, Smile: render.Color{R: 255, G: 160, B: 40, A: 255}}})
}

// SetMuseRoll sets the roll for musings: roll(n) is below n.
func (x *Assistant) SetMuseRoll(roll func(n int) int) { x.muse.roll = roll }

// Musing says the bubble up is a musing.
func (x *Assistant) Musing() bool {
	return x.bubbles.shown && len(x.bubbles.queue) > 0 && x.bubbles.queue[0].musing
}

// OpenTopic is the thread Ori's window is on, "" for a new one.
func (x *Assistant) OpenTopic() string { return x.topics.open }
