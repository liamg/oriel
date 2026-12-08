package assistant

import (
	"image"
	"math"
	"slices"
	"sync"

	"github.com/liamg/oriel/render"
)

// The Orb: Ori's face as a lit 3D sphere in the logo's ring, with caret eyes on its surface and two floating hands,
// ray-cast on the CPU into a picture. It's deterministic, so a pose draws the same pixels every time.

// handGesture is what the hands are doing.
type handGesture uint8

const (
	handsRest handGesture = iota
	handsPoint
	handsWave
	handsCheer
	handsTap
	handsFree // at orbPose.Hand
)

// orbPose is everything a picture of the Orb depends on, quantised so nearby poses share one.
type orbPose struct {
	W, H    int   // device pixels
	Hands   bool  // the buddy's box, with room for the hands
	Yaw     int8  // degrees: + turns to its left (our right)
	Pitch   int8  // degrees: + looks up
	Open    uint8 // eye openness, 0 shut to 8 open
	Alert   bool
	Happy   bool
	Talk    uint8 // mouth open, 0 to 4
	Mood    int8  // the resting face: 1 content (a broader smile), -1 tense (narrower eyes, a flatter mouth)
	Bounce  int8  // the head's lift, in hundredths of its radius
	Sway    int8  // the head's shift to our right, in hundredths of its radius
	Roll    int8  // degrees: + tips its head to our right
	Wink    int8  // -1 shuts the eye on our left, 1 the one on our right
	Gesture handGesture
	Hand    [2][3]int8 // with handsFree, where each hand is, in fiftieths of the head's radius: ours left, then right
	Point   int8       // where a pointing or tapping hand points, in 10° steps from the right, anticlockwise
	Phase   uint8      // through the gesture, 0 to 15
	Spec    bool       // the broad highlight, dropped when small
	Halo    bool       // a soft glow around its outline, under the pointer
	Palette orbPalette
}

type orbPalette struct {
	Face, Ring, Eye, Alert, Smile render.Color
}

// orbCache keeps the last pictures drawn, by pose: the renderer caches images by pointer.
type orbCache struct {
	mu   sync.Mutex
	keys []orbPose
	imgs []*image.RGBA
}

const orbCacheSize = 32

func (oc *orbCache) get(p orbPose) *image.RGBA {
	oc.mu.Lock()
	defer oc.mu.Unlock()
	if i := slices.Index(oc.keys, p); i >= 0 {
		return oc.imgs[i]
	}
	img := drawOrb(p)
	if len(oc.keys) == orbCacheSize {
		oc.keys, oc.imgs = oc.keys[1:], oc.imgs[1:]
	}
	oc.keys, oc.imgs = append(oc.keys, p), append(oc.imgs, img)
	return img
}

type vec struct{ x, y, z float64 }

func (a vec) add(b vec) vec     { return vec{a.x + b.x, a.y + b.y, a.z + b.z} }
func (a vec) sub(b vec) vec     { return vec{a.x - b.x, a.y - b.y, a.z - b.z} }
func (a vec) mul(k float64) vec { return vec{a.x * k, a.y * k, a.z * k} }
func (a vec) dot(b vec) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func (a vec) norm() vec         { return a.mul(1 / math.Sqrt(a.dot(a))) }
func clamp01(v float64) float64 { return min(1, max(0, v)) }
func smooth(e0, e1, v float64) float64 {
	t := clamp01((v - e0) / (e1 - e0))
	return t * t * (3 - 2*t)
}

// Units: the head's radius is 1. The ring's tube runs at ringR with radius ringr.
const (
	ringR   = 1.13
	ringr   = 0.085
	handR   = 0.2
	headBox = 1.25 // half the head-only picture's side
)

// light is from the top left, toward the viewer: (-0.55, 0.62, 0.56), normalised.
func light() vec { return vec{-0.54986, 0.61984, 0.55986} }

type rgb struct{ r, g, b float64 }

