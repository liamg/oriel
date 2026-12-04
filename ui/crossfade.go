package ui

import "github.com/liamg/oriel/theme"

// themeFade is a switch of theme under way: from the theme showing when it began, to the one set.
type themeFade struct{ from, to *theme.Resolved }

var themeFadeKey = motionKey{"theme"}

// SetTheme takes the UI's own colours (text, focus ring, tooltips) from r, and paints over its base background. A
// theme by another name, or in the other variant, crossfades in over the motion spring.
func (u *UI) SetTheme(r *theme.Resolved) {
	was := u.theme
	if u.fade != nil {
		was = u.fade.to
	}
	u.fade = nil
	if u.theme != nil && was != nil && (was.Name != r.Name || was.Variant != r.Variant) && !u.opts.ReducedMotion && r.Effect("motion") > 0 {
		u.fade = &themeFade{from: u.theme, to: r}
		u.springs[childID(0, themeFadeKey)] = &spring{at: u.now(), seen: u.frame}
	}
	u.useTheme(r)
	if u.fade != nil {
		u.useTheme(u.fade.from)
	}
}

// crossfade moves a switch of theme on, at the start of a frame.
func (u *UI) crossfade() {
	if u.fade == nil {
		return
	}
	p := u.motion(childID(0, themeFadeKey), 1, 1)
	if p >= 1 {
		u.useTheme(u.fade.to)
		u.fade = nil
		return
	}
	u.useTheme(theme.Crossfade(u.fade.from, u.fade.to, float64(p)))
}

func (u *UI) useTheme(r *theme.Resolved) {
	u.opts.MotionSpeed = float32(r.Effect("motion"))
	u.theme = r
	u.text.Color = r.C(theme.Fg)
	u.opts.FocusRing = r.C(theme.FocusRing)
	u.opts.ScrollThumb, u.opts.ScrollThumbHot = r.C(theme.ScrollThumb), r.C(theme.ScrollThumbHot)
	u.opts.Hover, u.opts.Pressed = r.C(theme.Hover), r.C(theme.Pressed)
	u.opts.Tooltip.Color = r.C(theme.Fg)
	u.opts.TooltipFill = r.C(theme.BgOverlay)
	u.opts.TooltipStroke = r.C(theme.LineStrong)
}
