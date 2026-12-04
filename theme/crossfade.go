package theme

import "math"

// Crossfade is the theme p (0..1) of the way from a to b, every colour mixed in sRGB: a frame of a switch from one
// theme to the other. Its name, variant, effects and what isn't a colour are b's.
func Crossfade(a, b *Resolved, p float64) *Resolved {
	if p >= 1 || a == nil {
		return b
	}
	w := *b
	w.colors = make([]Color, len(b.colors))
	for i, c := range b.colors {
		if i < len(a.colors) {
			c = lerpColor(a.colors[i], c, p)
		}
		w.colors[i] = c
	}
	w.byName = mixMap(a.byName, b.byName, p)
	w.palette = mixMap(a.palette, b.palette, p)
	w.syntax = make(map[string]Syntax, len(b.syntax))
	for k, s := range b.syntax {
		if was, ok := a.syntax[k]; ok {
			s.FG, s.BG = lerpColor(was.FG, s.FG, p), lerpColor(was.BG, s.BG, p)
		}
		w.syntax[k] = s
	}
	return &w
}

func mixMap(a, b map[string]Color, p float64) map[string]Color {
	out := make(map[string]Color, len(b))
	for k, c := range b {
		if was, ok := a[k]; ok {
			c = lerpColor(was, c, p)
		}
		out[k] = c
	}
	return out
}

// lerpColor is p of the way from a to b, in sRGB.
func lerpColor(a, b Color, p float64) Color {
	l := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*p)) }
	return Color{R: l(a.R, b.R), G: l(a.G, b.G), B: l(a.B, b.B), A: l(a.A, b.A)}
}