func rgbOf(c render.Color) rgb {
	return rgb{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255}
}
func (a rgb) mul(k float64) rgb { return rgb{a.r * k, a.g * k, a.b * k} }
func (a rgb) add(b rgb) rgb     { return rgb{a.r + b.r, a.g + b.g, a.b + b.b} }
func mix(a, b rgb, t float64) rgb {
	return rgb{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t}
}

// layer is one thing a ray passes: how near, how much of the pixel it covers, and its colour.
type layer struct {
	z, cover float64
	c        rgb
}

// orbScene is a pose's geometry, worked out once for the picture.
type orbScene struct {
	p                orbPose
	pal              struct{ face, ring, eye, alert, smile rgb }
	cx, cy, cosY     float64
	sinY, cosP, sinP float64
	cosR, sinR       float64
	hands            [2]vec
	px               float64 // a pixel's size in units
	ox, oy, unitsPer float64
}

func drawOrb(p orbPose) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, max(p.W, 1), max(p.H, 1)))
	s := newScene(p)
	for j := range p.H {
		for i := range p.W {
			x := (float64(i) + 0.5 - s.ox) / s.unitsPer
			y := (s.oy - float64(j) - 0.5) / s.unitsPer
			c, a := s.shade(x, y)
			if a <= 0 {
				continue
			}
			o := img.PixOffset(i, j)
			img.Pix[o] = byte(clamp01(c.r)*a*255 + 0.5)
			img.Pix[o+1] = byte(clamp01(c.g)*a*255 + 0.5)
			img.Pix[o+2] = byte(clamp01(c.b)*a*255 + 0.5)
			img.Pix[o+3] = byte(a*255 + 0.5)
		}
	}
	if p.Halo {
		halo(img, rgbOf(p.Palette.Ring), max(2, p.W/24))
	}
	return img
}

// halo puts a glow of colour c behind img's outline, its alpha blurred by r pixels: it follows the shape as drawn.
func halo(img *image.RGBA, c rgb, r int) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	a := make([]float64, w*h)
	for i := range a {
		a[i] = float64(img.Pix[i*4+3]) / 255
	}
	tmp := make([]float64, w*h)
	for range 3 { // three box blurs make a near gaussian
		boxBlur(a, tmp, w, h, r, 1, w)
		boxBlur(tmp, a, h, w, r, w, 1)
	}
	for i, g := range a {
		g = clamp01(g*1.6) * 0.5
		o := i * 4
		under := g * (1 - float64(img.Pix[o+3])/255)
		img.Pix[o] += byte(clamp01(c.r) * under * 255)
		img.Pix[o+1] += byte(clamp01(c.g) * under * 255)
		img.Pix[o+2] += byte(clamp01(c.b) * under * 255)
		img.Pix[o+3] += byte(under * 255)
	}
}

// boxBlur averages src over 2r+1 along lines of n samples, step apart, the lines stride apart, into dst.
func boxBlur(src, dst []float64, n, lines, r, step, stride int) {
	for l := range lines {
		base := l * stride
		sum := 0.0
		for k := -r; k <= r; k++ {
			if k >= 0 && k < n {
				sum += src[base+k*step]
			}
		}
		for i := range n {
			dst[base+i*step] = sum / float64(2*r+1)
			if out := i - r; out >= 0 {
				sum -= src[base+out*step]
			}
			if in := i + r + 1; in < n {
				sum += src[base+in*step]
			}
		}
	}
}

