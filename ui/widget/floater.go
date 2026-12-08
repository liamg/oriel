package widget

import (
	"time"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui"
)

// FloaterState is where a floater is, kept by its owner.
type FloaterState struct {
	At   render.Point // its top left as drawn, inside the view
	Spot *FloaterSpot // where it was put; nil keeps it at FloaterOpts.Default
	grab *floaterGrab
}

// FloaterSpot is where a floater was put, kept from the corner of the view nearest it: as the view shrinks it's
// pushed inside, and as the view grows back it returns, the same distance from that corner as before.
type FloaterSpot struct {
	X, Y   float32 // from the left edge, or the right with Right; from the top, or the bottom with Bottom
	Right  bool    `json:",omitempty"`
	Bottom bool    `json:",omitempty"`
}

// SpotAt is the spot of a box of size at at in view.
func SpotAt(at, size, view render.Point) FloaterSpot {
	s := FloaterSpot{X: at.X, Y: at.Y}
	if at.X+size.X/2 > view.X/2 {
		s.X, s.Right = view.X-at.X-size.X, true
	}
	if at.Y+size.Y/2 > view.Y/2 {
		s.Y, s.Bottom = view.Y-at.Y-size.Y, true
	}
	return s
}

// In is the top left of a box of size at the spot in view.
func (s FloaterSpot) In(size, view render.Point) render.Point {
	at := render.Point{X: s.X, Y: s.Y}
	if s.Right {
		at.X = view.X - size.X - s.X
	}
	if s.Bottom {
		at.Y = view.Y - size.Y - s.Y
	}
	return at
}

type floaterGrab struct {
	from, at0 render.Point
	moved     bool
	pressed   time.Time
}

// Dragging says whether it's being dragged now.
func (s *FloaterState) Dragging() bool { return s.grab != nil && s.grab.moved }

type FloaterOpts struct {
	Size    render.Point // its box
	Default render.Point // its top left until it's dragged
	Z       int          // its layer; ui.LayerDesk if zero
	// FadeOver is how faded it's drawn while the pointer is over it, so what's under it shows: 0 doesn't fade.
	FadeOver float32
	// HoldFor is how long a press that doesn't move must last to be a hold; 450ms if zero.
	HoldFor     time.Duration
	Label, Help string
	Tooltip     string
	Role        ui.Role // a button if empty
	Area        string  // the window's area it is, if any: AreaDesk
	NoHover     bool    // it draws its own hover, in place of the toolkit's wash over its box
	Enter, Exit *ui.Transition
}

type FloaterResult struct {
	ID      ui.ID
	Rect    render.Rect
	Clicked bool          // pressed and let go without moving, and before HoldFor
	Moved   bool          // dragged this frame
	Dropped bool          // let go after a drag: save its place
	Holding bool          // pressed without moving for HoldFor or longer, and not let go
	Held    bool          // let go after a hold
	Context *render.Point // right-clicked, where
	Hovered bool
	Pointer render.Point // where the pointer is, while Hovered
	Mods    render.Mods  // the modifiers held at the last press
}

// floaterSlop is how far a press moves before it's a drag.
const floaterSlop = 4

// Floater is a small thing floating over the IDE, kept inside the view: drag it to move it, click it, hold it, or
// right-click it. It never takes the keyboard.
func Floater(c *ui.Ctx, key any, st *FloaterState, o FloaterOpts, body func(c *ui.Ctx)) FloaterResult {
	view := c.Size()
	if o.Z == 0 {
		o.Z = ui.LayerDesk
	}
	if o.Role == "" {
		o.Role = ui.RoleButton
	}
	if o.HoldFor == 0 {
		o.HoldFor = 450 * time.Millisecond
	}
	want := o.Default
	if st.Spot != nil {
		want = st.Spot.In(o.Size, view)
	}
	if st.grab == nil || !st.grab.moved {
		st.At = fitFloater(want, o.Size, view)
	}
	id := c.Next(key)
	in := c.Interaction(id)
	res := FloaterResult{ID: id, Hovered: in.Hovered, Context: in.Context, Mods: in.Mods}
	if in.Hovered {
		res.Pointer = in.Pointer()
	}
	now := c.Now()
	switch {
	case in.Held:
		p := in.Pointer()
		if st.grab == nil {
			from, ok := in.PressedAt()
			if !ok {
				from = p
			}
			st.grab = &floaterGrab{from: from, at0: st.At, pressed: now}
		}
		g := st.grab
		d := render.Point{X: p.X - g.from.X, Y: p.Y - g.from.Y}
		if !g.moved && d.X*d.X+d.Y*d.Y >= floaterSlop*floaterSlop {
			g.moved = true
		}
		if g.moved {
			if at := fitFloater(render.Point{X: g.at0.X + d.X, Y: g.at0.Y + d.Y}, o.Size, view); at != st.At {
				st.At, res.Moved = at, true
			}
			spot := SpotAt(st.At, o.Size, view)
			st.Spot = &spot
		} else if now.Sub(g.pressed) >= o.HoldFor {
			res.Holding = true
		} else {
			c.WakeAt(g.pressed.Add(o.HoldFor))
		}
	case st.grab != nil:
		g := st.grab
		st.grab = nil
		switch {
		case g.moved:
			res.Dropped = true
		case now.Sub(g.pressed) >= o.HoldFor:
			res.Held = true
		default:
			res.Clicked = true
		}
	case in.Clicked:
		res.Clicked = true // pressed and let go between frames
	}
	at := st.At
	fade := float32(0)
	if in.Hovered && st.grab == nil {
		fade = o.FadeOver
	}
	cursor := render.CursorPointer
	if st.Dragging() {
		cursor = render.CursorGrabbing
	}
	box := c.Box
	if o.Area != "" {
		box = func(key any, st ui.Style, body func(c *ui.Ctx)) ui.ID { return Area(c, o.Area, key, st, body) }
	}
	box(key, ui.Style{W: ui.Px(o.Size.X), H: ui.Px(o.Size.Y), Z: o.Z, Float: &ui.Float{Point: &at}, Interactive: true, Cursor: cursor, NoHover: o.NoHover,
		Role: o.Role, Label: o.Label, Help: o.Help, Tooltip: o.Tooltip, Fade: fade, EaseFill: true, Enter: o.Enter, Exit: o.Exit}, body)
	res.Rect = render.Rect{Min: at, Max: render.Point{X: at.X + o.Size.X, Y: at.Y + o.Size.Y}}
	return res
}

// fitFloater keeps a box of size at at inside view.
func fitFloater(at, size, view render.Point) render.Point {
	if view.X <= 0 || view.Y <= 0 {
		return at
	}
	return render.Point{X: max(0, min(at.X, view.X-size.X)), Y: max(0, min(at.Y, view.Y-size.Y))}
}
