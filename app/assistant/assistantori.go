package assistant

import (
	"math"
	"time"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
)

// Ori is the assistant's face: the Orb, a matte sphere in the logo's ring with the logo's caret bars as eyes. Its eyes
// blink now and then, as a caret does, it glances side to side while it works, and a dot lights by its head while
// something it said is unread.
var (
	tOriRing  = theme.Declare("assistant.ori.ring", "logo.ring")
	tOriFace  = theme.Declare("assistant.ori.face", "bg.base")
	tOriEye   = theme.Declare("assistant.ori.eye", "logo.cursor")
	tOriAlert = theme.Declare("assistant.ori.alert", "warn")
	tOriSmile = theme.Declare("assistant.ori.smile", "logo.ring")
	tOriLit   = theme.Declare("assistant.ori.lit", "logo.cursor")
)

const (
	oriBlinkCycle  = 16 * time.Second
	OriBlinkFor    = 140 * time.Millisecond
	oriGlanceEvery = 1400 * time.Millisecond
	oriGlanceSteps = 21 // 15 a second
)

// oriBlinks are when it blinks in each oriBlinkCycle: unevenly, and now and then twice.
var oriBlinks = []time.Duration{0, 5200 * time.Millisecond, 5550 * time.Millisecond, 11 * time.Second}

// OriBlink says whether its eyes are shut at now, and when that next changes.
func OriBlink(now time.Time) (bool, time.Time) {
	into := time.Duration(now.UnixNano() % int64(oriBlinkCycle))
	for _, at := range oriBlinks {
		if into < at {
			return false, now.Add(at - into)
		}
		if into < at+OriBlinkFor {
			return true, now.Add(at + OriBlinkFor - into)
		}
	}
	return false, now.Add(oriBlinkCycle - into)
}

type oriMood struct {
	busy, unread bool
	still        bool // a face in the log, that doesn't blink
	alert, happy bool
}

// oriPalette is the theme's colours for the Orb.
func oriPalette(c *ui.Ctx) orbPalette {
	th := c.Theme()
	return orbPalette{Face: th.C(tOriFace), Ring: th.C(tOriRing), Eye: th.C(tOriEye), Alert: th.C(tOriAlert), Smile: th.C(tOriSmile)}
}

// orbs is the UI's cache of Orb pictures.
func orbs(c *ui.Ctx) *orbCache { return ui.Keep(c, func() *orbCache { return &orbCache{} }) }

// ori draws Ori's head as a size-pixel square.
func ori(c *ui.Ctx, key any, size float32, m oriMood) {
	now := c.Now()
	var glance ui.Loop
	blink := false
	switch {
	case m.still:
	case m.busy:
		glance = c.Animate(oriGlanceEvery, oriGlanceSteps)
	case !c.Still() && c.WindowFocused() && c.WindowVisible():
		var next time.Time
		blink, next = OriBlink(now)
		c.WakeAt(next)
	}
	k := c.Scale()
	px := int(math.Ceil(float64(size * k)))
	p := orbPose{W: px, H: px, Open: 8, Alert: m.alert, Happy: m.happy, Spec: size >= 28, Palette: oriPalette(c)}
	if blink && !m.alert {
		p.Open = 0
	}
	p.Yaw = int8(math.Round(math.Sin(glance.Phase()*2*math.Pi) * 28))
	img := orbs(c).get(p)
	lit := c.Theme().C(tOriLit)
	c.Paint(key, ui.Px(size), ui.Px(size), func(f render.Frame, r render.Rect) {
		f.Image(img, r.Min)
		if m.unread {
			u := r.Dx() / 16
			dot := render.XYWH(r.Min.X+11.9*u, r.Min.Y+1.5*u, 2.6*u, 2.6*u)
			f.Effect(render.GlowDisc, dot, 2*u, theme.WithAlpha(lit, .7))
			f.Path(render.Ellipse(dot), render.Style{Fill: lit})
		}
	})
}