func newScene(p orbPose) *orbScene {
	s := &orbScene{p: p}
	s.pal.face, s.pal.ring, s.pal.eye = rgbOf(p.Palette.Face), rgbOf(p.Palette.Ring), rgbOf(p.Palette.Eye)
	s.pal.alert, s.pal.smile = rgbOf(p.Palette.Alert), rgbOf(p.Palette.Smile)
	yaw, pitch := float64(p.Yaw)*math.Pi/180, float64(p.Pitch)*math.Pi/180
	s.cosY, s.sinY, s.cosP, s.sinP = math.Cos(yaw), math.Sin(yaw), math.Cos(pitch), math.Sin(pitch)
	s.cx, s.cy = float64(p.Sway)/100, float64(p.Bounce)/100
	roll := float64(p.Roll) * math.Pi / 180
	s.cosR, s.sinR = math.Cos(roll), math.Sin(roll)
	if p.Hands {
		// The head and ring fill 64 of the box's 96 × 72 pixels.
		s.unitsPer = float64(p.W) / 3.8
		s.ox, s.oy = float64(p.W)/2, float64(p.H)/2
		s.hands = handSpots(p, s.cx, s.cy)
	} else {
		s.unitsPer = float64(min(p.W, p.H)) / (2 * headBox)
		s.ox, s.oy = float64(p.W)/2, float64(p.H)/2
	}
	s.px = 1 / s.unitsPer
	return s
}

// handSpots are where the hands float for the pose's gesture, following the head's bob a little behind it.
func handSpots(p orbPose, cx, cy float64) [2]vec {
	if p.Gesture == handsFree {
		at := func(h [3]int8) vec { return vec{float64(h[0]) / 50, float64(h[1]) / 50, float64(h[2]) / 50} }
		return [2]vec{at(p.Hand[0]), at(p.Hand[1])}
	}
	ph := float64(p.Phase) / 16 * 2 * math.Pi
	lag := cy * 0.6
	l, r := vec{-1.42 + cx*0.6, -0.78 + lag, 0.2}, vec{1.42 + cx*0.6, -0.78 + lag, 0.2}
	drift := 0.04 * math.Sin(ph)
	l.y += drift
	r.y -= drift
	switch p.Gesture {
	case handsPoint, handsTap:
		a := float64(p.Point) * 10 * math.Pi / 180
		reach := 1.55
		if p.Gesture == handsTap {
			reach += 0.12 * math.Abs(math.Sin(ph))
		}
		at := vec{math.Cos(a) * reach, math.Sin(a)*reach*0.8 + lag, 0.35}
		if math.Cos(a) < 0 {
			l = at
		} else {
			r = at
		}
	case handsWave:
		r = vec{1.38 + 0.12*math.Sin(ph*2), 0.35 + lag + 0.05*math.Cos(ph*2), 0.3}
	case handsCheer:
		shake := 0.06 * math.Sin(ph*3)
		l, r = vec{-1.2 + shake, 0.95 + lag, 0.3}, vec{1.2 - shake, 0.95 + lag, 0.3}
	}
	return [2]vec{l, r}
}

// toHead is a world point in the head's frame: undone its sway and bob, roll, yaw and pitch.
func (s *orbScene) toHead(v vec) vec {
	v.x -= s.cx
	v.y -= s.cy
	v.x, v.y = v.x*s.cosR-v.y*s.sinR, v.x*s.sinR+v.y*s.cosR
	x := v.x*s.cosY - v.z*s.sinY
	z := v.x*s.sinY + v.z*s.cosY
	y := v.y*s.cosP - z*s.sinP
	z = v.y*s.sinP + z*s.cosP
	return vec{x, y, z}
}

// fromHead turns a direction in the head's frame back into the world's.
func (s *orbScene) fromHead(v vec) vec {
	y := v.y*s.cosP + v.z*s.sinP
	z := -v.y*s.sinP + v.z*s.cosP
	x := v.x*s.cosY + z*s.sinY
	z = -v.x*s.sinY + z*s.cosY
	return vec{x*s.cosR + y*s.sinR, -x*s.sinR + y*s.cosR, z}
}

// shade is the pixel at (x, y) in units: its colour and coverage.
func (s *orbScene) shade(x, y float64) (rgb, float64) {
	var ls []layer
	if l, ok := s.sphere(x, y, vec{s.cx, s.cy, 0}, 1, s.headColour); ok {
		ls = append(ls, l)
	}
	if l, ok := s.ring(x, y); ok {
		ls = append(ls, l)
	}
	if s.p.Hands {
		for _, h := range s.hands {
			if l, ok := s.sphere(x, y, h, handR, s.handColour); ok {
				ls = append(ls, l)
			}
		}
	}
	if len(ls) == 0 {
		return rgb{}, 0
	}
	slices.SortFunc(ls, func(a, b layer) int {
		switch {
		case a.z > b.z:
			return -1
		case a.z < b.z:
			return 1
		}
		return 0
	})
	var c rgb
	a := 0.0
	for _, l := range ls {
		k := l.cover * (1 - a)
		c = c.add(l.c.mul(k))
		a += k
	}
	if a > 0 {
		c = c.mul(1 / a)
	}
	return c, a
}

// sphere is a ray along -z at (x, y) meeting a sphere: the nearest point, its normal and how much of the pixel it covers.
func (s *orbScene) sphere(x, y float64, c vec, r float64, colour func(hit, n vec) rgb) (layer, bool) {
	dx, dy := x-c.x, y-c.y
	d := math.Sqrt(dx*dx + dy*dy)
	cover := clamp01((r-d)/s.px + 0.5)
	if cover <= 0 {
		return layer{}, false
	}
	dd := min(d, r*0.9999)
	scale := 1.0
	if d > 0 && d > dd {
		scale = dd / d
	}
	hx, hy := dx*scale, dy*scale
	hz := math.Sqrt(max(0, r*r-hx*hx-hy*hy))
	n := vec{hx, hy, hz}.mul(1 / r)
	hit := vec{c.x + hx, c.y + hy, c.z + hz}
	return layer{z: hit.z, cover: cover, c: colour(hit, n)}, true
}

// lit is a matte surface: soft diffuse from the top left, a dim broad highlight tinted toward base, and a faint rim.
func (s *orbScene) lit(base rgb, n vec, spec float64) rgb {
	diff := clamp01(n.dot(light()))
	c := base.mul(0.62 + 0.55*diff)
	if s.p.Spec && spec > 0 {
		h := light().add(vec{0, 0, 1}).norm()
		sp := math.Pow(clamp01(n.dot(h)), 10) * spec
		c = c.add(mix(base, rgb{1, 1, 1}, 0.25).mul(sp))
	}
	rim := math.Pow(1-clamp01(n.z), 3) * 0.18
	return c.add(s.pal.ring.mul(rim))
}

func (s *orbScene) headColour(hit, n vec) rgb {
	c := s.lit(s.pal.face, n, 0.08)
	hp := s.toHead(hit)
	if hp.z <= 0 {
		return c
	}
	eye := s.pal.eye
	if s.p.Alert {
		eye = s.pal.alert
	}
	in, glow := s.eyes(hp.x, hp.y)
	c = mix(c, eye, glow*0.45)
	c = mix(c, eye, in)
	if m := s.mouth(hp.x, hp.y); m > 0 {
		c = mix(c, s.pal.smile, m)
	}
	return c
}

// eyes are how much (x, y) on the face's front is an eye, and how much it's in an eye's glow.
func (s *orbScene) eyes(x, y float64) (in, glow float64) {
	edge := s.px * 1.2
	d := math.Inf(1)
	for i, ex := range []float64{-0.32, 0.3} {
		var e float64
		switch {
		case s.p.Wink == int8(i*2-1):
			e = box(x-ex, y-0.02, 0.09, 0.03)
		case s.p.Happy:
			e = chevron(x-ex, y-0.02, 0.15, 0.12) - 0.05
		default:
			h := 0.27 * float64(s.p.Open) / 8
			if s.p.Alert {
				h *= 1.25
			}
			if s.p.Mood < 0 {
				h *= .82
			}
			e = box(x-ex, y-0.02, 0.075, max(h, 0.035))
		}
		d = min(d, e)
	}
	in = 1 - smooth(-edge, edge, d)
	glow = math.Exp(-max(d, 0) * 14)
	return in, glow
}

// mouth is how much (x, y) on the face's front is its mouth: a small smile, open while it talks.
func (s *orbScene) mouth(x, y float64) float64 {
	edge := s.px * 1.1
	cy := -0.43
	if s.p.Talk > 0 {
		ry := 0.03 + 0.03*float64(s.p.Talk)
		d := math.Hypot(x/0.12, (y-cy)/ry) - 1
		return 1 - smooth(-edge*6, edge*6, d)
	}
	// The arc of a circle under the eyes, from -0.12 to 0.12 across.
	half, r := 0.14, 0.3
	switch {
	case s.p.Mood > 0:
		half, r = 0.17, 0.24
	case s.p.Mood < 0:
		half, r = 0.12, 0.7
	}
	if math.Abs(x) > half {
		return 0
	}
	d := math.Abs(math.Hypot(x, y-(cy+r)) - r)
	if y > cy+0.06 {
		return 0
	}
	return 1 - smooth(0.022-edge, 0.022+edge, d)
}

// box is the signed distance from (x, y) to a rectangle of half-sizes (hw, hh) at the origin.
func box(x, y, hw, hh float64) float64 {
	dx, dy := math.Abs(x)-hw, math.Abs(y)-hh
	return math.Hypot(max(dx, 0), max(dy, 0)) + min(max(dx, dy), 0)
}

// chevron is the distance from (x, y) to a ^ of half-width w and height h.
func chevron(x, y, w, h float64) float64 {
	x = math.Abs(x)
	ax, ay, bx, by := 0.0, h/2, w, -h/2
	px, py := x-ax, y-ay
	vx, vy := bx-ax, by-ay
	t := clamp01((px*vx + py*vy) / (vx*vx + vy*vy))
	return math.Hypot(px-vx*t, py-vy*t)
}

func (s *orbScene) handColour(_, n vec) rgb { return s.lit(s.pal.ring, n, 0.1) }

// ring traces the ray at (x, y) to the torus around the face, in the head's frame.
func (s *orbScene) ring(x, y float64) (layer, bool) {
	o := s.toHead(vec{x, y, 3})
	dir := s.toHead(vec{x, y, 2}).sub(o) // the ray's direction, -z in the world
	dir = dir.norm()
	// Start where the ray meets the torus's bounding sphere.
	b, c := o.dot(dir), o.dot(o)-(ringR+ringr)*(ringR+ringr)
	disc := b*b - c
	if disc < 0 {
		return layer{}, false
	}
	t, end := -b-math.Sqrt(disc), -b+math.Sqrt(disc)
	nearest := math.Inf(1)
	for range 48 {
		p := o.add(dir.mul(t))
		d := torus(p)
		nearest = min(nearest, d)
		if d < s.px*0.25 {
			n := s.fromHead(torusNormal(p))
			cover := 1.0
			return layer{z: 3 - t, cover: cover, c: s.lit(s.pal.ring, n, 0.12)}, true
		}
		t += max(d, s.px*0.25)
		if t > end {
			break
		}
	}
	// A near miss covers part of the pixel.
	if cover := clamp01(0.5 - nearest/s.px); cover > 0 {
		p := o.add(dir.mul(-b))
		n := s.fromHead(torusNormal(p))
		return layer{z: 3 + b, cover: cover, c: s.lit(s.pal.ring, n, 0.12)}, true
	}
	return layer{}, false
}

// torus is the signed distance from p to the ring, which lies in the head's xy plane.
func torus(p vec) float64 {
	q := math.Hypot(p.x, p.y) - ringR
	return math.Hypot(q, p.z) - ringr
}

func torusNormal(p vec) vec {
	l := math.Hypot(p.x, p.y)
	if l == 0 {
		return vec{0, 0, 1}
	}
	c := vec{p.x / l * ringR, p.y / l * ringR, 0}
	return p.sub(c).norm()
}
